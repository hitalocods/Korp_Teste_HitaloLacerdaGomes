package main

import (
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
		AllowMethods:    []string{"GET", "POST", "PUT", "OPTIONS"},
		AllowHeaders:    []string{"Origin", "Content-Type", "Accept", "Authorization"},
		MaxAge:          12 * time.Hour,
	}))

	r.POST("/produtos", criarProduto)
	r.GET("/produtos", listarProdutos)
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

func baixarEstoque(c *gin.Context) {
	id := c.Param("id")

	var produto Produto
	if err := db.First(&produto, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "Produto não encontrado"})
		return
	}

	var body struct {
		Quantidade int `json:"quantidade"`
	}

	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "Quantidade inválida"})
		return
	}

	// falha simulada para demonstrar requisito do teste
	if produto.ID == 1 {
		c.JSON(500, gin.H{"error": "Falha simulada no serviço de estoque"})
		return
	}

	if produto.Saldo < body.Quantidade {
		c.JSON(400, gin.H{"error": "Saldo insuficiente"})
		return
	}

	produto.Saldo -= body.Quantidade
	db.Save(&produto)

	c.JSON(200, produto)
}
