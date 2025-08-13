package handlers

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/microsoft/go-mssqldb"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
	"woflo/database"
	"woflo/models"
	"woflo/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CredentialHandler handles credential management operations
// Frontend usage: Used in CredentialManagement component for storing external service credentials
type CredentialHandler struct {
	db *gorm.DB
}

func NewCredentialHandler() *CredentialHandler {
	return &CredentialHandler{
		db: database.GetDB(),
	}
}

// CreateCredentialRequest represents credential creation data
type CreateCredentialRequest struct {
	Name        string                      `json:"name" validate:"required,min=1,max=100"`
	Description string                      `json:"description,omitempty"`
	Type        string                      `json:"type" validate:"oneof=api_key oauth2 basic_auth database postgres mssql mysql smtp mail email sendemail sendmail webhook custom header_auth jwt_auth bearer_token"`
	Config      models.CredentialConfigJSON `json:"config" validate:"required"`
	IsActive    bool                        `json:"is_active"`
}

// UpdateCredentialRequest represents credential update data
type UpdateCredentialRequest struct {
	Name        string                      `json:"name,omitempty" validate:"omitempty,min=1,max=100"`
	Description string                      `json:"description,omitempty"`
	Type        *string                     `json:"type" validate:"oneof=api_key oauth2 basic_auth database postgres mssql mysql smtp mail email sendemail sendmail webhook custom header_auth jwt_auth bearer_token"`
	Config      models.CredentialConfigJSON `json:"config,omitempty"`
	IsActive    *bool                       `json:"is_active,omitempty"`
}

// GetCredentials returns list of credentials with masked sensitive data
// GET /api/credentials
func (h *CredentialHandler) GetCredentials(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}
	// Parse query parameters
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "10"))
	credentialType := c.Query("type", "")
	isActive := c.Query("is_active", "")
	search := c.Query("search", "")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}

	offset := (page - 1) * limit

	query := h.db.Model(&models.Credential{}).
		Preload("Creator").
		Preload("Updater")

	// Apply filters
	if credentialType != "" {
		query = query.Where("type = ?", credentialType)
	}

	if isActive != "" {
		if isActive == "true" {
			query = query.Where("is_active = ?", true)
		} else if isActive == "false" {
			query = query.Where("is_active = ?", false)
		}
	}

	if search != "" {
		query = query.Where("name ILIKE ? OR description ILIKE ?", "%"+search+"%", "%"+search+"%")
	}

	// Get total count
	var total int64
	query.Count(&total)

	// Get credentials
	var credentials []models.Credential
	if err := query.Offset(offset).Limit(limit).Order("updated_at DESC").Find(&credentials).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credentials",
		})
	}

	// Mask sensitive data
	//for i := range credentials {
	//	credentials[i].MaskSensitiveData()
	//}

	return c.JSON(fiber.Map{
		"credentials": credentials,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// GetCredential returns a single credential with masked sensitive data
// GET /api/credentials/:id
func (h *CredentialHandler) GetCredential(c *fiber.Ctx) error {
	credentialID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid credential ID",
		})
	}

	var credential models.Credential
	if err := h.db.Preload("Creator").
		Preload("Updater").
		Where("id = ?", credentialID).
		First(&credential).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Credential not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credential",
		})
	}

	// Mask sensitive data
	//credential.MaskSensitiveData()

	return c.JSON(credential)
}

// CreateCredential creates a new credential
// POST /api/credentials
func (h *CredentialHandler) CreateCredential(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	var req CreateCredentialRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}
	// Check if a credential with the same name already exists
	var existingCredential models.Credential
	if err := h.db.Where("name = ? AND type=?", req.Name, req.Type).First(&existingCredential).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "A credential with this name already exists for this type",
		})
	} else if err != gorm.ErrRecordNotFound {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check for existing credential",
		})
	}

	// Validate credential type and config
	if err := h.validateCredentialConfig(req.Type, req.Config); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Invalid credential configuration",
			"details": err.Error(),
		})
	}

	// Encrypt sensitive data in config
	encryptedConfig, err := h.encryptSensitiveFields(req.Config)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to encrypt credential data",
		})
	}

	// Create credential with string user ID
	credential := models.Credential{
		Name:        req.Name,
		Description: utils.StringPtr(req.Description),
		Type:        req.Type,
		Config:      encryptedConfig,
		IsActive:    req.IsActive,
		CreatedBy:   userID, // Use string user ID directly
		UpdatedBy:   userID, // Use string user ID directly
	}

	if err := h.db.Create(&credential).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create credential",
		})
	}

	// Load relationships and mask sensitive data
	h.db.Preload("Creator").Preload("Updater").First(&credential, credential.ID)
	//credential.MaskSensitiveData()

	// Create audit log
	targetID := credential.ID // This is already a UUID
	auditUserID := userID     // Use the string user ID for the audit log

	models.CreateAuditLog(h.db, &auditUserID, "create", "credential", &targetID,
		map[string]interface{}{"name": credential.Name, "type": credential.Type},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(201).JSON(credential)
}

