package handlers

import (
	"net/http"
	"strings"
	"unicode"

	"waw-router/internal/database"
	"waw-router/internal/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// GetAdminInfo returns the current admin's info (username, has_changed_password)
func GetAdminInfo(c *gin.Context) {
	uid, _ := c.Get("uid")
	var admin models.Admin
	if err := database.DB.First(&admin, uid).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Admin tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":                   admin.ID,
		"username":             admin.Username,
		"has_changed_password": admin.HasChangedPassword,
	})
}

// ChangePasswordRequest for changing password
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password" binding:"required"`
}

// ChangePassword handles password changes
func ChangePassword(c *gin.Context) {
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Input tidak valid"})
		return
	}

	uid, _ := c.Get("uid")
	var admin models.Admin
	if err := database.DB.First(&admin, uid).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Admin tidak ditemukan"})
		return
	}

	// If password was changed before, require old password
	if admin.HasChangedPassword {
		if req.OldPassword == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password saat ini wajib diisi"})
			return
		}
		if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.OldPassword)); err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Password saat ini salah"})
			return
		}
	}

	// Validate new password strength
	if msg := checkPasswordStrength(req.NewPassword); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}

	// Check password history - can't reuse old passwords
	var history []models.PasswordHistory
	database.DB.Where("admin_id = ?", admin.ID).Find(&history)
	for _, h := range history {
		if err := bcrypt.CompareHashAndPassword([]byte(h.Password), []byte(req.NewPassword)); err == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password sudah pernah digunakan sebelumnya"})
			return
		}
	}

	// Hash new password
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal hash password"})
		return
	}

	// Save old password to history (only if it was ever changed)
	if admin.HasChangedPassword {
		database.DB.Create(&models.PasswordHistory{
			AdminID:  admin.ID,
			Password: admin.Password,
		})
	}

	// Update admin
	admin.Password = string(hash)
	admin.HasChangedPassword = true
	database.DB.Save(&admin)

	c.JSON(http.StatusOK, gin.H{"message": "Password berhasil diubah"})
}

// checkPasswordStrength validates password and returns error message or empty string
func checkPasswordStrength(pw string) string {
	if len(pw) < 8 {
		return "Password minimal 8 karakter"
	}
	var hasUpper, hasLower, hasDigit bool
	for _, c := range pw {
		switch {
		case unicode.IsUpper(c):
			hasUpper = true
		case unicode.IsLower(c):
			hasLower = true
		case unicode.IsDigit(c):
			hasDigit = true
		}
	}
	if !hasUpper {
		return "Password harus mengandung minimal 1 huruf besar"
	}
	if !hasLower {
		return "Password harus mengandung minimal 1 huruf kecil"
	}
	if !hasDigit {
		return "Password harus mengandung minimal 1 angka"
	}
	return ""
}

// ChangeUsernameRequest for changing username
type ChangeUsernameRequest struct {
	NewUsername string `json:"new_username" binding:"required"`
}

// ChangeUsername changes the current admin's username
func ChangeUsername(c *gin.Context) {
	var req ChangeUsernameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Input tidak valid"})
		return
	}

	req.NewUsername = strings.ToLower(strings.TrimSpace(req.NewUsername))
	if len(req.NewUsername) < 3 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Username minimal 3 karakter"})
		return
	}

	uid, _ := c.Get("uid")
	var admin models.Admin
	if err := database.DB.First(&admin, uid).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Admin tidak ditemukan"})
		return
	}

	// Check if username is already taken by another admin
	var count int64
	database.DB.Model(&models.Admin{}).Where("username = ? AND id != ?", req.NewUsername, admin.ID).Count(&count)
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Username sudah dipakai"})
		return
	}

	admin.Username = req.NewUsername
	database.DB.Save(&admin)

	c.JSON(http.StatusOK, gin.H{"message": "Username berhasil diubah", "username": admin.Username})
}
