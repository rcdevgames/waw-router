package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Round-robin counters per combo ID
var (
	rrCounters   = make(map[uint]*uint64)
	rrCountersMu sync.Mutex
)

type chatRequest struct {
	Model string `json:"model"`
}

// getNextRRIndex returns the next round-robin starting index for a combo
func getNextRRIndex(comboID uint, totalEntries int) int {
	rrCountersMu.Lock()
	counter, ok := rrCounters[comboID]
	if !ok {
		var v uint64
		counter = &v
		rrCounters[comboID] = counter
	}
	rrCountersMu.Unlock()
	idx := atomic.AddUint64(counter, 1) - 1
	return int(idx) % totalEntries
}

// rotateEntries rotates entries so that startIndex becomes the first element
func rotateEntries[T any](entries []T, startIndex int) []T {
	n := len(entries)
	if n <= 1 || startIndex <= 0 {
		return entries
	}
	startIndex = startIndex % n
	rotated := make([]T, n)
	copy(rotated, entries[startIndex:])
	copy(rotated[n-startIndex:], entries[:startIndex])
	return rotated
}

// HandleChatCompletions forwards incoming OpenAI-compatible requests to the best provider
// or a combo (model alias with fallback chain)
func HandleChatCompletions(c *gin.Context) {
	requestID := uuid.New().String()

	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	// Auto-inject stream_options for usage tracking in streaming requests
	var bodyMap map[string]interface{}
	if json.Unmarshal(bodyBytes, &bodyMap) == nil {
		if s, ok := bodyMap["stream"]; ok {
			if b, ok := s.(bool); ok && b {
				if _, hasOpts := bodyMap["stream_options"]; !hasOpts {
					bodyMap["stream_options"] = map[string]interface{}{"include_usage": true}
					bodyBytes, _ = json.Marshal(bodyMap)
				}
			}
		}
	}

	var req chatRequest
	_ = json.Unmarshal(bodyBytes, &req)
	requestedModel := req.Model

	clientIP := c.ClientIP()

	// Get API key ID from middleware context
	var apiKeyID uint
	if id, exists := c.Get("api_key_id"); exists {
		if uid, ok := id.(uint); ok {
			apiKeyID = uid
		}
	}

	// 1. Try resolving as a combo first
	var (
		provider      models.Provider
		combo         models.Combo
		comboID       uint
		upstreamModel string
	)

	comboResolved := false
	if requestedModel != "" {
		if err := database.DB.
			Preload("Entries", func(db *gorm.DB) *gorm.DB {
				return db.Order("priority asc")
			}).
			Where("name = ? AND is_active = ?", requestedModel, true).
			First(&combo).Error; err == nil && combo.ID > 0 {

			comboResolved = true
			comboID = combo.ID

			// Round-robin: rotate entries so each request starts from a different entry
			startIndex := getNextRRIndex(comboID, len(combo.Entries))
			rotatedEntries := rotateEntries(combo.Entries, startIndex)

			// Try each entry in round-robin order
			var lastErr error
			attempted := false
			for _, entry := range rotatedEntries {
				var p models.Provider
				if err := database.DB.Where("id = ? AND is_active = ?", entry.ProviderID, true).First(&p).Error; err != nil {
					lastErr = err
					continue
				}
				attempted = true
				// Modify model in body if combo entry specifies a different upstream model
				upstreamModel = entry.Model
				modifiedBody := replaceModel(bodyBytes, entry.Model)

				status, latency, tIn, tOut, upstreamErr := callUpstream(c, p, modifiedBody)
				logRequest(requestID, p.ID, comboID, apiKeyID, requestedModel, entry.Model,
					c.Request.Method, c.Request.URL.Path, status, latency, tIn, tOut, clientIP, upstreamErr)
				if upstreamErr == nil && status < 400 {
					return
				}
				lastErr = upstreamErr
			}
			// All combo entries failed or no active providers
			if !attempted {
				lastErr = fmt.Errorf("no active providers in combo '%s'", combo.Name)
			}
			c.JSON(http.StatusBadGateway, gin.H{
				"error": gin.H{
					"message": fmt.Sprintf("All providers in combo '%s' failed: %v", combo.Name, lastErr),
					"type":    "bad_gateway",
				},
			})
			return
		}
	}

	_ = comboResolved

	// 2. Direct routing: pick highest-priority active provider
	if err := database.DB.Where("is_active = ?", true).Order("priority asc").First(&provider).Error; err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": gin.H{"message": "No active providers available", "type": "server_error"},
		})
		return
	}
	upstreamModel = requestedModel // pass through unchanged

	status, latency, tIn, tOut, upstreamErr := callUpstream(c, provider, bodyBytes)
	logRequest(requestID, provider.ID, 0, apiKeyID, requestedModel, upstreamModel,
		c.Request.Method, c.Request.URL.Path, status, latency, tIn, tOut, clientIP, upstreamErr)
}

