package middleware

import (
	"net/http"
	"strings"
	"time"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ValidateAPIKey checks if request has valid API key
// Must be applied to /v1 routes
func ValidateAPIKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract Bearer token
		auth := c.GetHeader("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{
					"message": "Invalid or missing API key",
					"type":    "authentication_error",
				},
			})
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")

		// Look up API key
		var key models.APIKey
		if err := database.DB.Where("key = ? AND is_active = ?", token, true).First(&key).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{
					"message": "Invalid or missing API key",
					"type":    "authentication_error",
				},
			})
			return
		}

		// Check daily limit
		now := time.Now()
		today := now.Format("2006-01-02")

		// Reset daily counter if new day
		if key.LastResetDate != today {
			database.DB.Model(&key).Updates(map[string]interface{}{
				"daily_used":      0,
				"last_reset_date": today,
			})
			key.DailyUsed = 0
			key.LastResetDate = today
		}

		// Check expiry
		if key.ExpiresAt != nil && now.After(*key.ExpiresAt) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{
					"message": "API key has expired",
					"type":    "authentication_error",
				},
			})
			return
		}

		// Apply limits
		if key.DailyLimit > 0 && key.DailyUsed >= key.DailyLimit {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": gin.H{
					"message": "Daily request limit exceeded",
					"type":    "rate_limit_exceeded",
				},
			})
			return
		}

		if key.RequestLimit > 0 && key.TotalUsed >= int64(key.RequestLimit) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": gin.H{
					"message": "Request limit exceeded",
					"type":    "rate_limit_exceeded",
				},
			})
			return
		}

		if key.TokenLimit > 0 && key.TokenUsed >= int64(key.TokenLimit) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": gin.H{
					"message": "Token limit exceeded",
					"type":    "rate_limit_exceeded",
				},
			})
			return
		}

		// Store key info in context for logging
		c.Set("api_key_id", key.ID)
		c.Set("api_key_name", key.Name)

		// Increment usage (async)
		go func() {
			database.DB.Model(&key).Updates(map[string]interface{}{
				"daily_used":   gorm.Expr("daily_used + 1"),
				"total_used":   gorm.Expr("total_used + 1"),
				"last_used_at": time.Now(),
			})
		}()

		c.Next()
	}
}
