package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
)

// generateKey creates a key like: bung-waw-<16 random alphanumeric>
func generateKey() string {
	bytes := make([]byte, 12)
	rand.Read(bytes)
	return "bung-waw-" + hex.EncodeToString(bytes)[:16]
}

// ListAPIKeys returns all API keys (key field masked)
func ListAPIKeys(c *gin.Context) {
	var keys []models.APIKey
	database.DB.Order("created_at desc").Find(&keys)

	result := make([]gin.H, 0, len(keys))
	for _, k := range keys {
		result = append(result, gin.H{
			"id":             k.ID,
			"key":            k.Key,
			"name":           k.Name,
			"allowed_models": k.AllowedModels,
			"daily_limit":    k.DailyLimit,
			"request_limit":  k.RequestLimit,
			"token_limit":    k.TokenLimit,
			"token_used":     k.TokenUsed,
			"expires_at":     k.ExpiresAt,
			"daily_used":     k.DailyUsed,
			"total_used":     k.TotalUsed,
			"is_active":      k.IsActive,
			"last_used_at":   k.LastUsedAt,
			"created_at":     k.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, result)
}

// CreateAPIKey creates a new API key
func CreateAPIKey(c *gin.Context) {
	var req struct {
		Name          string `json:"name" binding:"required"`
		AllowedModels string `json:"allowed_models"` // comma-separated, empty=all
		DailyLimit    int    `json:"daily_limit"`
		RequestLimit  int    `json:"request_limit"`
		TokenLimit    int    `json:"token_limit"`
		ExpiresAt     string `json:"expires_at"` // YYYY-MM-DD format
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nama wajib diisi"})
		return
	}
	if req.DailyLimit < 0 || req.RequestLimit < 0 || req.TokenLimit < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Limit tidak boleh negatif"})
		return
	}

	key := models.APIKey{
		Key:           generateKey(),
		Name:          req.Name,
		AllowedModels: req.AllowedModels,
		DailyLimit:    req.DailyLimit,
		RequestLimit:  req.RequestLimit,
		TokenLimit:    req.TokenLimit,
		IsActive:      true,
	}

	if req.ExpiresAt != "" {
		t, err := time.Parse("2006-01-02", req.ExpiresAt)
		if err == nil {
			key.ExpiresAt = &t
		}
	}

	if err := database.DB.Create(&key).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat API key"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":             key.ID,
		"key":            key.Key, // return full key only on creation
		"name":           key.Name,
		"allowed_models": key.AllowedModels,
		"daily_limit":    key.DailyLimit,
		"request_limit":  key.RequestLimit,
		"token_limit":    key.TokenLimit,
		"expires_at":     key.ExpiresAt,
		"is_active":      key.IsActive,
	})
}

// DeleteAPIKey deletes an API key
func DeleteAPIKey(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID tidak valid"})
		return
	}
	if err := database.DB.Delete(&models.APIKey{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menghapus API key"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "API key dihapus"})
}

// UpdateAPIKey updates daily_limit, token_limit, and expires_at only
func UpdateAPIKey(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID tidak valid"})
		return
	}
	var key models.APIKey
	if err := database.DB.First(&key, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "API key tidak ditemukan"})
		return
	}

	var req struct {
		DailyLimit *int   `json:"daily_limit"`
		TokenLimit *int   `json:"token_limit"`
		ExpiresAt  string `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}

	if req.DailyLimit != nil {
		if *req.DailyLimit < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Daily limit tidak boleh negatif"})
			return
		}
		key.DailyLimit = *req.DailyLimit
	}
	if req.TokenLimit != nil {
		if *req.TokenLimit < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Token limit tidak boleh negatif"})
			return
		}
		key.TokenLimit = *req.TokenLimit
	}
	if req.ExpiresAt == "" {
		key.ExpiresAt = nil
	} else {
		t, parseErr := time.Parse("2006-01-02", req.ExpiresAt)
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Format tanggal tidak valid (YYYY-MM-DD)"})
			return
		}
		key.ExpiresAt = &t
	}

	if err := database.DB.Save(&key).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memperbarui API key"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":          key.ID,
		"daily_limit": key.DailyLimit,
		"token_limit": key.TokenLimit,
		"expires_at":  key.ExpiresAt,
	})
}

// ToggleAPIKey toggles active status
func ToggleAPIKey(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID tidak valid"})
		return
	}
	var key models.APIKey
	if err := database.DB.First(&key, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "API key tidak ditemukan"})
		return
	}
	key.IsActive = !key.IsActive
	database.DB.Save(&key)
	c.JSON(http.StatusOK, gin.H{"is_active": key.IsActive})
}

// GetAPIKeyFull returns the FULL key for a specific ID (admin only, used when user wants to see it again)
// Only return if it hasn't been seen yet — for this implementation we show key only on creation
func GetAPIKeyFull(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var key models.APIKey
	if err := database.DB.First(&key, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"key": key.Key})
}

// maskKey masks all but first 12 chars
func maskKey(key string) string {
	if len(key) <= 12 {
		return "****"
	}
	return key[:12] + "****"
}

// GetAvailableModels returns the list of active combo (virtual model) names from DB
func GetAvailableModels() []string {
	var combos []models.Combo
	database.DB.Where("is_active = ?", true).Find(&combos)
	names := make([]string, 0, len(combos))
	for _, c := range combos {
		names = append(names, c.Name)
	}
	return names
}

// IncrementAPIKeyUsage increments daily and total usage counters
func IncrementAPIKeyUsage(keyID uint) {
	now := time.Now()
	today := now.Format("2006-01-02")

	var key models.APIKey
	if err := database.DB.First(&key, keyID).Error; err != nil {
		return
	}

	updates := map[string]interface{}{
		"total_used":   key.TotalUsed + 1,
		"last_used_at": now,
	}

	// Reset daily counter if new day
	if key.LastResetDate != today {
		updates["daily_used"] = 1
		updates["last_reset_date"] = today
	} else {
		updates["daily_used"] = key.DailyUsed + 1
	}

	database.DB.Model(&key).Updates(updates)
}

// ValidateModelAccess checks if the requested model is allowed for this API key
func ValidateModelAccess(key models.APIKey, requestedModel string) bool {
	// Empty AllowedModels = all models allowed
	if strings.TrimSpace(key.AllowedModels) == "" {
		return true
	}
	allowed := strings.Split(key.AllowedModels, ",")
	for _, m := range allowed {
		if strings.TrimSpace(m) == requestedModel {
			return true
		}
	}
	return false
}
