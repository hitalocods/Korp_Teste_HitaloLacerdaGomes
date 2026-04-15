package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const (
	statusAberta  = "Aberta"
	statusFechada = "Fechada"
)

type NotaFiscal struct {
	ID        uint       `json:"id" gorm:"primaryKey"`
	Numero    int        `json:"numero"`
	Status    string     `json:"status"`
	CNPJ      string     `json:"cnpj"`
	Itens     []NotaItem `json:"itens" gorm:"constraint:OnDelete:CASCADE"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type SequenciaNota struct {
	ID           uint `json:"id" gorm:"primaryKey"`
	UltimoNumero int  `json:"ultimoNumero"`
}

type NotaItem struct {
	ID           uint `json:"id" gorm:"primaryKey"`
	NotaFiscalID uint `json:"notaFiscalId"`
	ProdutoID    uint `json:"produtoId"`
	Quantidade   int  `json:"quantidade"`
}

type ImpressaoIdempotente struct {
	ID           uint      `json:"id" gorm:"primaryKey"`
	NotaFiscalID uint      `json:"notaFiscalId" gorm:"uniqueIndex:idx_nota_chave"`
	Chave        string    `json:"chave" gorm:"size:100;uniqueIndex:idx_nota_chave"`
	StatusCode   int       `json:"statusCode"`
	Resposta     string    `json:"resposta"`
	CreatedAt    time.Time `json:"createdAt"`
}

type criarNotaRequest struct {
	CNPJ  string          `json:"cnpj"`
	Itens []criarNotaItem `json:"itens"`
}

type criarNotaItem struct {
	ProdutoID  uint `json:"produtoId"`
	Quantidade int  `json:"quantidade"`
}

type baixaEstoqueRequest struct {
	Quantidade int `json:"quantidade"`
}

type estoqueClient struct {
	baseURL string
	client  *http.Client
}

var db *gorm.DB

func main() {
	database, err := gorm.Open(sqlite.Open("faturamento.db"), &gorm.Config{})
	if err != nil {
		panic("Erro ao conectar no banco: " + err.Error())
	}

	db = database
	if err := db.AutoMigrate(&NotaFiscal{}, &NotaItem{}, &SequenciaNota{}, &ImpressaoIdempotente{}); err != nil {
		panic("Erro ao migrar banco: " + err.Error())
	}

	estoque := estoqueClient{
		baseURL: "http://localhost:8081",
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}

	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowAllOrigins: true,
		AllowMethods:    []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:    []string{"Origin", "Content-Type", "Accept", "Authorization", "Idempotency-Key"},
		MaxAge:          12 * time.Hour,
	}))

	r.GET("/notas", listarNotas)
	r.POST("/notas", criarNota)
	r.POST("/notas/:id/imprimir", imprimirNota(estoque))

	r.Run(":8082")
}

func listarNotas(c *gin.Context) {
	var notas []NotaFiscal

	if err := db.Preload("Itens").Order("numero asc").Find(&notas).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao listar notas"})
		return
	}

	c.JSON(http.StatusOK, notas)
}

func criarNota(c *gin.Context) {
	var req criarNotaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payload inválido"})
		return
	}

	if len(req.Itens) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Informe ao menos um item"})
		return
	}

	itens := make([]NotaItem, 0, len(req.Itens))
	for _, item := range req.Itens {
		if item.ProdutoID == 0 || item.Quantidade <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Produto e quantidade devem ser válidos"})
			return
		}

		itens = append(itens, NotaItem{
			ProdutoID:  item.ProdutoID,
			Quantidade: item.Quantidade,
		})
	}

	var nota NotaFiscal
	err := db.Transaction(func(tx *gorm.DB) error {
		nextNumber, err := proximoNumero(tx)
		if err != nil {
			return err
		}

		nota = NotaFiscal{
			Numero: nextNumber,
			Status: statusAberta,
			CNPJ:   req.CNPJ,
			Itens:  itens,
		}

		return tx.Create(&nota).Error
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao criar nota"})
		return
	}

	if err := db.Preload("Itens").First(&nota, nota.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao carregar nota criada"})
		return
	}

	c.JSON(http.StatusCreated, nota)
}

func imprimirNota(estoque estoqueClient) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		idempotencyKey := c.GetHeader("Idempotency-Key")

		var nota NotaFiscal
		if err := db.Preload("Itens").First(&nota, id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Nota não encontrada"})
			return
		}

		if idempotencyKey != "" {
			var registro ImpressaoIdempotente
			err := db.Where("nota_fiscal_id = ? AND chave = ?", nota.ID, idempotencyKey).First(&registro).Error
			if err == nil {
				c.Data(registro.StatusCode, "application/json", []byte(registro.Resposta))
				return
			}
			if err != gorm.ErrRecordNotFound {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao validar idempotência"})
				return
			}
		}

		if nota.Status != statusAberta {
			payload := gin.H{"error": "Apenas notas com status Aberta podem ser impressas"}
			storeIdempotencyResult(nota.ID, idempotencyKey, http.StatusBadRequest, payload)
			c.JSON(http.StatusBadRequest, payload)
			return
		}

		for _, item := range nota.Itens {
			if err := estoque.baixarProduto(item.ProdutoID, item.Quantidade); err != nil {
				payload := gin.H{
					"error": fmt.Sprintf(
						"Falha ao baixar estoque do produto %d: %s",
						item.ProdutoID,
						err.Error(),
					),
				}
				storeIdempotencyResult(nota.ID, idempotencyKey, http.StatusBadGateway, payload)
				c.JSON(http.StatusBadGateway, payload)
				return
			}
		}

		nota.Status = statusFechada
		if err := db.Save(&nota).Error; err != nil {
			payload := gin.H{"error": "Erro ao atualizar status da nota"}
			storeIdempotencyResult(nota.ID, idempotencyKey, http.StatusInternalServerError, payload)
			c.JSON(http.StatusInternalServerError, payload)
			return
		}

		storeIdempotencyResult(nota.ID, idempotencyKey, http.StatusOK, nota)
		c.JSON(http.StatusOK, nota)
	}
}

func proximoNumero(tx *gorm.DB) (int, error) {
	var seq SequenciaNota
	err := tx.First(&seq, 1).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			seq = SequenciaNota{ID: 1, UltimoNumero: 0}
			if createErr := tx.Create(&seq).Error; createErr != nil {
				return 0, createErr
			}
		} else {
			return 0, err
		}
	}

	seq.UltimoNumero++
	if err := tx.Save(&seq).Error; err != nil {
		return 0, err
	}

	return seq.UltimoNumero, nil
}

func (e estoqueClient) baixarProduto(produtoID uint, quantidade int) error {
	payload := baixaEstoqueRequest{Quantidade: quantidade}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("erro ao gerar payload: %w", err)
	}

	url := e.baseURL + "/produtos/" + strconv.FormatUint(uint64(produtoID), 10) + "/baixa"
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("erro ao montar requisição: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("serviço de estoque indisponível")
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var responseBody map[string]any
		if decodeErr := json.NewDecoder(resp.Body).Decode(&responseBody); decodeErr == nil {
			if msg, ok := responseBody["error"].(string); ok && msg != "" {
				return fmt.Errorf(msg)
			}
		}
		return fmt.Errorf("erro no serviço de estoque (status %d)", resp.StatusCode)
	}

	return nil
}

func storeIdempotencyResult(notaID uint, key string, statusCode int, payload any) {
	if key == "" {
		return
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}

	registro := ImpressaoIdempotente{
		NotaFiscalID: notaID,
		Chave:        key,
		StatusCode:   statusCode,
		Resposta:     string(raw),
	}

	// Upsert para lidar com repetição da mesma chave.
	db.Where("nota_fiscal_id = ? AND chave = ?", notaID, key).
		Assign(ImpressaoIdempotente{
			StatusCode: statusCode,
			Resposta:   string(raw),
		}).
		FirstOrCreate(&registro)
}