// UpdateCredential updates an existing credential
// PUT /api/credentials/:id
func (h *CredentialHandler) UpdateCredential(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// No need to parse user ID to UUID, using string directly

	credentialID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid credential ID",
		})
	}

	var req UpdateCredentialRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	var credential models.Credential
	if err := h.db.Where("id = ?", credentialID).First(&credential).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Credential not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credential",
		})
	}

	// Check if name is being updated and if the new name already exists
	if req.Name != "" && req.Name != credential.Name {
		var existingCredential models.Credential
		if err := h.db.Where("name = ? AND type=?", req.Name, req.Type).First(&existingCredential).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "A credential with this name already exists for this type",
			})
		} else if err != gorm.ErrRecordNotFound {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing credential",
			})
		}
	}

	// Update fields
	updates := make(map[string]interface{})
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.Type != nil {
		updates["type"] = req.Type
	}
	if req.Config != nil {
		// Validate new configuration
		if err := h.validateCredentialConfig(credential.Type, req.Config); err != nil {
			return c.Status(400).JSON(fiber.Map{
				"error":   "Invalid credential configuration",
				"details": err.Error(),
			})
		}

		// 🔑 Decrypt existing config first
		existingDecryptedConfig, err := h.decryptSensitiveFields(credential.Type, credential.Config)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to decrypt existing credential config",
			})
		}

		// 🔁 Merge existing config with new config
		for key, val := range req.Config {
			if val != nil {
				existingDecryptedConfig[key] = val
			}
		}

		// 🔐 Encrypt the merged config
		encryptedConfig, err := h.encryptSensitiveFields(existingDecryptedConfig)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to encrypt sensitive data",
			})
		}
		updates["config"] = encryptedConfig
		//updates["config"] = req.Config
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	updates["updated_by"] = userID

	if err := h.db.Model(&credential).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update credential",
		})
	}

	// Load updated credential and mask sensitive data
	h.db.Preload("Creator").Preload("Updater").First(&credential, credentialID)
	//credential.MaskSensitiveData()

	// Create audit log
	models.CreateAuditLog(h.db, &userID, "update", "credential", &credentialID,
		map[string]interface{}{"updates": len(updates)},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(credential)
}

// DeleteCredential deletes a credential
// DELETE /api/credentials/:id
func (h *CredentialHandler) DeleteCredential(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse user ID to UUID for the database if needed
	_, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	credentialID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid credential ID",
		})
	}

	var credential models.Credential
	if err := h.db.Where("id = ?", credentialID).First(&credential).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Credential not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credential",
		})
	}

	// TODO: Check if credential is being used by any workflows
	// Get credential for audit log before deletion
	var credentialForAudit models.Credential
	if err := h.db.First(&credentialForAudit, credentialID).Error; err == nil {
		// Create audit log before deletion
		auditUserID := userID    // Use the string user ID for the audit log
		targetID := credentialID // This is already a UUID
		models.CreateAuditLog(h.db, &auditUserID, "delete", "credential", &targetID,
			map[string]interface{}{"name": credentialForAudit.Name, "type": credentialForAudit.Type},
			utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))
	}
	if err := h.db.Delete(&credential).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete credential",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Credential deleted successfully",
	})
}

// TestCredential tests a credential connection
// POST /api/credentials/:id/test
func (h *CredentialHandler) TestCredential(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse user ID to UUID for the database if needed
	_, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	credentialID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid credential ID",
		})
	}

	var credential models.Credential
	if err := h.db.Where("id = ?", credentialID).First(&credential).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Credential not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credential",
		})
	}

	// Decrypt sensitive fields for testing
	decryptedConfig, err := h.decryptSensitiveFields(credential.Type, credential.Config)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to decrypt credential data",
		})
	}

	// Test connection based on credential type
	testResult, err := h.testCredentialConnection(credential.Type, decryptedConfig)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Credential test failed",
			"details": err.Error(),
			"success": false,
		})
	}

	// Create audit log
	auditUserID := userID    // Use the string user ID for the audit log
	targetID := credentialID // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "test", "credential", &targetID,
		map[string]interface{}{"success": testResult["success"]},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(testResult)
}