// callUpstream forwards a request to the provider, streams response, and returns status+latency+tokens
func callUpstream(c *gin.Context, provider models.Provider, body []byte) (int, int64, int, int, error) {
	targetURL := provider.BaseURL
	if c.Request.URL.Path == "/v1/chat/completions" &&
		!strings.Contains(targetURL, "/chat/completions") {
		if strings.HasSuffix(targetURL, "/") {
			targetURL = strings.TrimSuffix(targetURL, "/")
		}
		targetURL = targetURL + "/chat/completions"
	}

	// Detect if request is streaming
	var reqBody map[string]interface{}
	isStream := false
	if json.Unmarshal(body, &reqBody) == nil {
		if s, ok := reqBody["stream"]; ok {
			if b, ok := s.(bool); ok && b {
				isStream = true
			}
		}
	}

	req, err := http.NewRequest(c.Request.Method, targetURL, bytes.NewBuffer(body))
	if err != nil {
		return 500, 0, 0, 0, err
	}

	for k, vv := range c.Request.Header {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("Authorization", "Bearer "+provider.APIKey)

	client := &http.Client{Timeout: 120 * time.Second}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return 502, latency, 0, 0, err
	}
	defer resp.Body.Close()

	for k, vv := range resp.Header {
		for _, v := range vv {
			c.Header(k, v)
		}
	}

	var tokensIn, tokensOut int

	if isStream || strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		// Streaming: pipe SSE chunks, parse usage from last chunk
		c.Status(resp.StatusCode)
		scanner := bufio.NewScanner(resp.Body)
		var responseLen int
		for scanner.Scan() {
			line := scanner.Text()
			c.Writer.WriteString(line + "\n")
			c.Writer.Flush()

			// Parse SSE data lines for usage info
			if strings.HasPrefix(line, "data: ") && line != "data: [DONE]" {
				data := strings.TrimPrefix(line, "data: ")
				responseLen += len(data)
				var chunk struct {
					Usage *struct {
						PromptTokens     int `json:"prompt_tokens"`
						CompletionTokens int `json:"completion_tokens"`
					} `json:"usage"`
				}
				if json.Unmarshal([]byte(data), &chunk) == nil && chunk.Usage != nil {
					tokensIn = chunk.Usage.PromptTokens
					tokensOut = chunk.Usage.CompletionTokens
				}
			}
		}
		// Fallback: estimate tokens if provider didn't include usage (~4 chars per token)
		if tokensIn == 0 && tokensOut == 0 {
			tokensIn = len(body) / 4
			tokensOut = responseLen / 4
		}
	} else {
		// Non-streaming: read body, parse tokens, then write to client
		respBody, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			c.Status(resp.StatusCode)
			return resp.StatusCode, latency, 0, 0, readErr
		}

		// Parse usage from OpenAI response
		var usageResp struct {
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(respBody, &usageResp) == nil {
			tokensIn = usageResp.Usage.PromptTokens
			tokensOut = usageResp.Usage.CompletionTokens
		}

		c.Status(resp.StatusCode)
		c.Writer.Write(respBody)
	}

	if resp.StatusCode >= 400 {
		return resp.StatusCode, latency, tokensIn, tokensOut, fmt.Errorf("upstream returned status %d", resp.StatusCode)
	}
	return resp.StatusCode, latency, tokensIn, tokensOut, nil
}

// replaceModel swaps the "model" field in a JSON body without re-marshalling everything
func replaceModel(body []byte, newModel string) []byte {
	var m map[string]interface{}
	if err := json.Unmarshal(body, &m); err != nil {
		return body
	}
	m["model"] = newModel
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

// logRequest writes an ApiLog row asynchronously and updates APIKey token usage
func logRequest(reqID string, providerID, comboID, apiKeyID uint, model, upstream string,
	method, path string, status int, latency int64, tokensIn, tokensOut int,
	clientIP string, err error) {
	entry := models.ApiLog{
		ProviderID: providerID,
		ComboID:    comboID,
		APIKeyID:   apiKeyID,
		Model:      model,
		Upstream:   upstream,
		Method:     method,
		Path:       path,
		StatusCode: status,
		LatencyMs:  latency,
		TokensIn:   tokensIn,
		TokensOut:  tokensOut,
		RequestID:  reqID,
		ClientIP:   clientIP,
	}
	if err != nil {
		entry.Error = err.Error()
	}
	// write async so it never blocks the response
	go func() {
		if e := database.DB.Create(&entry).Error; e != nil {
			fmt.Fprintf(os.Stderr, "[log] failed to write api log: %v\n", e)
		}
		// Update APIKey token usage
		if apiKeyID > 0 && (tokensIn > 0 || tokensOut > 0) {
			totalTokens := int64(tokensIn + tokensOut)
			database.DB.Model(&models.APIKey{}).Where("id = ?", apiKeyID).
				Update("token_used", gorm.Expr("token_used + ?", totalTokens))
		}
	}()
}
