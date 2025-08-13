package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	// Database Configuration
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	// Server Configuration
	Port string
	Host string

	// JWT Configuration
	JWTSecret    string
	JWTExpiresIn time.Duration

	// CORS Configuration
	CORSOrigins string
	CORSMethods string

	// Application Configuration
	AppEnv     string
	AppName    string
	AppVersion string

	// File Upload Configuration
	MaxFileSize int64
	UploadPath  string

	// Email Configuration
	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string

	// Redis Configuration
	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int
}

var AppConfig *Config

func LoadConfig() *Config {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// Parse JWT expires duration
	jwtExpires, err := time.ParseDuration(getEnv("JWT_EXPIRES_IN", "24h"))
	if err != nil {
		log.Printf("Invalid JWT_EXPIRES_IN format, using default 24h: %v", err)
		jwtExpires = 24 * time.Hour
	}

	// Parse max file size
	maxFileSize, err := strconv.ParseInt(getEnv("MAX_FILE_SIZE", "10485760"), 10, 64)
	if err != nil {
		log.Printf("Invalid MAX_FILE_SIZE format, using default 10MB: %v", err)
		maxFileSize = 10485760
	}

	// Parse Redis DB
	redisDB, err := strconv.Atoi(getEnv("REDIS_DB", "0"))
	if err != nil {
		log.Printf("Invalid REDIS_DB format, using default 0: %v", err)
		redisDB = 0
	}

	config := &Config{
		// Database Configuration
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", "1234"),
		DBName:     getEnv("DB_NAME", "woflo5"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),

		// Server Configuration
		Port: getEnv("PORT", "8080"),
		Host: getEnv("HOST", "localhost"),

		// JWT Configuration
		JWTSecret:    getEnv("JWT_SECRET", "your-super-secret-jwt-key"),
		JWTExpiresIn: jwtExpires,

		// CORS Configuration
		CORSOrigins: getEnv("CORS_ORIGINS", "http://localhost:3000,http://localhost:5173"),
		CORSMethods: getEnv("CORS_METHODS", "GET,POST,PUT,DELETE,PATCH,OPTIONS"),

		// Application Configuration
		AppEnv:     getEnv("APP_ENV", "development"),
		AppName:    getEnv("APP_NAME", "Workflow Automation Platform"),
		AppVersion: getEnv("APP_VERSION", "1.0.0"),

		// File Upload Configuration
		MaxFileSize: maxFileSize,
		UploadPath:  getEnv("UPLOAD_PATH", "./uploads"),

		// Email Configuration
		SMTPHost:     getEnv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:     getEnv("SMTP_PORT", "587"),
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", "noreply@yourcompany.com"),

		// Redis Configuration
		RedisHost:     getEnv("REDIS_HOST", "localhost"),
		RedisPort:     getEnv("REDIS_PORT", "6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       redisDB,
	}

	AppConfig = config
	return config
}

func (c *Config) GetDatabaseDSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.DBHost, c.DBPort, c.DBUser, c.DBPassword, c.DBName, c.DBSSLMode)
}

func (c *Config) GetServerAddress() string {
	return fmt.Sprintf("%s:%s", c.Host, c.Port)
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
