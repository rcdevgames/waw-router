package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ─────────────────────────────────────────────────────────
// Anthropic request/response translation layer
// Accepts POST /v1/messages  (Anthropic format)
// Translates to OpenAI format, forwards, translates back
// ─────────────────────────────────────────────────────────

type anthropicMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"` // string or []contentBlock
}

type anthropicContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type anthropicRequest struct {
	Model         string             `json:"model"`
	MaxTokens     int                `json:"max_tokens"`
	System        interface{}        `json:"system"` // string or []contentBlock
	Messages      []anthropicMessage `json:"messages"`
	Temperature   *float64           `json:"temperature,omitempty"`
	TopP          *float64           `json:"top_p,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
}

type anthropicResponse struct {
	ID         string                  `json:"id"`
	Type       string                  `json:"type"`
	Role       string                  `json:"role"`
	Content    []anthropicContentBlock `json:"content"`
	Model      string                  `json:"model"`
	StopReason string                  `json:"stop_reason"`
	Usage      anthropicUsage          `json:"usage"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// OpenAI structures for translation
type openaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openaiRequest struct {
	Model       string          `json:"model"`
	Messages    []openaiMessage `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature *float64        `json:"temperature,omitempty"`
	TopP        *float64        `json:"top_p,omitempty"`
	Stop        []string        `json:"stop,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
}

type openaiResponse struct {
	ID      string `json:"id"`
	Choices []struct {
		Message      openaiMessage `json:"message"`
		FinishReason string        `json:"finish_reason"`
	} `json:"choices"`
	Model string `json:"model"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// HandleAnthropicMessages handles POST /v1/messages
// Accepts Anthropic API format, translates to/from OpenAI format
func HandleAnthropicMessages(c *gin.Context) {
	start := time.Now()
	requestID := uuid.New().String()

	// Get API key ID from middleware context
	var apiKeyID uint
	if id, exists := c.Get("api_key_id"); exists {
		if uid, ok := id.(uint); ok {
			apiKeyID = uid
		}
	}

	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"type":  "error",
			"error": gin.H{"type": "invalid_request_error", "message": "Invalid request body"},
		})
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	var anthropicReq anthropicRequest
	if err := json.Unmarshal(bodyBytes, &anthropicReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"type":  "error",
			"error": gin.H{"type": "invalid_request_error", "message": "Invalid JSON"},
		})
		return
	}

	// Translate Anthropic → OpenAI
	openaiReq := translateAnthropicToOpenAI(&anthropicReq)
	openaiBody, _ := json.Marshal(openaiReq)

	// Check combo resolution first
	var provider models.Provider
	var comboID uint
	var upstreamModel string
	requestedModel := anthropicReq.Model

	database.DB.Where("name = ? AND is_active = ?", requestedModel, true).
		Preload("Entries", func(db *gorm.DB) *gorm.DB { return db.Order("priority asc") }).
		First(&models.Combo{})

	var combo models.Combo
	if err := database.DB.
		Preload("Entries", func(db *gorm.DB) *gorm.DB { return db.Order("priority asc") }).
		Where("name = ? AND is_active = ?", requestedModel, true).
		First(&combo).Error; err == nil && combo.ID > 0 {
		comboID = combo.ID
		// Round-robin: rotate entries so each request starts from a different entry
		startIndex := getNextRRIndex(comboID, len(combo.Entries))
		rotatedEntries := rotateEntries(combo.Entries, startIndex)
		// Try combo entries in round-robin order
		for _, entry := range rotatedEntries {
			var p models.Provider
			if err := database.DB.Where("id = ? AND is_active = ?", entry.ProviderID, true).First(&p).Error; err != nil {
				continue
			}
			upstreamModel = entry.Model
			modifiedBody := replaceModel(openaiBody, entry.Model)

			respBody, latencyMs, tIn, tOut, upstreamErr := callUpstreamRaw(c, p, modifiedBody, false)
			logRequest(requestID, p.ID, comboID, apiKeyID, requestedModel, entry.Model,
				"POST", "/v1/messages", 0, latencyMs, tIn, tOut, c.ClientIP(), upstreamErr)

			if upstreamErr == nil && respBody != nil {
				// Translate OpenAI response → Anthropic response
				var oaiResp openaiResponse
				json.Unmarshal(respBody, &oaiResp)
				anthResp := translateOpenAIToAnthropic(&oaiResp, anthropicReq.Model)
				c.JSON(http.StatusOK, anthResp)
				return
			}
		}
		c.JSON(http.StatusBadGateway, gin.H{
			"type":  "error",
			"error": gin.H{"type": "api_error", "message": fmt.Sprintf("All providers in combo '%s' failed", combo.Name)},
		})
		return
	}

	// Direct routing
	if err := database.DB.Where("is_active = ?", true).Order("priority asc").First(&provider).Error; err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"type":  "error",
			"error": gin.H{"type": "api_error", "message": "No active providers available"},
		})
		return
	}
	upstreamModel = requestedModel

	respBody, latencyMs, tIn, tOut, upstreamErr := callUpstreamRaw(c, provider, openaiBody, false)
	logRequest(requestID, provider.ID, 0, apiKeyID, requestedModel, upstreamModel,
		"POST", "/v1/messages", 0, latencyMs, tIn, tOut, c.ClientIP(), upstreamErr)

	if upstreamErr != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"type":  "error",
			"error": gin.H{"type": "api_error", "message": upstreamErr.Error()},
		})
		return
	}

	var oaiResp openaiResponse
	json.Unmarshal(respBody, &oaiResp)
	anthResp := translateOpenAIToAnthropic(&oaiResp, anthropicReq.Model)
	_ = time.Since(start)
	c.JSON(http.StatusOK, anthResp)
}

// parseOpenAITokens extracts prompt_tokens and completion_tokens from an OpenAI JSON response
func parseOpenAITokens(body []byte) (int, int) {
	var resp struct {
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(body, &resp) == nil {
		return resp.Usage.PromptTokens, resp.Usage.CompletionTokens
	}
	return 0, 0
}

// callUpstreamRaw sends a request and returns the raw response body, latency, and token counts
func callUpstreamRaw(c *gin.Context, provider models.Provider, body []byte, stream bool) ([]byte, int64, int, int, error) {
	targetURL := provider.BaseURL
	if !strings.HasSuffix(targetURL, "/") {
		targetURL += "/"
	}
	targetURL += "chat/completions"

	req, err := http.NewRequest("POST", targetURL, bytes.NewBuffer(body))
	if err != nil {
		return nil, 0, 0, 0, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+provider.APIKey)

	client := &http.Client{Timeout: 120 * time.Second}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return nil, latency, 0, 0, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, latency, 0, 0, err
	}
	tokensIn, tokensOut := parseOpenAITokens(respBody)
	if resp.StatusCode >= 400 {
		return respBody, latency, tokensIn, tokensOut, fmt.Errorf("upstream returned %d", resp.StatusCode)
	}
	return respBody, latency, tokensIn, tokensOut, nil
}

// translateAnthropicToOpenAI converts an Anthropic messages request to OpenAI chat completions
func translateAnthropicToOpenAI(req *anthropicRequest) *openaiRequest {
	oai := &openaiRequest{
		Model:       req.Model,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stop:        req.StopSequences,
		Stream:      req.Stream,
	}

	// System message (Anthropic puts it at top level, not inside messages)
	if req.System != nil {
		sysText := extractText(req.System)
		if sysText != "" {
			oai.Messages = append(oai.Messages, openaiMessage{Role: "system", Content: sysText})
		}
	}

	// Translate messages
	for _, m := range req.Messages {
		oaiMsg := openaiMessage{
			Role:    m.Role,
			Content: extractText(m.Content),
		}
		oai.Messages = append(oai.Messages, oaiMsg)
	}

	return oai
}

// translateOpenAIToAnthropic converts an OpenAI chat completion response to Anthropic format
func translateOpenAIToAnthropic(resp *openaiResponse, model string) *anthropicResponse {
	assistantText := ""
	stopReason := "end_turn"
	if len(resp.Choices) > 0 {
		assistantText = resp.Choices[0].Message.Content
		if resp.Choices[0].FinishReason == "length" {
			stopReason = "max_tokens"
		}
	}

	return &anthropicResponse{
		ID:   resp.ID,
		Type: "message",
		Role: "assistant",
		Content: []anthropicContentBlock{
			{Type: "text", Text: assistantText},
		},
		Model:      model,
		StopReason: stopReason,
		Usage: anthropicUsage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
		},
	}
}

// extractText handles both string and []contentBlock formats for Anthropic content
func extractText(content interface{}) string {
	switch v := content.(type) {
	case string:
		return v
	case []interface{}:
		var parts []string
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				if m["type"] == "text" {
					parts = append(parts, fmt.Sprint(m["text"]))
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		b, _ := json.Marshal(content)
		return string(b)
	}
}
