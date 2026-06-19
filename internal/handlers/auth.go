package handlers

import (
	"net/http"
	"os"
	"strings"

	"waw-router/internal/database"
	"waw-router/internal/middleware"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type LoginRequest struct {
	Username string `json:"username" form:"username" binding:"required"`
	Password string `json:"password" form:"password" binding:"required"`
}

func Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		c.HTML(http.StatusOK, "login.html", gin.H{"error": "Username dan password wajib diisi"})
		return
	}

	var admin models.Admin
	if err := database.DB.Where("username = ?", strings.ToLower(req.Username)).First(&admin).Error; err != nil {
		c.HTML(http.StatusOK, "login.html", gin.H{"error": "Username atau password salah"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.Password)); err != nil {
		c.HTML(http.StatusOK, "login.html", gin.H{"error": "Username atau password salah"})
		return
	}

	token, err := middleware.IssueToken(admin.ID, admin.Username)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "login.html", gin.H{"error": "Gagal membuat token"})
		return
	}

	maxAge := 3600 * 24
	c.SetCookie("session_token", token, maxAge, "/", "", false, true)
	c.Redirect(http.StatusFound, "/dashboard")
}

func Logout(c *gin.Context) {
	c.SetCookie("session_token", "", -1, "/", "", false, true)
	c.Redirect(http.StatusFound, "/login")
}

// BootstrapAdmin creates the first admin from env vars on initial run
func BootstrapAdmin() {
	username := strings.ToLower(os.Getenv("ADMIN_USERNAME"))
	password := os.Getenv("ADMIN_PASSWORD")

	if username == "" || password == "" {
		return
	}

	var count int64
	database.DB.Model(&models.Admin{}).Count(&count)
	if count > 0 {
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return
	}

	admin := models.Admin{
		Username: username,
		Password: string(hash),
	}
	database.DB.Create(&admin)
}