// GetCredentialTypes returns available credential types with their required fields
// GET /api/credentials/types/:credType
func (h *CredentialHandler) GetCredentialTypes(c *fiber.Ctx) error {
	credType := c.Params("credType")
	if credType == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Credential type is required",
		})
	}
	switch credType {
	case "basic_auth", "basic":
		credType = "basic_auth"
	case "header_auth", "header":
		credType = "header_auth"
	case "jwt_auth", "jwt":
		credType = "jwt_auth"
	case "bearer_token", "bearer":
		credType = "bearer_token"
	}
	credentialTypes, err := h.getCredentialTypes(credType)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credential types",
		})
	}
	return c.JSON(credentialTypes)
}

func (h *CredentialHandler) getCredentialTypes(credType string) ([]models.Credential, error) {
	var credentialTypes []models.Credential
	if err := h.db.Where("type = ?", credType).Find(&credentialTypes).Error; err != nil {
		return nil, err
	}
	return credentialTypes, nil
}

// Helper methods

// validateCredentialConfig validates credential configuration based on type
func (h *CredentialHandler) validateCredentialConfig(credType string, config models.CredentialConfigJSON) error {
	switch credType {
	case "api_key":
		if _, exists := config["api_key"]; !exists {
			return errors.New("api_key is required")
		}
	case "oauth2":
		required := []string{"client_id", "client_secret", "token_url"}
		for _, field := range required {
			if _, exists := config[field]; !exists {
				return fmt.Errorf("%s is required", field)
			}
		}
	case "bearer_token":
		if _, exists := config["token"]; !exists {
			return errors.New("token is required")
		}
	case "header_auth":
		required := []string{"header_name", "header_value"}
		for _, field := range required {
			if _, exists := config[field]; !exists {
				return fmt.Errorf("%s is required", field)
			}
		}
	case "basic_auth", "basic":
		required := []string{"username", "password"}
		for _, field := range required {
			if _, exists := config[field]; !exists {
				return fmt.Errorf("%s is required", field)
			}
		}
	case "jwt_auth", "jwt":
		required := []string{"algorithm", "secret"}
		for _, field := range required {
			if _, exists := config[field]; !exists {
				return fmt.Errorf("%s is required", field)
			}
		}

	case "database", "postgres", "mssql", "mysql":
		required := []string{"host", "port", "database", "username", "password"}
		for _, field := range required {
			if _, exists := config[field]; !exists {
				return fmt.Errorf("%s is required", field)
			}
		}
	case "mail", "email", "sendemail", "sendmail":
		required := []string{"host", "port", "username", "password", "from"}
		for _, field := range required {
			if _, exists := config[field]; !exists {
				return fmt.Errorf("%s is required", field)
			}
		}
	case "webhook":
		if _, exists := config["url"]; !exists {
			return errors.New("url is required")
		}
	}
	return nil
}

// encryptSensitiveFields encrypts sensitive configuration fields
func (h *CredentialHandler) encryptSensitiveFields(config models.CredentialConfigJSON) (models.CredentialConfigJSON, error) {
	sensitiveFields := []string{
		"password", "secret", "api_key", "client_secret", "private_key",
		"access_token", "refresh_token", "webhook_secret", "token", "header_name", "header_value", "algorithm", "secret",
	}

	encrypted := make(models.CredentialConfigJSON)
	for key, value := range config {
		if utils.Contains(sensitiveFields, key) {
			if str, ok := value.(string); ok && str != "" {
				// Skip if the value is already encrypted
				if strings.HasPrefix(str, "enc:") {
					encrypted[key] = value
					continue
				}
				encryptedStr, err := utils.EncryptSensitive(str)
				if err != nil {
					return nil, err
				}
				encrypted[key] = encryptedStr
			} else {
				encrypted[key] = value
			}
		} else {
			encrypted[key] = value
		}
	}

	return encrypted, nil
}

