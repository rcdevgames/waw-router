package database

import (
	"fmt"
	"log"
	"os"
	"strings"

	"waw-router/internal/models"

	sqliteEncrypt "github.com/h4rvey99/gorm-sqlcipher"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func InitDB() {
	dbKey := os.Getenv("DB_ENCRYPTION_KEY")
	if dbKey == "" {
		log.Fatal("FATAL: DB_ENCRYPTION_KEY environment variable is required")
	}

	if err := os.MkdirAll("data", 0755); err != nil {
		log.Fatalf("FATAL: Failed to create data directory: %v", err)
	}

	dsn := fmt.Sprintf("file:data/db.db?_pragma_key=%s&_pragma_cipher_page_size=4096", dbKey)

	// Use Warn mode - only show slow queries and errors
	logLevel := logger.Warn
	if strings.ToLower(os.Getenv("DB_LOG_LEVEL")) == "info" {
		logLevel = logger.Info
	}

	var err error
	DB, err = gorm.Open(sqliteEncrypt.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	})
	if err != nil {
		log.Fatalf("FATAL: Failed to connect to database: %v", err)
	}

	// Apply SQLite performance PRAGMAs
	sqlDB, _ := DB.DB()
	pragmas := []string{
		"PRAGMA journal_mode=WAL",    // Write-Ahead Logging for better concurrency
		"PRAGMA synchronous=NORMAL",  // Good balance of safety and speed
		"PRAGMA cache_size=-64000",   // 64MB cache (negative = KB)
		"PRAGMA temp_store=MEMORY",   // Temp tables in memory
		"PRAGMA busy_timeout=5000",   // Wait 5s for locks instead of failing
		"PRAGMA mmap_size=268435456", // 256MB memory-mapped I/O
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			log.Printf("[DB] Warning: %s failed: %v", p, err)
		}
	}

	// AutoMigrate - can be skipped with SKIP_MIGRATE=true for faster startup
	// after initial schema creation
	if strings.ToLower(os.Getenv("SKIP_MIGRATE")) != "true" {
		err = DB.AutoMigrate(
			&models.Admin{},
			&models.PasswordHistory{},
			&models.Provider{},
			&models.Combo{},
			&models.ComboEntry{},
			&models.APIKey{},
			&models.Config{},
			&models.ApiLog{},
		)
		if err != nil {
			log.Fatalf("FATAL: Failed to migrate database schema: %v", err)
		}
		log.Println("[DB] Schema migration complete")
	} else {
		log.Println("[DB] Skipping schema migration (SKIP_MIGRATE=true)")
	}

	log.Println("[DB] WAW Router database initialized (SQLite + SQLCipher, WAL mode)")
}
