package models

import (
	"time"

	"gorm.io/gorm"
)

// Admin represents an admin user who can manage the gateway
type Admin struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	Username           string         `gorm:"uniqueIndex;not null" json:"username"`
	Password           string         `gorm:"not null" json:"-"`
	HasChangedPassword bool           `gorm:"default:false" json:"has_changed_password"`
	Role               string         `gorm:"default:admin" json:"role"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}

// PasswordHistory stores previous password hashes to prevent reuse
type PasswordHistory struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	AdminID   uint      `gorm:"not null;index" json:"admin_id"`
	Password  string    `gorm:"not null" json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// Provider represents an LLM provider connection.
// Auth types: apikey (default) or oauth.
// For apikey: APIKey field holds the key.
// For oauth: OAuth fields hold tokens and client credentials.
type Provider struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Name     string `gorm:"uniqueIndex;not null" json:"name"`
	Type     string `gorm:"default:openai-compatible" json:"type"` // openai-compatible, antigravity, github, kiro, gemini
	AuthType string `gorm:"default:apikey" json:"auth_type"`       // apikey, oauth
	BaseURL  string `gorm:"not null" json:"base_url"`
	Model    string `gorm:"default:gpt-4o-mini" json:"model"` // default model for testing / direct routing
	APIKey   string `json:"api_key"`                          // apikey for apikey auth, or access_token for oauth
	Priority int    `gorm:"default:1" json:"priority"`
	IsActive bool   `gorm:"default:true" json:"is_active"`

	// OAuth fields (for auth_type=oauth)
	Email        string     `json:"email,omitempty"`
	AccessToken  string     `gorm:"type:text" json:"access_token,omitempty"`
	RefreshToken string     `gorm:"type:text" json:"refresh_token,omitempty"`
	TokenExpiry  *time.Time `json:"token_expiry,omitempty"`
	Scope        string     `json:"scope,omitempty"`
	ProjectID    string     `json:"project_id,omitempty"` // Antigravity (Google Cloud project)

	// OAuth client credentials (if self-hosted OAuth)
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
	AuthURL      string `json:"auth_url,omitempty"`
	TokenURL     string `json:"token_url,omitempty"`
	RedirectURI  string `json:"redirect_uri,omitempty"`

	// Provider-specific data (JSON blob)
	ProviderData string `gorm:"type:text" json:"provider_data,omitempty"` // copilotToken, githubUserId, etc.

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// Combo represents a virtual model that aggregates multiple provider/model fallbacks
type Combo struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Name        string         `gorm:"uniqueIndex;not null" json:"name"`
	DisplayName string         `json:"display_name"`
	Description string         `json:"description"`
	Strategy    string         `gorm:"default:fallback" json:"strategy"`
	IsActive    bool           `gorm:"default:true" json:"is_active"`
	Entries     []ComboEntry   `gorm:"foreignKey:ComboID" json:"entries,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// ComboEntry is one fallback step inside a combo
type ComboEntry struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	ComboID    uint           `gorm:"not null;index" json:"combo_id"`
	ProviderID uint           `gorm:"not null" json:"provider_id"`
	Provider   Provider       `gorm:"foreignKey:ProviderID" json:"provider,omitempty"`
	Model      string         `gorm:"not null" json:"model"`
	Priority   int            `gorm:"default:1" json:"priority"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

// APIKey is a per-client key for rate limiting / usage tracking
type APIKey struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Key           string     `gorm:"uniqueIndex;not null" json:"key"`
	Name          string     `json:"name"`
	IsActive      bool       `gorm:"default:true" json:"is_active"`
	AllowedModels string     `gorm:"type:text" json:"allowed_models"`   // comma-separated: wawaw-pro,wawaw-gretong (empty=all)
	DailyLimit    int        `gorm:"default:0" json:"daily_limit"`      // 0 = unlimited
	RequestLimit  int        `gorm:"default:0" json:"request_limit"`    // 0 = unlimited
	DailyUsed     int        `gorm:"default:0" json:"daily_used"`       // resets daily
	TotalUsed     int64      `gorm:"default:0" json:"total_used"`       // lifetime
	TokenLimit    int        `gorm:"default:0" json:"token_limit"`      // 0 = unlimited
	TokenUsed     int64      `gorm:"default:0" json:"token_used"`       // lifetime tokens used
	ExpiresAt     *time.Time `json:"expires_at"`                        // nil = never expires
	LastResetDate string     `gorm:"default:''" json:"last_reset_date"` // YYYY-MM-DD
	LastUsedAt    *time.Time `json:"last_used_at"`
	RequestCount  int64      `gorm:"default:0" json:"request_count"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Config stores application settings as key-value pairs
type Config struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Key       string    `gorm:"uniqueIndex;not null" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ApiLog records every proxied call for usage monitoring
type ApiLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ProviderID uint      `gorm:"index:idx_apilog_provider" json:"provider_id"`
	Provider   Provider  `gorm:"foreignKey:ProviderID" json:"provider,omitempty"`
	ComboID    uint      `gorm:"index:idx_apilog_combo" json:"combo_id"`
	Combo      Combo     `gorm:"foreignKey:ComboID" json:"combo,omitempty"`
	APIKeyID   uint      `gorm:"index:idx_apilog_apikey" json:"api_key_id"`
	APIKey     APIKey    `gorm:"foreignKey:APIKeyID" json:"api_key,omitempty"`
	Model      string    `gorm:"index:idx_apilog_model" json:"model"`
	Upstream   string    `json:"upstream_model"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	StatusCode int       `json:"status_code"`
	LatencyMs  int64     `json:"latency_ms"`
	TokensIn   int       `json:"tokens_in"`
	TokensOut  int       `json:"tokens_out"`
	RequestID  string    `json:"request_id"`
	ClientIP   string    `json:"client_ip"`
	Error      string    `gorm:"type:text" json:"error,omitempty"`
	CreatedAt  time.Time `gorm:"index:idx_apilog_created" json:"created_at"`
}
