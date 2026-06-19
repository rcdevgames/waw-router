package handlers

import (
	"net/http"
	"strconv"
	"time"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ListStats returns usage summary and recent logs
func ListStats(c *gin.Context) {
	todayStart := time.Now().Truncate(24 * time.Hour)

	// Single query for all aggregate stats
	var agg struct {
		TotalRequests  int64 `json:"total_requests"`
		TodayRequests  int64 `json:"today_requests"`
		TotalTokensIn  int64 `json:"total_tokens_in"`
		TotalTokensOut int64 `json:"total_tokens_out"`
	}
	database.DB.Model(&models.ApiLog{}).
		Select(`COUNT(*) as total_requests,
			SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END) as today_requests,
			COALESCE(SUM(tokens_in),0) as total_tokens_in,
			COALESCE(SUM(tokens_out),0) as total_tokens_out`, todayStart).
		Scan(&agg)

	// Provider stats in one query
	type providerStat struct {
		Provider string `json:"provider"`
		Count    int64  `json:"count"`
	}
	var pStats []providerStat
	database.DB.Model(&models.ApiLog{}).
		Select("providers.name as provider, count(*) as count").
		Joins("left join providers on providers.id = api_logs.provider_id").
		Group("api_logs.provider_id").Order("count desc").Find(&pStats)

	c.JSON(http.StatusOK, gin.H{
		"today_requests":   agg.TodayRequests,
		"total_requests":   agg.TotalRequests,
		"total_tokens_in":  agg.TotalTokensIn,
		"total_tokens_out": agg.TotalTokensOut,
		"provider_stats":   pStats,
	})
}

// ListLogs returns paginated proxy logs
func ListLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	perPage, _ := strconv.Atoi(c.DefaultQuery("per_page", "50"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 50
	}
	offset := (page - 1) * perPage

	var total int64
	database.DB.Model(&models.ApiLog{}).Count(&total)

	var logs []models.ApiLog
	database.DB.Preload("Provider").Preload("Combo").
		Order("created_at desc").Offset(offset).Limit(perPage).Find(&logs)

	c.JSON(http.StatusOK, gin.H{
		"total":    total,
		"page":     page,
		"per_page": perPage,
		"logs":     logs,
	})
}

// Combos

type ComboInput struct {
	Name        string `json:"name" binding:"required"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	Strategy    string `json:"strategy"`
	IsActive    bool   `json:"is_active"`
}

type ComboEntryInput struct {
	ProviderID uint   `json:"provider_id" binding:"required"`
	Model      string `json:"model" binding:"required"`
	Priority   int    `json:"priority"`
}

func ListCombos(c *gin.Context) {
	var combos []models.Combo
	database.DB.Preload("Entries", func(db *gorm.DB) *gorm.DB {
		return db.Order("priority asc")
	}).Preload("Entries.Provider").Find(&combos)
	c.JSON(http.StatusOK, combos)
}

func CreateCombo(c *gin.Context) {
	var input struct {
		Name        string            `json:"name" binding:"required"`
		DisplayName string            `json:"display_name"`
		Description string            `json:"description"`
		Strategy    string            `json:"strategy"`
		IsActive    bool              `json:"is_active"`
		Entries     []ComboEntryInput `json:"entries" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	if input.Strategy == "" {
		input.Strategy = "fallback"
	}

	combo := models.Combo{
		Name: input.Name, DisplayName: input.DisplayName,
		Description: input.Description, Strategy: input.Strategy,
		IsActive: true,
	}
	tx := database.DB.Begin()
	if err := tx.Create(&combo).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Nama combo sudah dipakai"})
		return
	}
	for _, e := range input.Entries {
		entry := models.ComboEntry{
			ComboID: combo.ID, ProviderID: e.ProviderID,
			Model: e.Model, Priority: e.Priority,
		}
		if err := tx.Create(&entry).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menambah entries"})
			return
		}
	}
	tx.Commit()
	database.DB.Preload("Entries.Provider").First(&combo, combo.ID)
	c.JSON(http.StatusCreated, combo)
}