// decryptSensitiveFields decrypts sensitive fields in the credential configuration
func (h *CredentialHandler) decryptSensitiveFields(typeName string, config models.CredentialConfigJSON) (models.CredentialConfigJSON, error) {
	if config == nil {
		return nil, fmt.Errorf("cannot decrypt nil config")
	}

	// Create a copy of the config to avoid modifying the original
	decrypted := make(models.CredentialConfigJSON)
	for k, v := range config {
		decrypted[k] = v
	}

	// Get encryption key from environment or configuration
	encryptionKey := []byte(utils.GetEnv("ENCRYPTION_KEY", "thisis32bytekey_for_AES256!!!!OK"))
	if len(encryptionKey) != 32 {
		return nil, fmt.Errorf("invalid encryption key length, must be 32 bytes")
	}

	// Define which fields should be decrypted based on credential type
	var sensitiveFields []string
	switch typeName {
	case "api_key":
		sensitiveFields = []string{"api_key", "client_secret"}
	case "basic_auth", "basic":
		sensitiveFields = []string{"password"}
	case "bearer_token":
		sensitiveFields = []string{"token"}
	case "header_auth":
		sensitiveFields = []string{"header_name", "header_value"}
	case "jwt_auth", "jwt":
		sensitiveFields = []string{"secret"}
	case "database", "postgres", "mysql", "mssql":
		sensitiveFields = []string{"password"}
	case "smtp", "mail", "sendemail", "sendmail", "email":
		sensitiveFields = []string{"password"}
	case "oauth2":
		sensitiveFields = []string{"client_secret", "refresh_token", "private_key"}
	case "webhook":
		sensitiveFields = []string{"secret", "signing_key"}
	default:
		// For unknown types, try to decrypt common field names
		sensitiveFields = []string{"password", "secret", "key", "token"}
	}

	// Decrypt sensitive fields
	for _, field := range sensitiveFields {
		if encryptedValue, ok := config[field].(string); ok && encryptedValue != "" {
			// Check if the value is actually encrypted (starts with 'enc:')
			if len(encryptedValue) > 4 && encryptedValue[:4] == "enc:" {
				decryptedValue, err := utils.DecryptAES(encryptionKey, encryptedValue[4:])
				if err != nil {
					return nil, fmt.Errorf("failed to decrypt field %s: %v", field, err)
				}
				decrypted[field] = decryptedValue
			}
		}
	}

	return decrypted, nil
}

