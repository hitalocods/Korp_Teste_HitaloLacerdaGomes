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
	Itens     []NotaItem `json:"itens" gorm:"constraint:OnDelete:CASCADE"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type NotaItem struct {
	ID          uint `json:"id" gorm:"primaryKey"`
	NotaFiscalID uint `json:"notaFiscalId"`
	ProdutoID   uint `json:"produtoId"`
	Quantidade  int  `json:"quantidade"`
}

type criarNotaRequest struct {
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
	if err := db.AutoMigrate(&NotaFiscal{}, &NotaItem{}); err != nil {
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
		AllowHeaders:    []string{"Origin", "Content-Type", "Accept", "Authorization"},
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

		var nota NotaFiscal
		if err := db.Preload("Itens").First(&nota, id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Nota não encontrada"})
			return
		}

		if nota.Status != statusAberta {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Apenas notas com status Aberta podem ser impressas"})
			return
		}

		for _, item := range nota.Itens {
			if err := estoque.baixarProduto(item.ProdutoID, item.Quantidade); err != nil {
				c.JSON(http.StatusBadGateway, gin.H{
					"error": fmt.Sprintf(
						"Falha ao baixar estoque do produto %d: %s",
						item.ProdutoID,
						err.Error(),
					),
				})
				return
			}
		}

		nota.Status = statusFechada
		if err := db.Save(&nota).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao atualizar status da nota"})
			return
		}

		c.JSON(http.StatusOK, nota)
	}
}

func proximoNumero(tx *gorm.DB) (int, error) {
	var ultima NotaFiscal
	err := tx.Order("numero desc").First(&ultima).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return 1, nil
		}
		return 0, err
	}

	return ultima.Numero + 1, nil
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
