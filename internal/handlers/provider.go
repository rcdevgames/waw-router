package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
)

type ProviderInput struct {
	Name     string `json:"name" binding:"required"`
	BaseURL  string `json:"base_url" binding:"required"`
	Model    string `json:"model"`
	APIKey   string `json:"api_key"`
	Priority int    `json:"priority"`
	Type     string `json:"type" binding:"required"`
	IsActive bool   `json:"is_active"`
}

func ListProviders(c *gin.Context) {
	var providers []models.Provider
	database.DB.Order("priority asc").Find(&providers)
	c.JSON(http.StatusOK, providers)
}

func AddProvider(c *gin.Context) {
	var input ProviderInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	provider := models.Provider{
		Name: input.Name, BaseURL: input.BaseURL, Model: input.Model, APIKey: input.APIKey,
		Priority: input.Priority, Type: input.Type, IsActive: true,
	}
	if err := database.DB.Create(&provider).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menambah provider (nama harus unik)"})
		return
	}
	c.JSON(http.StatusCreated, provider)
}

func UpdateProvider(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var input ProviderInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	var provider models.Provider
	if err := database.DB.First(&provider, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Provider tidak ditemukan"})
		return
	}
	provider.Name = input.Name
	provider.BaseURL = input.BaseURL
	provider.Model = input.Model
	provider.APIKey = input.APIKey
	provider.Priority = input.Priority
	provider.Type = input.Type
	provider.IsActive = input.IsActive
	database.DB.Save(&provider)
	c.JSON(http.StatusOK, provider)
}

func DeleteProvider(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	if err := database.DB.Delete(&models.Provider{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menghapus provider"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Provider dihapus"})
}

func ToggleProviderStatus(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var provider models.Provider
	if err := database.DB.First(&provider, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Provider tidak ditemukan"})
		return
	}
	provider.IsActive = !provider.IsActive
	database.DB.Save(&provider)
	c.JSON(http.StatusOK, gin.H{"is_active": provider.IsActive})
}

// TestProvider sends a lightweight test request to verify the provider is working
func TestProvider(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var provider models.Provider
	if err := database.DB.First(&provider, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Provider tidak ditemukan"})
		return
	}

	// Build a minimal chat completion request
	// Use provider's configured model, fallback to gpt-4o-mini
	testModel := provider.Model
	if testModel == "" {
		testModel = "gpt-4o-mini"
	}
	testBody := map[string]interface{}{
		"model":      testModel,
		"messages":   []map[string]string{{"role": "user", "content": "Say OK if you can hear me."}},
		"max_tokens": 5,
	}
	bodyBytes, _ := json.Marshal(testBody)

	targetURL := provider.BaseURL
	if targetURL[len(targetURL)-1] != '/' {
		targetURL += "/"
	}

	// Try common paths and log each attempt
	paths := []string{"chat/completions"}
	client := &http.Client{Timeout: 30 * time.Second}

	type attemptLog struct {
		URL        string                 `json:"url"`
		StatusCode int                    `json:"status_code"`
		LatencyMs  int64                  `json:"latency_ms"`
		Response   map[string]interface{} `json:"response,omitempty"`
		Error      string                 `json:"error,omitempty"`
	}

	var attempts []attemptLog
	var successAttempt *attemptLog

	for _, p := range paths {
		u := targetURL + p
		req, reqErr := http.NewRequest("POST", u, bytes.NewBuffer(bodyBytes))
		if reqErr != nil {
			attempts = append(attempts, attemptLog{URL: u, Error: reqErr.Error()})
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+provider.APIKey)

		start := time.Now()
		resp, err := client.Do(req)
		latency := time.Since(start).Milliseconds()

		attempt := attemptLog{URL: u, LatencyMs: latency}

		if err != nil {
			attempt.Error = err.Error()
			attempts = append(attempts, attempt)
			continue
		}

		attempt.StatusCode = resp.StatusCode
		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		attempt.Response = result
		attempts = append(attempts, attempt)

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			successAttempt = &attempts[len(attempts)-1]
			break
		}
	}

	if successAttempt != nil {
		c.JSON(http.StatusOK, gin.H{
			"status":   "ok",
			"message":  fmt.Sprintf("Provider '%s' responded OK (status %d)", provider.Name, successAttempt.StatusCode),
			"latency":  successAttempt.LatencyMs,
			"path":     successAttempt.URL,
			"sample":   successAttempt.Response,
			"model":    testModel,
			"attempts": attempts,
		})
		return
	}

	c.JSON(http.StatusBadGateway, gin.H{
		"status":   "failed",
		"message":  fmt.Sprintf("Provider '%s' test failed", provider.Name),
		"model":    testModel,
		"attempts": attempts,
	})
}

// helpers
func mustParseURL(s string) *url.URL {
	u, _ := url.Parse(s)
	return u
}