func DeleteCombo(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	tx := database.DB.Begin()
	tx.Where("combo_id = ?", id).Delete(&models.ComboEntry{})
	tx.Delete(&models.Combo{}, id)
	tx.Commit()
	c.JSON(http.StatusOK, gin.H{"message": "Combo dihapus"})
}

func UpdateCombo(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var combo models.Combo
	if err := database.DB.First(&combo, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Combo tidak ditemukan"})
		return
	}

	var input struct {
		Name        string            `json:"name" binding:"required"`
		DisplayName string            `json:"display_name"`
		Description string            `json:"description"`
		Strategy    string            `json:"strategy"`
		IsActive    *bool             `json:"is_active"`
		Entries     []ComboEntryInput `json:"entries" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	if input.Strategy == "" {
		input.Strategy = "fallback"
	}

	tx := database.DB.Begin()

	// Update combo fields
	combo.Name = input.Name
	combo.DisplayName = input.DisplayName
	combo.Description = input.Description
	combo.Strategy = input.Strategy
	if input.IsActive != nil {
		combo.IsActive = *input.IsActive
	}
	if err := tx.Save(&combo).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "Nama combo sudah dipakai"})
		return
	}

	// Delete old entries and recreate
	tx.Where("combo_id = ?", id).Delete(&models.ComboEntry{})
	for i, e := range input.Entries {
		entry := models.ComboEntry{
			ComboID:    combo.ID,
			ProviderID: e.ProviderID,
			Model:      e.Model,
			Priority:   e.Priority,
		}
		if entry.Priority == 0 {
			entry.Priority = i + 1
		}
		if err := tx.Create(&entry).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memperbarui entries"})
			return
		}
	}

	tx.Commit()
	database.DB.Preload("Entries", func(db *gorm.DB) *gorm.DB { return db.Order("priority asc") }).Preload("Entries.Provider").First(&combo, id)
	c.JSON(http.StatusOK, combo)
}

// ModelStats returns per-model usage statistics
type modelStatRow struct {
	Model          string  `json:"model"`
	TotalRequests  int64   `json:"total_requests"`
	TotalTokensIn  int64   `json:"total_tokens_in"`
	TotalTokensOut int64   `json:"total_tokens_out"`
	AvgLatencyMs   float64 `json:"avg_latency_ms"`
	LastUsedAt     string  `json:"last_used_at"`
}

func ModelStats(c *gin.Context) {
	var rows []modelStatRow
	database.DB.Model(&models.ApiLog{}).
		Select(`model,
			COUNT(*) as total_requests,
			COALESCE(SUM(tokens_in),0) as total_tokens_in,
			COALESCE(SUM(tokens_out),0) as total_tokens_out,
			COALESCE(ROUND(AVG(latency_ms), 2),0) as avg_latency_ms,
			MAX(created_at) as last_used_at`).
		Group("model").
		Order("total_requests desc").
		Scan(&rows)

	// Enrich with provider mapping from combos
	var combos []models.Combo
	database.DB.Preload("Entries", func(db *gorm.DB) *gorm.DB {
		return db.Order("priority asc")
	}).Preload("Entries.Provider").Where("is_active = ?", true).Find(&combos)

	comboMap := make(map[string][]gin.H)
	for _, combo := range combos {
		var providers []gin.H
		for _, e := range combo.Entries {
			providers = append(providers, gin.H{
				"provider_name":  e.Provider.Name,
				"upstream_model": e.Model,
			})
		}
		comboMap[combo.Name] = providers
	}

	type enrichedStat struct {
		modelStatRow
		Providers []gin.H `json:"providers"`
	}

	result := make([]enrichedStat, 0, len(rows))
	for _, r := range rows {
		es := enrichedStat{modelStatRow: r}
		if p, ok := comboMap[r.Model]; ok {
			es.Providers = p
		}
		result = append(result, es)
	}

	c.JSON(http.StatusOK, result)
}
