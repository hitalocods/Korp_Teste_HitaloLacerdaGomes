package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type Produto struct {
	ID        uint   `json:"id" gorm:"primaryKey"`
	Codigo    string `json:"codigo"`
	Descricao string `json:"descricao"`
	Saldo     int    `json:"saldo"`
}

var db *gorm.DB

func main() {
	database, err := gorm.Open(sqlite.Open("estoque.db"), &gorm.Config{})
	if err != nil {
		panic("Erro ao conectar no banco: " + err.Error())
	}

	db = database
	db.AutoMigrate(&Produto{})

	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowAllOrigins: true,
		AllowMethods:    []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:    []string{"Origin", "Content-Type", "Accept", "Authorization"},
		MaxAge:          12 * time.Hour,
	}))

	r.POST("/produtos", criarProduto)
	r.GET("/produtos", listarProdutos)
	r.DELETE("/produtos/:id", excluirProduto)
	r.PUT("/produtos/:id/baixa", baixarEstoque)

	r.Run(":8081")
}

func criarProduto(c *gin.Context) {
	var produto Produto

	if err := c.ShouldBindJSON(&produto); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	db.Create(&produto)

	c.JSON(200, produto)
}

func listarProdutos(c *gin.Context) {
	var produtos []Produto

	db.Find(&produtos)

	c.JSON(200, produtos)
}

func excluirProduto(c *gin.Context) {
	id := c.Param("id")
	produtoID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	result := db.Delete(&Produto{}, produtoID)
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao excluir produto"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Produto não encontrado"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Produto excluído com sucesso"})
}

func baixarEstoque(c *gin.Context) {
	id := c.Param("id")
	produtoID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var produto Produto
	if err := db.First(&produto, produtoID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Produto não encontrado"})
		return
	}

	var body struct {
		Quantidade int `json:"quantidade"`
	}

	if err := c.ShouldBindJSON(&body); err != nil || body.Quantidade <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Quantidade inválida"})
		return
	}

	// falha simulada para demonstrar requisito do teste
	if produto.ID == 1 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha simulada no serviço de estoque"})
		return
	}

	// Atualização atômica para evitar corrida em baixas simultâneas.
	result := db.Model(&Produto{}).
		Where("id = ? AND saldo >= ?", produtoID, body.Quantidade).
		Update("saldo", gorm.Expr("saldo - ?", body.Quantidade))
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao atualizar estoque"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Saldo insuficiente"})
		return
	}

	if err := db.First(&produto, produtoID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao consultar produto atualizado"})
		return
	}

	c.JSON(http.StatusOK, produto)
}
