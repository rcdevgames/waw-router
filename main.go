package main

import (
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"

	"waw-router/internal/database"
	"waw-router/internal/handlers"
	"waw-router/internal/middleware"
	"waw-router/internal/proxy"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

//go:embed web/templates/*.html
var templateFS embed.FS

//go:embed web/templates/partials/*.html
var partialsFS embed.FS

//go:embed all:web/static
var staticFS embed.FS

func main() {
	_ = godotenv.Load()
	database.InitDB()
	handlers.BootstrapAdmin()

	host := getEnv("SERVER_HOST", "0.0.0.0")
	port := getEnv("SERVER_PORT", "80")
	addr := host + ":" + port

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	tmpl, err := loadTemplates()
	if err != nil {
		log.Fatalf("Failed to load templates: %v", err)
	}
	r.SetHTMLTemplate(tmpl)

	staticSub, _ := fs.Sub(staticFS, "web/static")
	r.StaticFS("/static", http.FS(staticSub))

	// Serve partial HTML files for dashboard sections
	partialsSub, _ := fs.Sub(partialsFS, "web/templates/partials")
	r.StaticFS("/partials", http.FS(partialsSub))

	// ── Public Routes ──────────────────────────────────
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/dashboard") })
	r.GET("/login", func(c *gin.Context) {
		c.HTML(http.StatusOK, "login.html", gin.H{"error": ""})
	})
	r.POST("/login", handlers.Login)
	r.GET("/logout", handlers.Logout)
	r.GET("/dashboard", func(c *gin.Context) {
		c.HTML(http.StatusOK, "dashboard.html", gin.H{})
	})

	// ── Proxy Routes (API key protected) ───────────────
	v1 := r.Group("/v1")
	v1.Use(middleware.ValidateAPIKey())
	{
		// OpenAI-compatible
		v1.POST("/chat/completions", proxy.HandleChatCompletions)
		v1.POST("/completions", proxy.HandleChatCompletions)
		v1.OPTIONS("/chat/completions", func(c *gin.Context) { c.Status(http.StatusNoContent) })

		// Anthropic-compatible
		v1.POST("/messages", proxy.HandleAnthropicMessages)
		v1.OPTIONS("/messages", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}

	// ── Public Routes ──────────────────────────────────
	r.GET("/v1/models", handlers.ListModels)

	// ── Admin API (JWT-protected) ──────────────────────
	admin := r.Group("/api/admin")
	admin.Use(middleware.RequireAuth())
	{
		admin.GET("/me", handlers.GetAdminInfo)
		admin.POST("/change-password", handlers.ChangePassword)
		admin.POST("/change-username", handlers.ChangeUsername)

		admin.GET("/providers", handlers.ListProviders)
		admin.POST("/providers", handlers.AddProvider)
		admin.PUT("/providers/:id", handlers.UpdateProvider)
		admin.DELETE("/providers/:id", handlers.DeleteProvider)
		admin.POST("/providers/:id/toggle", handlers.ToggleProviderStatus)
		admin.POST("/providers/:id/test", handlers.TestProvider)

		admin.GET("/combos", handlers.ListCombos)
		admin.POST("/combos", handlers.CreateCombo)
		admin.PUT("/combos/:id", handlers.UpdateCombo)
		admin.DELETE("/combos/:id", handlers.DeleteCombo)

		admin.GET("/stats", handlers.ListStats)
		admin.GET("/model-stats", handlers.ModelStats)
		admin.GET("/logs", handlers.ListLogs)

		// API Key management
		admin.GET("/apikeys", handlers.ListAPIKeys)
		admin.POST("/apikeys", handlers.CreateAPIKey)
		admin.DELETE("/apikeys/:id", handlers.DeleteAPIKey)
		admin.POST("/apikeys/:id/toggle", handlers.ToggleAPIKey)
		admin.PUT("/apikeys/:id", handlers.UpdateAPIKey)
		admin.GET("/apikeys/:id/full", handlers.GetAPIKeyFull)

		// Config management
		admin.GET("/config/:key", handlers.GetConfig)
		admin.POST("/config", handlers.SetConfig)
	}

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "app": "waw-router", "version": "1.0.0"})
	})

	log.Printf("[WAW Router] Starting on http://%s", addr)
	log.Printf("[WAW Router] Login: http://%s/login", addr)
	log.Printf("[WAW Router] Proxy: http://%s/v1/chat/completions", addr)
	log.Printf("[WAW Router] Proxy: http://%s/v1/messages", addr)

	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadTemplates() (*template.Template, error) {
	return template.ParseFS(templateFS, "web/templates/*.html")
}