// testCredentialConnection tests the credential connection based on the credential type
func (h *CredentialHandler) testCredentialConnection(credType string, config models.CredentialConfigJSON) (map[string]interface{}, error) {
	switch credType {
	case "api_key":
		// Test API key by making a request to the endpoint
		apiKey, ok := config["api_key"].(string)
		if !ok || apiKey == "" {
			return nil, fmt.Errorf("api_key is required")
		}

		endpoint, ok := config["endpoint"].(string)
		if !ok || endpoint == "" {
			return nil, fmt.Errorf("endpoint is required for API key validation")
		}

		// Make a test request to validate the API key
		req, err := http.NewRequest("GET", endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %v", err)
		}

		// Add API key to headers or query params based on configuration
		authType, _ := config["auth_type"].(string)
		switch authType {
		case "header":
			headerName, _ := config["header_name"].(string)
			if headerName == "" {
				headerName = "Authorization"
			}
			req.Header.Set(headerName, apiKey)
		case "query":
			paramName, _ := config["param_name"].(string)
			if paramName == "" {
				paramName = "api_key"
			}
			q := req.URL.Query()
			q.Add(paramName, apiKey)
			req.URL.RawQuery = q.Encode()
		default:
			// Default to Bearer token in Authorization header
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}

		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("API request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("API returned error status: %s", resp.Status)
		}

		return map[string]interface{}{
			"success":   true,
			"message":   "API key validated successfully",
			"tested_at": time.Now(),
		}, nil

	case "database", "postgres", "mysql", "mssql":
		// Extract database connection parameters
		host, ok := config["host"].(string)
		if !ok || host == "" {
			return nil, fmt.Errorf("database host is required")
		}

		portVal, ok := config["port"]
		if !ok || portVal == nil {
			return nil, fmt.Errorf("database port is required")
		}

		var port int
		switch v := portVal.(type) {
		case float64:
			if v <= 0 {
				return nil, fmt.Errorf("database port must be a positive number")
			}
			port = int(v)
		case string:
			p, err := strconv.Atoi(v)
			if err != nil || p <= 0 {
				return nil, fmt.Errorf("database port must be a valid positive number")
			}
			port = p
		default:
			return nil, fmt.Errorf("database port must be a number")
		}

		username, ok := config["username"].(string)
		if !ok || username == "" {
			return nil, fmt.Errorf("database username is required")
		}

		password, ok := config["password"].(string)
		if !ok || password == "" {
			return nil, fmt.Errorf("database password is required")
		}

		dbname, ok := config["database"].(string)
		if !ok || dbname == "" {
			return nil, fmt.Errorf("database name is required")
		}

		dbType := credType

		// Build connection string based on database type
		var connStr string
		switch dbType {
		case "postgres":
			connStr = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
				host, port, username, password, dbname)
		case "mysql":
			connStr = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true",
				username, password, host, port, dbname)
		case "sqlserver", "mssql":
			connStr = fmt.Sprintf("sqlserver://%s:%s@%s:%d?database=%s",
				username, password, host, port, dbname)
		default:
			return nil, fmt.Errorf("unsupported database type: %s", dbType)
		}

		// Attempt to connect to the database
		db, err := sql.Open(dbType, connStr)
		if err != nil {
			return nil, fmt.Errorf("failed to connect to database: %v", err)
		}
		defer db.Close()

		// Set a connection timeout
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// Test the connection
		if err := db.PingContext(ctx); err != nil {
			return nil, fmt.Errorf("database ping failed: %v", err)
		}

		return map[string]interface{}{
			"success":   true,
			"message":   "Successfully connected to database",
			"tested_at": time.Now(),
		}, nil

	case "mail", "smtp", "email", "sendemail", "sendmail":
		// Extract SMTP parameters
		host, ok := config["host"].(string)
		if !ok || host == "" {
			return nil, fmt.Errorf("SMTP host is required")
		}

		port, ok := config["port"].(float64)
		if !ok || port <= 0 {
			port = 587 // Default SMTP port
		}

		username, ok := config["username"].(string)
		if !ok || username == "" {
			return nil, fmt.Errorf("SMTP username is required")
		}

		password, ok := config["password"].(string)
		if !ok || password == "" {
			return nil, fmt.Errorf("SMTP password is required")
		}

		from, ok := config["from"].(string)
		if !ok || from == "" {
			return nil, fmt.Errorf("sender email is required")
		}

		// Test SMTP connection
		auth := smtp.PlainAuth("", username, password, host)

		// Create a connection to the SMTP server
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%.0f", host, port), 10*time.Second)
		if err != nil {
			return nil, fmt.Errorf("failed to connect to SMTP server: %v", err)
		}
		defer conn.Close()

		client, err := smtp.NewClient(conn, host)
		if err != nil {
			return nil, fmt.Errorf("failed to create SMTP client: %v", err)
		}

		// 🔐 Upgrade to TLS BEFORE authentication
		tlsConfig := &tls.Config{
			ServerName: host,
		}

		if err := client.StartTLS(tlsConfig); err != nil {
			return nil, fmt.Errorf("failed to start TLS: %v", err)
		}

		// Test authentication
		if err := client.Auth(auth); err != nil {
			return nil, fmt.Errorf("SMTP authentication failed: %v", err)
		}

		// Close the connection
		if err := client.Quit(); err != nil {
			return nil, fmt.Errorf("error closing SMTP connection: %v", err)
		}

		return map[string]interface{}{
			"success":   true,
			"message":   "SMTP connection and authentication successful",
			"tested_at": time.Now(),
		}, nil

	case "webhook":
		// Test webhook URL
		urlStr, ok := config["url"].(string)
		if !ok || urlStr == "" {
			return nil, fmt.Errorf("webhook URL is required")
		}

		// Validate URL
		_, err := url.ParseRequestURI(urlStr)
		if err != nil {
			return nil, fmt.Errorf("invalid webhook URL: %v", err)
		}

		// Make a HEAD request to check if the endpoint exists
		client := &http.Client{Timeout: 10 * time.Second}
		req, err := http.NewRequest("HEAD", urlStr, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %v", err)
		}

		// Add headers if configured
		if headers, ok := config["headers"].(map[string]interface{}); ok {
			for key, value := range headers {
				if headerValue, ok := value.(string); ok {
					req.Header.Set(key, headerValue)
				}
			}
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to reach webhook URL: %v", err)
		}
		defer resp.Body.Close()

		return map[string]interface{}{
			"success":   true,
			"message":   fmt.Sprintf("Webhook URL is accessible (Status: %s)", resp.Status),
			"tested_at": time.Now(),
		}, nil

	default:
		// For custom or unknown types, just validate that we have some configuration
		if len(config) == 0 {
			return nil, fmt.Errorf("configuration is required")
		}
		return map[string]interface{}{
			"success":   true,
			"message":   "Credential configuration is valid",
			"tested_at": time.Now(),
		}, nil
	}
}
