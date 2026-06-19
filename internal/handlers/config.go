package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
)

// GetConfig returns a config value by key
func GetConfig(c *gin.Context) {
	key := c.Param("key")
	var cfg models.Config
	if err := database.DB.Where("key = ?", key).First(&cfg).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "config not found"})
		return
	}
	c.JSON(http.StatusOK, cfg)
}

// SetConfig creates or updates a config entry
func SetConfig(c *gin.Context) {
	var payload struct {
		Key   string `json:"key" binding:"required"`
		Value string `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	var cfg models.Config
	if err := database.DB.Where("key = ?", payload.Key).First(&cfg).Error; err != nil {
		// create new
		cfg = models.Config{Key: payload.Key, Value: payload.Value}
		if err := database.DB.Create(&cfg).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create config"})
			return
		}
	} else {
		// update existing
		cfg.Value = payload.Value
		if err := database.DB.Save(&cfg).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update config"})
			return
		}
	}
	c.JSON(http.StatusOK, cfg)
}

// Helper to get max_context config (int, 0 if not set or invalid)
func getMaxContext() int {
	var cfg models.Config
	if err := database.DB.Where("key = ?", "max_context").First(&cfg).Error; err != nil {
		return 0
	}
	// trim spaces
	val := strings.TrimSpace(cfg.Value)
	if val == "" {
		return 0
	}
	// parse int
	if i, err := strconv.Atoi(val); err == nil && i > 0 {
		return i
	}
	return 0
}
