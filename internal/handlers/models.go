package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ListModels returns the list of available models in OpenAI-compatible format
func ListModels(c *gin.Context) {
	now := time.Now().Unix()
	models := GetAvailableModels()

	data := make([]gin.H, 0, len(models))
	for _, id := range models {
		data = append(data, gin.H{
			"id":       id,
			"object":   "model",
			"created":  now,
			"owned_by": "waw-router",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"object": "list",
		"data":   data,
	})
}
