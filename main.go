package main

import (
	"log"  
	"net/http"

	"github.com/gin-gonic/gin"
)
func main() {
	router:=gin.New()
	router.Use(gin.Recovery())

	router.GET("/health/live",func(c *gin.Context){
		c.JSON(http.StatusOK,gin.H{"status":"alive"})
	})
	if err:=router.Run(":8090");err!=nil {
		log.Fatal(err)
	}
}