package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/lib/pq"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	_ "github.com/microsoft/go-mssqldb"
	"golang.org/x/oauth2/clientcredentials"
	"gopkg.in/gomail.v2"
	"gorm.io/gorm"
	"log/slog"
	"woflo/database"
	"woflo/models"
	"woflo/utils"
)

// ExecutionHandler handles workflow execution operations
// Frontend usage: Used in WorkflowHistory component and execution monitoring
type ExecutionHandler struct {
	db                *gorm.DB
	logger            *slog.Logger
	credentialHandler *CredentialHandler
	webhookHandler    *WebhookHandler
}

func NewExecutionHandler(logger *slog.Logger) *ExecutionHandler {
	if logger == nil {
		logger = slog.Default()
	}
	db := database.GetDB()
	h := &ExecutionHandler{
		db:                db,
		logger:            logger,
		credentialHandler: NewCredentialHandler(),
	}
	h.webhookHandler = NewWebhookHandler(db, h)
	return h
}

// StartExecutionRequest represents execution start data
type StartExecutionRequest struct {
	WorkflowID uuid.UUID                 `json:"workflow_id" validate:"required"`
	Input      models.ExecutionInputJSON `json:"input,omitempty"`
}

// GetExecutions returns list of workflow executions with detailed information and statistics
// GET /api/executions
func (h *ExecutionHandler) GetExecutions(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Get all workflow executions with node executions preloaded
	var executions []models.WorkflowExecution
	if err := h.db.Preload("NodeExecutions").Order("started_at DESC").Find(&executions).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch executions",
		})
	}

	// Get all workflows to map workflow IDs to node counts
	var workflows []models.Workflow
	if err := h.db.Preload("Nodes").Find(&workflows).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflows",
		})
	}

	// Create a map of workflow ID to total node count
	nodeCounts := make(map[string]int)
	for _, wf := range workflows {
		nodeCounts[wf.ID.String()] = len(wf.Nodes)
	}

	// Prepare the response with enhanced execution data
	enhancedExecutions := make([]map[string]interface{}, 0, len(executions))
	var totalExecutions, successCount, failedCount, runningCount, totalDuration int64

	for _, exec := range executions {
		// Calculate nodes executed
		executedNodes := len(exec.NodeExecutions)
		totalNodes := nodeCounts[exec.WorkflowID]
		nodesProgress := fmt.Sprintf("%d/%d", executedNodes, totalNodes)

		// Determine status
		status := strings.ToLower(exec.Status)
		switch status {
		case "completed":
			successCount++
		case "failed", "error":
			failedCount++
		default:
			runningCount++
		}

		// Calculate duration if available
		var duration int64
		if exec.CompletedAt != nil && !exec.StartedAt.IsZero() {
			duration = int64(exec.CompletedAt.Sub(exec.StartedAt).Seconds())
			totalDuration += duration
		}

		// Find the trigger node to determine how it was triggered
		triggeredBy := "Manual"
		for _, node := range exec.NodeExecutions {
			if node.NodeType == "webhook" || node.NodeType == "schedule" || node.NodeType == "formsubmission" {
				triggeredBy = cases.Title(language.English).String(node.NodeType)
				break
			}
		}

		enhancedExecutions = append(enhancedExecutions, map[string]interface{}{
			"id":               exec.ID,
			"workflow_id":      exec.WorkflowID,
			"name":             exec.Name,
			"status":           status,
			"triggered_by":     triggeredBy,
			"started_at":       exec.StartedAt,
			"completed_at":     exec.CompletedAt,
			"duration_seconds": duration,
			"nodes_progress":   nodesProgress,
			"executed_by":      GetUserFromUserID(exec.StartedBy),
			"is_test":          exec.IsTest,
		})

		totalExecutions++
	}

	// Calculate average duration
	var avgDuration float64
	if successCount > 0 {
		avgDuration = float64(totalDuration) / float64(successCount)
	}

	// Prepare statistics
	stats := map[string]interface{}{
		"total_executions":     totalExecutions,
		"success_count":        successCount,
		"failed_count":         failedCount,
		"running_count":        runningCount,
		"avg_duration_seconds": avgDuration,
	}

	return c.JSON(fiber.Map{
		"executions": enhancedExecutions,
		"stats":      stats,
	})
}

func GetUserFromUserID(userID string) string {
	var user models.User
	if err := database.GetDB().Where("id = ?", userID).First(&user).Error; err != nil {
		return "User not found"
	}
	return user.Name
}

// GetExecution returns a single workflow execution with detailed information
// GET /api/executions/:id
func (h *ExecutionHandler) GetExecution(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse execution ID
	executionID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid execution ID",
		})
	}

	// Get detailed execution information
	var execution models.WorkflowExecution
	query := h.db.Model(&models.WorkflowExecution{}).
		Preload("NodeExecutions").
		Where("id = ?", executionID)

	if err := query.First(&execution).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Execution not found or access denied",
			})
		}
		h.logger.Error("Failed to fetch execution", "error", err, "execution_id", executionID)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch execution details",
		})
	}
	return c.JSON(execution)
}

// GetExecutionStats returns execution statistics
//// GET /api/executions/stats
//func (h *ExecutionHandler) GetExecutionStats(c *fiber.Ctx) error {
//	// Get and validate user ID from context
//	userID, ok := c.Locals("userID").(string)
//	if !ok || userID == "" {
//		return c.Status(401).JSON(fiber.Map{
//			"error": "Unauthorized: User ID not found in context",
//		})
//	}
//
//	// Parse user ID to UUID for the database query
//	userUUID, err := uuid.Parse(userID)
//	if err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Invalid user ID format",
//		})
//	}
//
//	// Parse query parameters
//	workflowID := c.Query("workflow_id", "")
//	timeRange := c.Query("time_range", "7d") // 1d, 7d, 30d
//
//	var stats struct {
//		TotalExecutions      int64   `json:"total_executions"`
//		SuccessfulExecutions int64   `json:"successful_executions"`
//		FailedExecutions     int64   `json:"failed_executions"`
//		RunningExecutions    int64   `json:"running_executions"`
//		SuccessRate          float64 `json:"success_rate"`
//		AverageDuration      float64 `json:"average_duration_ms"`
//		MyExecutions         int64   `json:"my_executions"`
//	}
//
//	query := h.db.Model(&models.WorkflowExecution{})
//
//	// Apply filters
//	if workflowID != "" {
//		query = query.Where("workflow_id = ?", workflowID)
//	}
//
//	// Apply time range filter
//	timeFilter := time.Now().AddDate(0, 0, -7) // Default to 7 days
//	switch timeRange {
//	case "1d":
//		timeFilter = time.Now().AddDate(0, 0, -1)
//	case "7d":
//		timeFilter = time.Now().AddDate(0, 0, -7)
//	case "30d":
//		timeFilter = time.Now().AddDate(0, 0, -30)
//	}
//
//	query = query.Where("started_at >= ?", timeFilter)
//
//	// Get counts
//	query.Count(&stats.TotalExecutions)
//	query.Where("status = 'success'").Count(&stats.SuccessfulExecutions)
//	query.Where("status = 'failed'").Count(&stats.FailedExecutions)
//	query.Where("status = 'running'").Count(&stats.RunningExecutions)
//	query.Where("started_by = ?", userUUID).Count(&stats.MyExecutions)
//
//	// Calculate success rate
//	if stats.TotalExecutions > 0 {
//		stats.SuccessRate = float64(stats.SuccessfulExecutions) / float64(stats.TotalExecutions) * 100
//	}
//
//	// Calculate average duration
//	var avgDuration sql.NullFloat64
//	query.Where("status = 'success' AND duration IS NOT NULL").
//		Select("AVG(duration)").Row().Scan(&avgDuration)
//	if avgDuration.Valid {
//		stats.AverageDuration = avgDuration.Float64
//	}
//
//	return c.JSON(stats)
//}

// executeDatabaseNode handles execution of database nodes
func (h *ExecutionHandler) executeDatabaseNode(nodeData *models.DatabaseNodeData) (models.NodeExecutionJSON, bool, string) {
	// Check if we have a credential ID
	if nodeData.CredentialID == "" {
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "No database credential specified",
			"query":  nodeData.Query,
		}, false, "No database credential specified"
	}

	// Fetch the credential
	var credential models.Credential
	if err := h.db.Where("id = ?", nodeData.CredentialID).First(&credential).Error; err != nil {
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Database credential not found",
			"query":  nodeData.Query,
		}, false, "Database credential not found"
	}
	fmt.Println(credential)
	// Decrypt the credential config
	decryptedConfig, err := h.credentialHandler.decryptSensitiveFields(credential.Type, credential.Config)
	if err != nil {
		h.logger.Error("Failed to decrypt database credentials", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Failed to decrypt database credentials",
			"query":  nodeData.Query,
		}, false, "Failed to decrypt database credentials"
	}
	// Extract connection details with type assertions
	host, _ := decryptedConfig["host"].(string)
	port, _ := decryptedConfig["port"].(float64)
	username, _ := decryptedConfig["username"].(string)
	password, _ := decryptedConfig["password"].(string)
	dbname, _ := decryptedConfig["database"].(string)

	// Build connection string based on database type
	var connStr string
	switch credential.Type {
	case "postgres":
		connStr = fmt.Sprintf("host=%s port=%.0f user=%s password=%s dbname=%s sslmode=disable",
			host, port, username, password, dbname)
	case "mysql":
		connStr = fmt.Sprintf("%s:%s@tcp(%s:%.0f)/%s?parseTime=true",
			username, password, host, port, dbname)
	case "sqlserver":
		connStr = fmt.Sprintf("sqlserver://%s:%s@%s:%.0f?database=%s",
			username, password, host, port, dbname)
	default:
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Unsupported database type: " + credential.Type,
			"query":  nodeData.Query,
		}, false, "Unsupported database type: " + credential.Type
	}

	// Connect to the database
	db, err := sql.Open(credential.Type, connStr)
	if err != nil {
		h.logger.Error("Failed to connect to database", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Failed to connect to database: " + err.Error(),
			"query":  nodeData.Query,
		}, false, "Failed to connect to database"
	}
	defer db.Close()

	// Set connection pool settings
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	// Execute the query
	rows, err := db.Query(nodeData.Query)
	if err != nil {
		h.logger.Error("Database query failed", "error", err, "query", nodeData.Query)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Query execution failed: " + err.Error(),
			"query":  nodeData.Query,
		}, false, "Query execution failed: " + err.Error()
	}
	defer rows.Close()

	// Get column names
	columns, err := rows.Columns()
	if err != nil {
		h.logger.Error("Failed to get columns", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Failed to get columns: " + err.Error(),
			"query":  nodeData.Query,
		}, false, "Failed to get columns: " + err.Error()
	}

	// Prepare slice to hold results
	var results []map[string]interface{}

	// Process each row
	for rows.Next() {
		// Create a slice of interface{}'s to represent each column
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		// Scan the result into the column pointers...
		if err := rows.Scan(valuePtrs...); err != nil {
			h.logger.Error("Failed to scan row", "error", err)
			continue
		}

		// Create a map to store the row data
		rowData := make(map[string]interface{})

		// Convert each value to a string representation
		for i, col := range columns {
			val := values[i]

			// Handle different types appropriately
			switch v := val.(type) {
			case []byte:
				// Try to unmarshal as JSON first
				var jsonData interface{}
				if err := json.Unmarshal(v, &jsonData); err == nil {
					rowData[col] = jsonData
				} else {
					// If not JSON, use as string
					rowData[col] = string(v)
				}
			case time.Time:
				rowData[col] = v.Format(time.RFC3339)
			case nil:
				rowData[col] = nil
			default:
				rowData[col] = v
			}
		}

		results = append(results, rowData)
	}

	// Check for errors from iterating over rows
	if err = rows.Err(); err != nil {
		h.logger.Error("Error iterating rows", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Error processing results: " + err.Error(),
			"query":  nodeData.Query,
		}, false, "Error processing results: " + err.Error()
	}

	// Return success result with the query results
	return models.NodeExecutionJSON{
		"status": "completed",
		"output": map[string]interface{}{
			"query":   nodeData.Query,
			"count":   len(results),
			"records": results,
		},
	}, true, ""
}

// executeEmailNode handles execution of email nodes
func (h *ExecutionHandler) executeEmailNode(nodeData *models.EmailNodeData, inputData map[string]interface{}) (models.NodeExecutionJSON, bool, string) {
	if nodeData.CredentialID == "" {
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "No email credential specified",
		}, false, "No email credential specified"
	}

	var credential models.Credential
	if err := h.db.Where("id = ?", nodeData.CredentialID).First(&credential).Error; err != nil {
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Email credential not found",
		}, false, "Email credential not found"
	}

	decryptedConfig, err := h.credentialHandler.decryptSensitiveFields(credential.Type, credential.Config)
	if err != nil {
		h.logger.Error("Failed to decrypt email credentials", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Failed to decrypt email credentials",
		}, false, "Failed to decrypt email credentials"
	}

	host, _ := decryptedConfig["host"].(string)
	port, _ := decryptedConfig["port"].(float64)
	username, _ := decryptedConfig["username"].(string)
	password, _ := decryptedConfig["password"].(string)
	from, _ := decryptedConfig["from"].(string)

	if host == "" || port == 0 || username == "" || password == "" || from == "" {
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Incomplete SMTP configuration",
		}, false, "Incomplete SMTP configuration"
	}

	// Load attachments dynamically
	//if len(nodeData.Attachments) == 0 && nodeData.AttachmentFields != nil {
	//	for _, field := range nodeData.AttachmentField {
	if nodeData.AttachmentField != "" {
		var input map[string]interface{}
		inputRaw, _ := extractNestedWildcard(inputData, "result", "output")
		switch inputRaw.(type) {
		case map[string]interface{}:
			input, _ = inputRaw.(map[string]interface{})
		case models.NodeExecutionJSON:
			input, _ = inputRaw.(models.NodeExecutionJSON)
		default:
			return models.NodeExecutionJSON{
				"status": "failed",
				"error":  "Invalid input data",
			}, false, "Invalid input data"
		}
		if raw, ok := input[nodeData.AttachmentField]; ok {
			if f, ok := raw.(map[string]interface{}); ok {
				fileName, _ := f["file_name"].(string)
				base64Content, _ := f["content"].(string)
				if base64Content != "" {
					data, err := base64.StdEncoding.DecodeString(base64Content)
					if err == nil {
						nodeData.Attachments = append(nodeData.Attachments, models.EmailAttachment{
							Filename: fileName,
							Content:  data,
						})
					}
				}
			}
		}
	}
	//}
	//}

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", nodeData.To)
	m.SetHeader("Subject", nodeData.Subject)
	m.SetBody("text/html", nodeData.Body)

	for _, attachment := range nodeData.Attachments {
		if attachment.Filename != "" && attachment.Content != nil {
			m.Attach(attachment.Filename, gomail.SetCopyFunc(func(w io.Writer) error {
				_, err := w.Write(attachment.Content)
				return err
			}))
		}
	}

	d := gomail.NewDialer(host, int(port), username, password)
	if err := d.DialAndSend(m); err != nil {
		h.logger.Error("Failed to send email", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "Failed to send email: " + err.Error(),
		}, false, "Failed to send email: " + err.Error()
	}

	return models.NodeExecutionJSON{
		"output": map[string]interface{}{
			"to":      nodeData.To,
			"subject": nodeData.Subject,
			"body":    nodeData.Body,
			"sent_at": time.Now().Format(time.RFC3339),
			"from":    from,
		},
	}, true, ""
}

func (h *ExecutionHandler) getOAuth2Token(clientID, clientSecret, tokenURL string) (string, error) {
	// Create OAuth2 config
	config := &clientcredentials.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		TokenURL:     tokenURL,
	}

	// Get token
	token, err := config.Token(context.Background())
	if err != nil {
		h.logger.Error("Failed to get OAuth2 token",
			"error", err,
			"tokenURL", tokenURL,
			"clientID", clientID[:3]+"..."+clientID[len(clientID)-3:], // Log partial client ID for security
		)
		return "", fmt.Errorf("failed to get OAuth2 token: %w", err)
	}

	if !token.Valid() {
		h.logger.Error("Invalid OAuth2 token received")
		return "", fmt.Errorf("invalid OAuth2 token received")
	}

	h.logger.Debug("Successfully obtained OAuth2 token",
		"tokenURL", tokenURL,
		"expiresIn", token.Expiry.Sub(time.Now()).Round(time.Second),
	)

	return token.AccessToken, nil
}
func (h *ExecutionHandler) executeHTTPNode(nodeData *models.HTTPNodeData) (models.NodeExecutionJSON, bool, string) {
	h.logger.Info("Executing HTTP request", "method", nodeData.Method, "url", nodeData.URL)
	var err error

	if nodeData.Method == "" || nodeData.URL == "" {
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": "Missing required fields",
		}, false, "Missing required fields"
	}

	// Create HTTP client with timeout and disable redirects
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Don't follow redirects
		},
	}

	// Process request body based on content type
	var bodyReader io.Reader
	var bodyBytes []byte
	var contentType string

	if nodeData.SendBody {
		// Determine content type
		contentType = nodeData.ContentType
		if contentType == "" {
			contentType = "application/json"
		}

		// Handle different content types
		switch contentType {
		case "application/json":
			// If valid, use the raw bytes as body
			bodyBytes = []byte(nodeData.Body)

		case "application/x-www-form-urlencoded":
			// Unmarshal JSON to key-value map
			formData := url.Values{}
			var bodyMap map[string]interface{}
			if err := json.Unmarshal([]byte(nodeData.Body), &bodyMap); err != nil {
				return models.NodeExecutionJSON{
					"status":  "failed",
					"message": fmt.Sprintf("Invalid form-urlencoded body JSON: %v", err),
				}, false, fmt.Sprintf("Invalid form-urlencoded body JSON: %v", err)
			} else {
				for k, v := range bodyMap {
					strVal := fmt.Sprintf("%v", v)
					formData.Add(k, strVal)
				}
				bodyBytes = []byte(formData.Encode())
			}

		case "multipart/form-data":
			var bodyBuffer bytes.Buffer
			writer := multipart.NewWriter(&bodyBuffer)
			var bodyMap map[string]interface{}
			h.logger.Debug("Raw multipart body", "body", string(nodeData.Body))
			if err := json.Unmarshal([]byte(nodeData.Body), &bodyMap); err != nil {
				h.logger.Warn("Invalid multipart/form-data body", "error", err)
				return models.NodeExecutionJSON{
					"status":  "failed",
					"message": fmt.Sprintf("Invalid multipart/form-data body JSON: %v", err),
				}, false, fmt.Sprintf("Invalid multipart/form-data body JSON: %v", err)
			} else {
				// proceed with form writing
				for k, v := range bodyMap {
					strVal := fmt.Sprintf("%v", v)
					part, err := writer.CreateFormField(k)
					if err != nil {
						return models.NodeExecutionJSON{
							"status":  "failed",
							"message": "Failed to create multipart/form-data: " + err.Error(),
						}, false, "Failed to create multipart/form-data: " + err.Error()
					}
					if _, err := part.Write([]byte(strVal)); err != nil {
						return models.NodeExecutionJSON{
							"status":  "failed",
							"message": "Failed to write multipart/form-data: " + err.Error(),
						}, false, "Failed to write multipart/form-data: " + err.Error()
					}
				}
				writer.Close()
				bodyBytes = bodyBuffer.Bytes()
				contentType = writer.FormDataContentType()
			}
		}

		if bodyBytes != nil && nodeData.Method != http.MethodGet && nodeData.Method != http.MethodHead {
			bodyReader = bytes.NewReader(bodyBytes)
		}
	}
	// Create request
	req, err := http.NewRequest(nodeData.Method, nodeData.URL, bodyReader)
	if err != nil {
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": fmt.Sprintf("Failed to create request: %v", err),
		}, false, fmt.Sprintf("Failed to create request: %v", err)
	}

	// Set default headers
	req.Header.Set("User-Agent", "Woflo/1.0")
	if contentType != "" && nodeData.SendBody {
		req.Header.Set("Content-Type", contentType)
	}

	if nodeData.SendHeaders {
		// Process headers - support both map and JSON formats
		var headers map[string]interface{}
		if len(nodeData.Headers) > 0 {
			if err := json.Unmarshal([]byte(nodeData.Headers), &headers); err != nil {
				h.logger.Warn("Invalid headers JSON", "error", err)
			} else {
				for k, v := range headers {
					req.Header.Set(k, fmt.Sprintf("%v", v))
				}
			}
		}
	}
	if nodeData.SendQuery {
		var queryParams map[string]interface{}
		if len(nodeData.QueryParams) > 0 {
			if err := json.Unmarshal([]byte(nodeData.QueryParams), &queryParams); err != nil {
				h.logger.Warn("Invalid query params JSON", "error", err)
			} else {
				q := req.URL.Query()
				for key, value := range queryParams {
					q.Add(key, fmt.Sprintf("%v", value))
				}
				req.URL.RawQuery = q.Encode()
			}
		}
	}
	// Set authentication if provided
	if nodeData.AuthType != "" && nodeData.AuthType != "none" {
		// Check if we have a credential ID
		if nodeData.CredentialID == "" {
			return models.NodeExecutionJSON{
				"status":  "failed",
				"message": "No " + nodeData.AuthType + " credential specified",
			}, false, "No " + string(nodeData.AuthType) + " credential specified"
		}

		// Fetch the credential
		var credential models.Credential
		if err := h.db.Where("id = ?", nodeData.CredentialID).First(&credential).Error; err != nil {
			return models.NodeExecutionJSON{
				"status":  "failed",
				"message": nodeData.AuthType + " credential not found",
			}, false, string(nodeData.AuthType) + " credential not found"
		}
		fmt.Println(credential)

		// Decrypt the credential config
		decryptedConfig, err := h.credentialHandler.decryptSensitiveFields(credential.Type, credential.Config)
		if err != nil {
			h.logger.Error("Failed to decrypt database credentials", "error", err)
			return models.NodeExecutionJSON{
				"status":  "failed",
				"message": "Failed to decrypt " + nodeData.AuthType + " credentials",
			}, false, "Failed to decrypt +" + string(nodeData.AuthType) + " credentials"
		}

		switch nodeData.AuthType {
		case "basic_auth":
			username := decryptedConfig["username"].(string)
			password := decryptedConfig["password"].(string)
			// Basic Authentication
			req.SetBasicAuth(username, password)
			h.logger.Debug("Applied Basic Authentication")

		case "api_key":
			// Extract token only (no key/value map)
			apiKey, _ := decryptedConfig["api_key"].(string)

			if apiKey != "" {
				req.Header.Set("X-API-Key", apiKey)
				h.logger.Debug("Applied API Key Authentication")
			} else {
				h.logger.Warn("Missing API Key token in credential config")
			}

		case "oauth2":
			// Extract required OAuth2 fields
			clientID, _ := decryptedConfig["client_id"].(string)
			clientSecret, _ := decryptedConfig["client_secret"].(string)
			tokenURL, _ := decryptedConfig["token_url"].(string)

			if clientID != "" && clientSecret != "" && tokenURL != "" {
				// Get OAuth2 token
				token, err := h.getOAuth2Token(clientID, clientSecret, tokenURL)
				if err != nil {
					h.logger.Error("Failed to get OAuth2 token", "error", err)
					return models.NodeExecutionJSON{
						"status":  "failed",
						"message": "Failed to get OAuth2 token: " + err.Error(),
					}, false, "Failed to get OAuth2 token"
				}

				req.Header.Set("Authorization", "Bearer "+token)
				h.logger.Debug("Applied OAuth2 Authentication")
			} else {
				h.logger.Warn("Missing required OAuth2 fields in credential config")
				return models.NodeExecutionJSON{
					"status":  "failed",
					"message": "Missing required OAuth2 configuration (client_id, client_secret, token_url)",
				}, false, "Missing required OAuth2 configuration"
			}
		case "bearer_token":
			// Extract token only (no key/value map)
			token, _ := decryptedConfig["token"].(string)

			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
				h.logger.Debug("Applied Bearer Authentication")
			} else {
				h.logger.Warn("Missing token in credential config")
				return models.NodeExecutionJSON{
					"status":  "failed",
					"message": "Missing token in credential config",
				}, false, "Missing token in credential config"
			}
		case "header_auth":
			// Extract required header fields
			headerName, _ := decryptedConfig["header_name"].(string)
			headerValue, _ := decryptedConfig["header_value"].(string)

			if headerName != "" && headerValue != "" {
				req.Header.Set(headerName, headerValue)
				h.logger.Debug("Applied Header Authentication")
			} else {
				h.logger.Warn("Missing required header fields in credential config")
				return models.NodeExecutionJSON{
					"status":  "failed",
					"message": "Missing required header fields in credential config",
				}, false, "Missing required header fields in credential config"
			}

		default:
			//h.logger.Warn("Unsupported authentication type", "type", nodeData.AuthType)
			return models.NodeExecutionJSON{
				"status":  "failed",
				"message": "Unsupported authentication type: " + nodeData.AuthType,
			}, false, "Unsupported authentication type"
		}
	}

	// Execute the request
	startTime := time.Now()
	resp, err := client.Do(req)
	duration := time.Since(startTime).Milliseconds()

	if err != nil {
		h.logger.Error("HTTP request failed", "error", err, "method", nodeData.Method, "url", nodeData.URL)
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": fmt.Sprintf("Request failed: %v", err),
		}, false, fmt.Sprintf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		h.logger.Error("Failed to read response body", "error", err)
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": fmt.Sprintf("Failed to read response: %v", err),
		}, false, fmt.Sprintf("Failed to read response: %v", err)
	}

	// Prepare response data
	responseData := map[string]interface{}{
		"status":     resp.Status,
		"statusCode": resp.StatusCode,
		"headers":    resp.Header,
	}

	// Try to parse JSON response, if not possible store as string
	var jsonBody interface{}
	if err := json.Unmarshal(body, &jsonBody); err == nil {
		responseData["body"] = jsonBody
	} else {
		responseData["body"] = string(body)
	}

	// Check for error status codes
	if resp.StatusCode >= 400 {
		h.logger.Error("HTTP request failed with status", "status", resp.StatusCode, "url", nodeData.URL)
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": fmt.Sprintf("Request failed with status %d: %s", resp.StatusCode, resp.Status),
			"data":    responseData,
		}, false, fmt.Sprintf("Request failed with status %d: %s", resp.StatusCode, resp.Status)
	}

	h.logger.Info("HTTP request completed successfully", "status", resp.StatusCode, "duration_ms", duration)
	return models.NodeExecutionJSON{
		"status":  "success",
		"message": "Request completed successfully",
		"output":  responseData,
	}, true, ""
}

// executeFileConverterNode handles execution of file converter nodes
func (h *ExecutionHandler) executeFileConverterNode(nodeData *models.FileConverterNodeData) (models.NodeExecutionJSON, bool, string) {
	// In a real implementation, this would convert the file
	// For now, we'll simulate a successful conversion
	result := models.NodeExecutionJSON{
		"status":        "completed",
		"source_format": nodeData.SourceFormat,
		"target_format": nodeData.TargetFormat,
		"converted_at":  time.Now().Format(time.RFC3339),
	}
	return result, true, ""
}

func (h *ExecutionHandler) executeWebhookNode(nodeData *models.WebhookNodeData) (models.NodeExecutionJSON, bool, string) {
	// Get the webhook path from the node data
	if nodeData.Path == "" {
		h.logger.Error("Webhook path is empty")
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": "Webhook path is required",
		}, false, "Webhook path is required"
	}

	// Create a channel to receive the result from the goroutine
	resultChan := make(chan struct {
		resp    models.NodeExecutionJSON
		success bool
		msg     string
	}, 1)

	// Start polling for webhook response in a goroutine
	go func() {
		pollChan, err := h.webhookHandler.StartPolling(nodeData.Path)
		if err != nil {
			h.logger.Error("Failed to start webhook polling",
				"error", err,
				"webhook_path", nodeData.Path)
			resultChan <- struct {
				resp    models.NodeExecutionJSON
				success bool
				msg     string
			}{
				resp: models.NodeExecutionJSON{
					"status":  "failed",
					"message": "Failed to start webhook polling: " + err.Error(),
				},
				success: false,
				msg:     "Failed to start webhook polling",
			}
			return
		}

		// Ensure we stop polling when done
		defer func() {
			h.logger.Debug("Stopping webhook polling", "path", nodeData.Path)
			h.webhookHandler.StopPolling(nodeData.Path)
		}()

		h.logger.Info("Waiting for webhook...", "path", nodeData.Path)

		// Wait for webhook response
		msg := <-pollChan
		h.logger.Info("Webhook received successfully", "path", nodeData.Path)

		// If message is empty, return success with no content
		if msg == "" {
			resultChan <- struct {
				resp    models.NodeExecutionJSON
				success bool
				msg     string
			}{
				resp: models.NodeExecutionJSON{
					"status":  "completed",
					"message": "Webhook received with empty body",
				},
				success: true,
				msg:     "",
			}
			return
		}

		// Try to parse the message as JSON
		var jsonMsg map[string]interface{}
		if err := json.Unmarshal([]byte(msg), &jsonMsg); err != nil {
			h.logger.Error("Failed to unmarshal webhook response",
				"error", err,
				"response", msg)
			resultChan <- struct {
				resp    models.NodeExecutionJSON
				success bool
				msg     string
			}{
				resp: models.NodeExecutionJSON{
					"status":  "failed",
					"message": "Failed to parse webhook response: " + err.Error(),
					"output":  msg,
				},
				success: false,
				msg:     "Failed to parse webhook response",
			}
			return
		}

		// Return success with the parsed JSON
		resultChan <- struct {
			resp    models.NodeExecutionJSON
			success bool
			msg     string
		}{
			resp: models.NodeExecutionJSON{
				"status":  "completed",
				"message": "Webhook received successfully",
				"output":  jsonMsg,
			},
			success: true,
			msg:     "",
		}
	}()

	// Wait for the result from the goroutine
	result := <-resultChan
	return result.resp, result.success, result.msg
}
func (h *ExecutionHandler) executeSchedulerNode(nodeId string, nodeData *models.SchedulerNodeData, test bool) (models.NodeExecutionJSON, bool, string) {
	if nodeData == nil {
		h.logger.Error("Invalid scheduler configuration")
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  "No scheduler configuration provided",
		}, false, "Invalid scheduler configuration"
	}

	err := nodeData.Validate()
	if err != nil {
		h.logger.Error("Invalid scheduler configuration", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  fmt.Sprintf("Invalid scheduler configuration: %v", err),
		}, false, "Invalid scheduler configuration"
	}
	input := models.NodeExecutionJSON{
		"status": "completed",
		"output": models.NodeExecutionJSON{
			"trigger_type": "scheduler",
			"trigger_node": nodeId,
			"triggered_at": time.Now().Format(time.RFC3339),
			"timestamp":    time.Now().Format(time.RFC3339),
			"day_of_week":  time.Now().Weekday().String(),
			"hour":         time.Now().Hour(),
			"day":          time.Now().Day(),
			"month":        time.Now().Month(),
			"year":         time.Now().Year(),
			"day_of_year":  time.Now().YearDay(),
		},
	}
	if test {
		return input, true, ""
	}

	err = ScheduleJob(nodeId, nodeData)
	if err != nil {
		h.logger.Error("Failed to schedule: ", "error", err)
		return models.NodeExecutionJSON{
			"status": "failed",
			"error":  fmt.Sprintf("Failed to schedule: %v", err),
		}, false, "Failed to schedule"
	}

	return input, true, ""
}

func (h *ExecutionHandler) executeWaitNode(nodeData *models.WaitNodeData, inputData map[string]interface{}) (models.NodeExecutionJSON, bool, string) {
	var waitDuration time.Duration
	var result models.NodeExecutionJSON
	now := time.Now()

	switch nodeData.WaitType {
	case "duration":
		// Calculate duration based on the unit
		switch nodeData.Unit {
		case "seconds":
			waitDuration = time.Duration(nodeData.Duration) * time.Second
		case "minutes":
			waitDuration = time.Duration(nodeData.Duration) * time.Minute
		case "hours":
			waitDuration = time.Duration(nodeData.Duration) * time.Hour
		case "days":
			waitDuration = time.Duration(nodeData.Duration) * 24 * time.Hour
		case "weeks":
			waitDuration = time.Duration(nodeData.Duration) * 24 * 7 * time.Hour
		case "months":
			// Approximate month as 30 days
			waitDuration = time.Duration(nodeData.Duration) * 30 * 24 * time.Hour
		case "years":
			// Approximate year as 365 days
			waitDuration = time.Duration(nodeData.Duration) * 365 * 24 * time.Hour
		default:
			return models.NodeExecutionJSON{
				"status":  "failed",
				"message": "Invalid wait unit: " + nodeData.Unit,
			}, false, "Invalid wait unit: " + nodeData.Unit
		}

		h.logger.Info("Waiting for duration", "duration", waitDuration, "unit", nodeData.Unit)

		// Create a context with timeout for the wait duration
		ctx, cancel := context.WithTimeout(context.Background(), waitDuration)
		defer cancel()

		// Wait for the duration or until context is done
		select {
		case <-ctx.Done():
			// Continue with execution after wait duration
		}

		completedAt := time.Now()
		result = models.NodeExecutionJSON{
			"status":         "completed",
			"wait_type":      "duration",
			"duration":       nodeData.Duration,
			"unit":           nodeData.Unit,
			"duration_ms":    int64(waitDuration / time.Millisecond),
			"started_at":     now.Format(time.RFC3339Nano),
			"completed_at":   completedAt.Format(time.RFC3339Nano),
			"actual_wait_ms": int64(completedAt.Sub(now).Milliseconds()),
		}

	case "until":
		if nodeData.WaitUntil == "" {
			return models.NodeExecutionJSON{
				"status":  "failed",
				"message": "wait_until field is required for 'until' wait type",
			}, false, "wait_until field is required for 'until' wait type"
		}

		// Parse the target time using RFC3339 format (e.g., 2006-01-02T15:04:05Z07:00)
		targetTime, err := time.Parse(time.RFC3339, nodeData.WaitUntil)
		if err != nil {
			// Try parsing with common time formats if RFC3339 fails
			formats := []string{
				"2006-01-02T15:04:05Z07:00",
				"2006-01-02T15:04:05.999999999Z07:00",
				"2006-01-02T15:04:05",
				"2006-01-02 15:04:05",
				"2006-01-02 15:04",
				time.RFC822,
				time.RFC1123,
				"2006-01-02",
			}

			//var parseErr error
			for _, format := range formats {
				if parsedTime, parseErr := time.ParseInLocation(format, nodeData.WaitUntil, time.Local); parseErr == nil {
					targetTime = parsedTime
					err = nil
					break
				}
			}

			if err != nil {
				return models.NodeExecutionJSON{
					"status":     "failed",
					"message":    "Invalid time format. Please use RFC3339 format (e.g., 2006-01-02T15:04:05Z07:00)",
					"time_input": nodeData.WaitUntil,
				}, false, "Invalid time format: " + err.Error()
			}
		}

		// If the time doesn't have a timezone, assume it's in local timezone
		if targetTime.Location() == time.UTC {
			targetTime = time.Date(
				targetTime.Year(),
				targetTime.Month(),
				targetTime.Day(),
				targetTime.Hour(),
				targetTime.Minute(),
				targetTime.Second(),
				targetTime.Nanosecond(),
				time.Local,
			)
		}

		// Calculate duration until target time
		waitDuration = targetTime.Sub(now)
		if waitDuration < 0 {
			return models.NodeExecutionJSON{
				"status":     "failed",
				"message":    "Target time is in the past: " + targetTime.Format(time.RFC3339),
				"time_input": nodeData.WaitUntil,
				"parsed_at":  now.Format(time.RFC3339Nano),
			}, false, "Target time is in the past: " + targetTime.Format(time.RFC3339)
		}

		h.logger.Info("Waiting until",
			"target_time", targetTime.Format(time.RFC3339Nano),
			"duration", waitDuration,
			"input", nodeData.WaitUntil,
		)

		// Create a context with timeout for the wait duration
		ctx, cancel := context.WithTimeout(context.Background(), waitDuration)
		defer cancel()

		// Wait until the target time or context is done
		select {
		case <-ctx.Done():
			// Continue with execution after wait duration
		}

		completedAt := time.Now()
		result = models.NodeExecutionJSON{
			"status":         "completed",
			"wait_type":      "until",
			"target_time":    targetTime.Format(time.RFC3339Nano),
			"input_time":     nodeData.WaitUntil,
			"duration_ms":    int64(waitDuration / time.Millisecond),
			"started_at":     now.Format(time.RFC3339Nano),
			"completed_at":   completedAt.Format(time.RFC3339Nano),
			"actual_wait_ms": int64(completedAt.Sub(now).Milliseconds()),
		} // Include the input data in the response

	default:
		return models.NodeExecutionJSON{
			"status":  "failed",
			"message": "Invalid wait type: " + nodeData.WaitType,
		}, false, "Invalid wait type: " + nodeData.WaitType
	}

	result["output"], _ = extractNestedWildcard(inputData, "result", "output")

	return result, true, ""
}

var arrayKeyRegex = regexp.MustCompile(`^(\w+)\[(\d+|\*)\]$`)

func extractNestedWildcard(data interface{}, keys ...string) (interface{}, bool) {
	current := data

	for i, key := range keys {
		current = utils.NormalizeMapTypes(current)

		switch val := current.(type) {

		case map[string]interface{}:
			// Support array notation like output[0] or output[*]
			if matches := arrayKeyRegex.FindStringSubmatch(key); len(matches) == 3 {
				mapKey := matches[1]
				indexOrStar := matches[2]
				arrVal, ok := val[mapKey]
				if !ok {
					return nil, false
				}
				arr, ok := arrVal.([]interface{})
				if !ok {
					return nil, false
				}

				if indexOrStar == "*" {
					if i+1 >= len(keys) {
						return arr, true
					}
					nextKey := keys[i+1:]
					var results []interface{}
					for _, item := range arr {
						if r, ok := extractNestedWildcard(item, nextKey...); ok {
							results = append(results, r)
						}
					}
					return results, true
				}

				index, err := strconv.Atoi(indexOrStar)
				if err != nil || index < 0 || index >= len(arr) {
					return nil, false
				}
				current = arr[index]

			} else {
				next, ok := val[key]
				if !ok {
					return nil, false
				}
				current = next
			}

		case []interface{}:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(val) {
				return nil, false
			}
			current = val[index]

		default:
			return nil, false
		}
	}

	return current, true
}

func (h *ExecutionHandler) executeConvertToFileNode(nodeData *models.ConvertToFileNodeData, inputData map[string]interface{}) (models.NodeExecutionJSON, bool, string) {
	result := models.NodeExecutionJSON{
		"status": "completed",
	}
	rawOutput, ok := extractNestedWildcard(inputData, "result", "output")
	if !ok {
		result["status"] = "failed"
		result["error"] = `"output" field missing in input`
		return result, false, `"output" field missing in input`
	}

	var (
		outputBytes []byte
		fileName    string
		fileExt     string
		mimeType    string
	)

	switch strings.ToLower(nodeData.Operation) {
	case "json":
		fileExt = "json"
		mimeType = "application/json"
		fileName = nodeData.FileName
		if fileName == "" {
			fileName = "file.json"
		}

		if nodeData.Pretty {
			outputBytes, _ = json.MarshalIndent(rawOutput, "", "  ")
		} else {
			outputBytes, _ = json.Marshal(rawOutput)
		}

		if nodeData.AddBOM {
			outputBytes = append([]byte{0xEF, 0xBB, 0xBF}, outputBytes...)
		}

	case "csv":
		fileExt = "csv"
		mimeType = "text/csv"
		fileName = nodeData.FileName
		if fileName == "" {
			fileName = "file.csv"
		}

		delimiter := ','
		if nodeData.Delimiter != "" {
			delimiter = rune(nodeData.Delimiter[0])
		}

		buffer := &bytes.Buffer{}
		writer := csv.NewWriter(buffer)
		writer.Comma = delimiter

		// Validate and convert output to []interface{}
		dataSlice, ok := rawOutput.([]interface{})
		if !ok {
			result["status"] = "failed"
			result["error"] = `"output" must be an array of objects for CSV export`
			return result, false, `"output" must be an array of objects for CSV export`
		}

		var headers []string
		headerSet := make(map[string]bool)
		for _, item := range dataSlice {
			if row, ok := item.(map[string]interface{}); ok {
				for k := range row {
					if !headerSet[k] {
						headers = append(headers, k)
						headerSet[k] = true
					}
				}
			}
		}

		if nodeData.HeaderRow {
			writer.Write(headers)
		}

		for _, item := range dataSlice {
			if row, ok := item.(map[string]interface{}); ok {
				record := make([]string, len(headers))
				for i, h := range headers {
					record[i] = fmt.Sprintf("%v", row[h])
				}
				writer.Write(record)
			}
		}
		writer.Flush()
		outputBytes = buffer.Bytes()

	default:
		result["status"] = "failed"
		result["error"] = "Unsupported operation"
		return result, false, "Unsupported operation"
	}

	result["output"] = map[string]interface{}{
		nodeData.OutputField: map[string]interface{}{
			"file_name":      fileName,
			"file_extension": fileExt,
			"mime_type":      mimeType,
			"file_size":      humanReadableSize(len(outputBytes)),
			"content":        base64.StdEncoding.EncodeToString(outputBytes),
		},
	}
	return result, true, ""
}

func humanReadableSize(bytes int) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d bytes", bytes)
	}
}

// processNodeTemplates processes any template variables in the node data using the provided input
func (h *ExecutionHandler) processNodeTemplates(nodeData interface{}, input map[string]interface{}) error {
	if input == nil || len(input) == 0 {
		return nil
	}
	switch data := nodeData.(type) {
	case *models.DatabaseNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.EmailNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.HTTPNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.SchedulerNodeData:
		//dataBytes, err := json.Marshal(data)
		//if err != nil {
		//	return err
		//}
		//inputDataBytes, err := json.Marshal(input)
		//if err != nil {
		//	return fmt.Errorf("failed to marshal input data: %w", err)
		//}
		//input = map[string]interface{}{}
		//if err := json.Unmarshal(inputDataBytes, &input); err != nil {
		//	return fmt.Errorf("failed to unmarshal input data: %w", err)
		//}
		//
		//engine := GetConditionEngine()
		//processedData, err := engine.ProcessExpression(string(dataBytes), input)
		//if err != nil {
		//	return fmt.Errorf("failed to process node data expressions: %w", err)
		//}
		//
		//// Unmarshal the processed data back into the node
		//if err := json.Unmarshal([]byte(processedData), &data); err != nil {
		//	return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		//}

	case *models.WebhookNodeData:
		//dataBytes, err := json.Marshal(data)
		//if err != nil {
		//	return err
		//}
		//inputDataBytes, err := json.Marshal(input)
		//if err != nil {
		//	return fmt.Errorf("failed to marshal input data: %w", err)
		//}
		//input = map[string]interface{}{}
		//if err := json.Unmarshal(inputDataBytes, &input); err != nil {
		//	return fmt.Errorf("failed to unmarshal input data: %w", err)
		//}
		//
		//engine := GetConditionEngine()
		//processedData, err := engine.ProcessExpression(string(dataBytes), input)
		//if err != nil {
		//	return fmt.Errorf("failed to process node data expressions: %w", err)
		//}
		//
		//// Unmarshal the processed data back into the node
		//if err := json.Unmarshal([]byte(processedData), &data); err != nil {
		//	return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		//}

	case *models.TransformNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.ConvertToFileNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}

	case *models.WaitNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.ConditionalNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.ApprovalNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.ApproverNodeData:
		dataBytes, err := json.Marshal(data)
		if err != nil {
			return err
		}
		inputDataBytes, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("failed to marshal input data: %w", err)
		}
		input = map[string]interface{}{}
		if err := json.Unmarshal(inputDataBytes, &input); err != nil {
			return fmt.Errorf("failed to unmarshal input data: %w", err)
		}

		engine := GetConditionEngine()
		processed, err := engine.ProcessExpression(string(dataBytes), input)
		if err != nil {
			return fmt.Errorf("failed to process node data expressions: %w", err)
		}

		// Handle correct type for unmarshalling
		var processedBytes []byte
		switch v := processed.(type) {
		case string:
			processedBytes = []byte(v)
		default:
			processedBytes, err = json.Marshal(v)
			if err != nil {
				return fmt.Errorf("failed to marshal processed node data: %w", err)
			}
		}

		// Unmarshal into original struct
		if err := json.Unmarshal(processedBytes, data); err != nil {
			return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		}
	case *models.FormSubmissionNodeData:
		//dataBytes, err := json.Marshal(data)
		//if err != nil {
		//	return err
		//}
		//inputDataBytes, err := json.Marshal(input)
		//if err != nil {
		//	return fmt.Errorf("failed to marshal input data: %w", err)
		//}
		//input = map[string]interface{}{}
		//if err := json.Unmarshal(inputDataBytes, &input); err != nil {
		//	return fmt.Errorf("failed to unmarshal input data: %w", err)
		//}
		//
		//engine := GetConditionEngine()
		//processedData, err := engine.ProcessExpression(string(dataBytes), input)
		//if err != nil {
		//	return fmt.Errorf("failed to process node data expressions: %w", err)
		//}
		//
		//// Unmarshal the processed data back into the node
		//if err := json.Unmarshal([]byte(processedData), &data); err != nil {
		//	return fmt.Errorf("failed to unmarshal processed node data: %w", err)
		//}
	default:
		return fmt.Errorf("unsupported node data type: %T", data)
	}
	return nil
}

// TestNode tests an individual node
// POST /api/executions/:workflowID/test-node/:nodeID
func (h *ExecutionHandler) TestNode(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	type TestNodeRequest struct {
		Input json.RawMessage `json:"input,omitempty"`
	}

	// Get workflowID and nodeID from URL params
	workflowID, err := uuid.Parse(c.Params("workflowID"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	nodeID, err := uuid.Parse(c.Params("nodeID"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid node ID",
		})
	}

	var node models.WorkflowNode
	if err := h.db.Preload("Workflow").First(&node, "id = ? AND workflow_id = ?", nodeID, workflowID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Node not found in the specified workflow",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node",
		})
	}
	var workflow models.Workflow
	if err = h.db.Preload("Nodes").Preload("Connections").First(&workflow, "id = ?", workflowID).Error; err != nil {
		h.logger.Error("Failed to load workflow",
			"workflowID", workflowID,
			"error", err,
		)
		return fmt.Errorf("failed to load workflow: %w", err)
	}
	var workflowExecutionCount int64
	if err = h.db.Model(&models.WorkflowExecution{}).
		Where("workflow_id = ? AND is_test = true", workflowID).
		Count(&workflowExecutionCount).Error; err != nil {

		h.logger.Error("Failed to count workflow executions",
			"workflowID", workflowID,
			"error", err,
		)
		return fmt.Errorf("failed to count workflow executions: %w", err)
	}

	execution, err := createWorkflowExecution(h.db, &workflow, userID, workflowExecutionCount+1, true)
	if err != nil {
		h.logger.Error("Failed to create workflow execution",
			"workflowID", workflowID,
			"error", err,
		)
		return c.Status(400).JSON(fiber.Map{"error": fmt.Sprintf("failed to create execution record: %v", err)})
	}

	nodeExec, err := createNodeExecution(h.db, execution.ID, &node, 0)
	if err != nil {
		h.logger.Error("Failed to create node execution",
			"workflowID", workflowID,
			"nodeID", nodeID,
			"error", err,
		)
		return c.Status(400).JSON(fiber.Map{"error": fmt.Sprintf("failed to create node execution: %v", err)})
	}

	var req TestNodeRequest
	if err := c.BodyParser(&req); err != nil {
		updateNodeExecution(h.db, nodeExec, "failed", "Failed to parse request body", nil, nil)
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.Error = "Failed to parse request body"
		execution.Status = "failed"
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
		h.db.Save(&execution)
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Parse input data if provided
	var inputData map[string]interface{}
	if len(req.Input) > 0 {
		if err := json.Unmarshal(req.Input, &inputData); err != nil {
			updateNodeExecution(h.db, nodeExec, "failed", fmt.Sprintf("Invalid input data format: %v", err), nil, nil)
			execution.CompletedAt = utils.TimePtr(time.Now())
			execution.Error = fmt.Sprintf("Invalid input data format: %v", err)
			execution.Status = "failed"
			execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
			h.db.Save(&execution)
			return c.Status(400).JSON(fiber.Map{
				"error": "Invalid input data format",
			})
		}
	} else {
		inputData = make(map[string]interface{})
	}

	// Parse node data based on node type
	nodeData, err := models.ParseNodeData(node.Type, node.Data)
	if err != nil {
		updateNodeExecution(h.db, nodeExec, "failed", fmt.Sprintf("Failed to parse node data: %v", err), inputData, nil)
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.Error = fmt.Sprintf("Failed to parse node data: %v", err)
		execution.Status = "failed"
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
		execution.UpdatedAt = time.Now()
		h.db.Save(&execution)
		return c.Status(400).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to parse node data: %v", err),
		})
	}

	// Process any template variables in the node data
	if err := h.processNodeTemplates(nodeData, inputData); err != nil {
		updateNodeExecution(h.db, nodeExec, "failed", fmt.Sprintf("Failed to process template variables: %v", err), inputData, nil)
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.Error = fmt.Sprintf("Failed to process template variables: %v", err)
		execution.Status = "failed"
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
		execution.UpdatedAt = time.Now()
		h.db.Save(&execution)
		return c.Status(400).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to process template variables: %v", err),
		})
	}

	// Execute the node based on its type
	var (
		result models.NodeExecutionJSON
		status bool
		msg    string
	)
	switch data := nodeData.(type) {
	case *models.DatabaseNodeData:
		result, status, msg = h.executeDatabaseNode(data)
	case *models.EmailNodeData:
		result, status, msg = h.executeEmailNode(data, inputData)
	case *models.ConditionalNodeData:
		result, status, msg = h.executeConditionalNode(data, inputData)
	case *models.HTTPNodeData:
		result, status, msg = h.executeHTTPNode(data)
	case *models.FileConverterNodeData:
		result, status, msg = h.executeFileConverterNode(data)
	case *models.SchedulerNodeData:
		result, status, msg = h.executeSchedulerNode(node.ID.String(), data, true)
	case *models.WebhookNodeData:
		result, status, msg = h.executeWebhookNode(data)
		nodeExec.StartedAt = time.Now()
	case *models.WaitNodeData:
		// Pass input data to the wait node
		// If inputData is nil, create an empty map
		result, status, msg = h.executeWaitNode(data, inputData)
	case *models.TransformNodeData:
		result, status, msg = h.executeTransformNode(data, inputData)
	case *models.ConvertToFileNodeData:
		result, status, msg = h.executeConvertToFileNode(data, inputData)
	case *models.ApprovalNodeData:
		result, status, msg = h.executeApprovalNode(data, inputData)
	case *models.ApproverNodeData:
		result, status, msg = h.executeApproverNode(node.ID.String(), data, inputData)
	case *models.FormSubmissionNodeData:
		result, status, msg = h.executeFormSubmissionNode(workflowID, userID, data, inputData)
	default:
		updateNodeExecution(h.db, nodeExec, "failed", fmt.Sprintf("Unsupported node type: %T", data), inputData, nil)
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.Error = fmt.Sprintf("Unsupported node type: %T", data)
		execution.Status = "failed"
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
		execution.UpdatedAt = time.Now()
		h.db.Save(&execution)
		return c.Status(400).JSON(fiber.Map{
			"error": fmt.Sprintf("Unsupported node type: %T", data),
		})
	}
	fmt.Println("result", result, "\nstatus", status, "\nmsg", msg)
	results := map[string]interface{}{"success": status, "result": result}
	resp, _ := json.Marshal(results)
	resultMap := make(map[string]interface{})
	json.Unmarshal(resp, &resultMap)

	if !status {
		updateNodeExecution(h.db, nodeExec, "failed", fmt.Sprintf("Node execution failed: %s", msg), inputData, nil)
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.Error = fmt.Sprintf("Node execution failed: %s", msg)
		execution.Status = "failed"
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
		execution.UpdatedAt = time.Now()
		h.db.Save(&execution)
	} else {
		nodeExec.Input = models.JSONB(inputData)
		nodeExec.Output = models.JSONB(resultMap)
		nodeExec.CompletedAt = time.Now()
		nodeExec.Status = utils.StringPtr("completed")
		nodeExec.Duration = utils.Int64Ptr(nodeExec.CompletedAt.Sub(nodeExec.StartedAt).Nanoseconds())
		nodeExec.UpdatedAt = time.Now()
		h.db.Save(&nodeExec)

		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.Status = "completed"
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Nanoseconds())
		execution.UpdatedAt = time.Now()
		h.db.Save(&execution)
	}
	// Create audit log
	auditUserID := userID
	targetID := node.ID
	models.CreateAuditLog(h.db, &auditUserID, "test", "workflow_node", &targetID, map[string]interface{}{"workflow_id": node.WorkflowID, "node_type": node.Type}, utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(resultMap)
}
func (h *ExecutionHandler) isWorkflowActive(workflowID uuid.UUID) bool {
	var workflow models.Workflow
	if err := h.db.First(&workflow, "id = ?", workflowID).Error; err != nil {
		return false
	}
	return workflow.Status == "active"
}

func (h *ExecutionHandler) executeConditionalNode(nodeData *models.ConditionalNodeData, inputData map[string]interface{}) (models.NodeExecutionJSON, bool, string) {
	result := models.NodeExecutionJSON{
		"status":       "completed",
		"final_result": false,
	}

	if len(nodeData.Conditions) == 0 {
		result["status"] = "failed"
		result["error"] = "no conditions provided"
		return result, false, ""
	}

	var finalResult bool
	//var evaluationLog []map[string]interface{}
	var conditionError error
	engine := GetConditionEngine()

	// Evaluate the first condition
	firstCond := nodeData.Conditions[0]
	condResult, err := engine.EvaluateCondition(firstCond, nodeData.IgnoreCase, nodeData.ConvertTypes)
	if err != nil {
		result["status"] = "failed"
		result["error"] = fmt.Sprintf("error evaluating condition %s: %v", firstCond.ID, err)
		return result, false, ""
	}

	//evaluationLog = append(evaluationLog, map[string]interface{}{
	//	"id":            firstCond.ID,
	//	"left_value":    firstCond.LeftValue,
	//	"operator":      firstCond.Operator,
	//	"right_value":   firstCond.RightValue,
	//	"result":        condResult,
	//	"logic_op":      "START",
	//	"ignore_case":   nodeData.IgnoreCase,
	//	"convert_types": nodeData.ConvertTypes,
	//})

	finalResult = condResult

	// Evaluate remaining conditions
	for i := 1; i < len(nodeData.Conditions); i++ {
		cond := nodeData.Conditions[i]
		logicOp := nodeData.LogicOp
		if logicOp == "" {
			logicOp = "AND" // Default to AND
		}

		condResult, err := engine.EvaluateCondition(cond, nodeData.IgnoreCase, nodeData.ConvertTypes)
		if err != nil {
			conditionError = err
			continue
			//evaluationLog = append(evaluationLog, map[string]interface{}{
			//	"id":            cond.ID,
			//	"left_value":    cond.LeftValue,
			//	"operator":      cond.Operator,
			//	"right_value":   cond.RightValue,
			//	"error":         err.Error(),
			//	"logic_op":      logicOp,
			//	"ignore_case":   nodeData.IgnoreCase,
			//	"convert_types": nodeData.ConvertTypes,
			//})
		}

		// Apply logic operator
		switch strings.ToUpper(logicOp) {
		case "AND":
			finalResult = finalResult && condResult
		case "OR":
			finalResult = finalResult || condResult
		default:
			result["status"] = "failed"
			result["error"] = fmt.Sprintf("unsupported logic operator: %s", logicOp)
			return result, false, ""
		}

		//evaluationLog = append(evaluationLog, map[string]interface{}{
		//	"id":            cond.ID,
		//	"left_value":    cond.LeftValue,
		//	"operator":      cond.Operator,
		//	"right_value":   cond.RightValue,
		//	"result":        condResult,
		//	"logic_op":      logicOp,
		//	"ignore_case":   nodeData.IgnoreCase,
		//	"convert_types": nodeData.ConvertTypes,
		//})
	}

	// Set the final result
	result["final_result"] = finalResult
	//result["conditions"] = evaluationLog

	// Determine the output port
	//outputPort := "2" // Default to false branch
	//if finalResult {
	//	outputPort = "1" // True branch
	//}

	if conditionError != nil {
		result["status"] = "failed"
		result["error"] = conditionError.Error()
		return result, true, ""
	}

	result["output"], _ = extractNestedWildcard(inputData, "result", "output")

	return result, true, ""
}

func (h *ExecutionHandler) executeApprovalNode(nodeData *models.ApprovalNodeData, inputData map[string]interface{}) (map[string]interface{}, bool, string) {
	result := map[string]interface{}{
		"status": "completed",
	}

	// Get approval fields for validation
	query := h.db.Model(&models.ApprovalField{})
	if nodeData.ApprovalTypeID != "" {
		query = query.Where("approval_type_id = ?", nodeData.ApprovalTypeID)
	}

	var fields []models.ApprovalField
	if err := query.Order("\"order\" ASC").Find(&fields).Error; err != nil {
		result["status"] = "failed"
		result["error"] = fmt.Sprintf("error getting approval fields: %v", err)
		return result, false, ""
	}

	// Validate the node data
	for _, field := range fields {
		if field.Required {
			if _, ok := nodeData.Data[field.Name]; !ok {
				result["status"] = "failed"
				result["error"] = fmt.Sprintf("field %s is required", field.Name)
				return result, false, ""
			}
		}
	}
	if nodeData.AutoMap {
		data, _ := extractNestedWildcard(inputData, "result", "output")
		result["output"] = map[string]interface{}{
			"approval_type_id": nodeData.ApprovalTypeID,
			"data":             data,
		}
		return result, true, ""
	}

	// Add approval request ID to the result for reference
	//result["approval_type_id"] = nodeData.ApprovalTypeID
	result["output"] = map[string]interface{}{
		"approval_type_id": nodeData.ApprovalTypeID,
		"data":             nodeData.Data,
	}

	return result, true, ""
}

func (h *ExecutionHandler) executeFormSubmissionNode(workflowID uuid.UUID, userId string, nodeData *models.FormSubmissionNodeData, inputData map[string]interface{}) (map[string]interface{}, bool, string) {
	result := map[string]interface{}{
		"status": "completed",
	}

	// parsing approval type id
	_, err := uuid.Parse(nodeData.ApprovalTypeID)
	if err != nil {
		result["status"] = "failed"
		result["error"] = fmt.Sprintf("invalid approval type ID: %v", err)
		return result, false, ""
	}

	//get approval type
	var approvalType models.ApprovalType
	if err := h.db.First(&approvalType, "id = ?", nodeData.ApprovalTypeID).Error; err != nil {
		result["status"] = "failed"
		result["error"] = fmt.Sprintf("error getting approval type: %v", err)
		return result, false, ""
	}

	//update the approval type id to workflow
	//var workflow models.Workflow
	//if err := h.db.First(&workflow, "id = ?", workflowID.String()).Error; err != nil {
	//	result["status"] = "failed"
	//	result["error"] = fmt.Sprintf("error getting workflow: %v", err)
	//	return result, false, ""
	//}
	//updates := map[string]interface{}{
	//	"approval_type_id": nodeData.ApprovalTypeID,
	//}
	//if err := h.db.Model(&workflow).Updates(updates).Error; err != nil {
	//	result["status"] = "failed"
	//	result["error"] = fmt.Sprintf("error updating workflow with approval type id: %v", err)
	//	return result, false, ""
	//}

	//input, _ := extractNestedWildcard(inputData, "result", "output")
	//inputMap, ok := input.(map[string]interface{})
	//if !ok {
	//	result["status"] = "failed"
	//	result["error"] = fmt.Sprintf("error getting approval type: %v", err)
	//	return result, false, ""
	//}

	approvalTypeID, _ := uuid.Parse(nodeData.ApprovalTypeID)
	// Create the approval request
	approvalReq := CreateApprovalRequestRequest{
		ApprovalTypeID: approvalTypeID,
		RequesterID:    userId,
		Data:           inputData,
		Title:          approvalType.Name, // or get title from nodeData/inputData as needed
		Description:    approvalType.Description,
		DueDays:        nodeData.DueDays, // Set appropriate due date
	}

	// Call the CreateApprovalRequest function
	createdRequest, err := CreateApprovalRequest(false, true, h.db, approvalReq)
	if err != nil {
		result["status"] = "failed"
		result["error"] = fmt.Sprintf("failed to create approval request: %v", err)
		return result, false, ""
	}

	result["approval_request_id"] = createdRequest.ID
	result["approval_type_id"] = nodeData.ApprovalTypeID
	result["created_request"] = createdRequest
	result["output"] = map[string]interface{}{}
	return result, true, ""
}

func (h *ExecutionHandler) executeApproverNode(nodeId string, nodeData *models.ApproverNodeData, inputData map[string]interface{}) (map[string]interface{}, bool, string) {
	result := map[string]interface{}{
		"status": "completed",
	}

	// Start a new transaction
	tx := h.db.Begin()
	if tx.Error != nil {
		result["status"] = "failed"
		result["error"] = "failed to start transaction: " + tx.Error.Error()
		return result, false, ""
	}

	// Defer a rollback in case anything fails
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			result["status"] = "failed"
			result["error"] = fmt.Sprintf("panic in executeApproverNode: %v", r)
		}
	}()

	// 1. Validate the node data
	//if err := nodeData.Validate(); err != nil {
	//	tx.Rollback()
	//	result["status"] = "failed"
	//	result["error"] = "validation error: " + err.Error()
	//	return result, false, ""
	//}
	output, ok := extractNestedWildcard(inputData, "result", "output", "approval_request_id")
	if !ok {
		tx.Rollback()
		result["status"] = "failed"
		result["error"] = "failed to extract output from inputData"
		return result, false, ""
	}
	approvalRequestID, ok := output.(string)
	if !ok {
		tx.Rollback()
		result["status"] = "failed"
		result["error"] = "failed to extract approvalRequestID from output"
		return result, false, ""
	}

	// 2. Get the approval request
	var approvalRequest models.ApprovalRequest
	if err := tx.Preload("Approvers").
		First(&approvalRequest, "id = ?", approvalRequestID).Error; err != nil {
		tx.Rollback()
		result["status"] = "failed"
		result["error"] = "approval request not found: " + err.Error()
		return result, false, ""
	}

	//typeId, err := uuid.Parse(nodeData.ApprovalTypeID)
	//if err != nil {
	// tx.Rollback()
	// result["status"] = "failed"
	// result["error"] = "invalid approval type ID: " + err.Error()
	// return result, false, ""
	//}

	//req := CreateApprovalLevelRequest{
	// ApprovalTypeID: typeId,
	// ApproverType:   nodeData.ApproversType,
	//}
	//
	//for _, approverValue := range nodeData.ApproversValues {
	// // Check if approval level already exists
	// var existingLevel models.ApprovalLevel
	// err := tx.Where("approval_type_id = ? AND approver_value = ?",
	//    typeId, approverValue.ApproverID).
	//    First(&existingLevel).Error
	//
	// if err == nil {
	//    // Approval level already exists, skip creation
	//    continue
	// } else if err != gorm.ErrRecordNotFound {
	//    // If error is anything other than "not found", return the error
	//    tx.Rollback()
	//    result["status"] = "failed"
	//    result["error"] = "failed to check existing approval level: " + err.Error()
	//    return result, false, ""
	// }
	//
	// // If we get here, no existing approval level was found, so create a new one
	// //req.Name = approverValue.Name
	// req.ApproverValue = approverValue.ApproverID
	// if approverValue.Level != 0 {
	//    req.Level = approverValue.Level
	// } else {
	//    req.Level = 1
	// }
	//
	// // Create approval level
	// _, err = CreateApprovalLevel(tx, req)
	// if err != nil {
	//    tx.Rollback()
	//    result["status"] = "failed"
	//    result["error"] = "failed to create approval level: " + err.Error()
	//    return result, false, ""
	// }
	//}

	// 3. Process approvers based on type
	var allApprovers []models.User

	// 4. Process each approver value
	for _, approverValue := range nodeData.ApproversValues {
		var users []models.User
		var err error

		// Get users based on approver type
		switch nodeData.ApproversType {
		case "users":
			var user models.User
			if err = tx.Where("id = ?", approverValue).First(&user).Error; err == nil {
				users = append(users, user)
			}

		case "roles":
			var roleUsers []models.User
			if err := tx.Where("role_ids @> ?", pq.StringArray{approverValue}).Find(&roleUsers).Error; err != nil {
				tx.Rollback()
				result["status"] = "failed"
				result["error"] = "failed to fetch users by role: " + err.Error()
				return result, false, "failed to fetch users by role"
			}
			users = append(users, roleUsers...)

		case "department-managers":
			var user models.User
			if err = tx.Where("id = ?", approverValue).First(&user).Error; err == nil {
				users = append(users, user)
			}
		case "multi-user":
			// Handle multiple user IDs (comma-separated)
			userIDs := strings.Split(approverValue, ",")
			if len(userIDs) > 0 {
				err = tx.Where("id IN (?)", userIDs).Find(&users).Error
			}

		default:
			err = fmt.Errorf("unsupported approver type: %s", nodeData.ApproversType)
		}

		if err != nil {
			tx.Rollback()
			result["status"] = "failed"
			result["error"] = fmt.Sprintf("error getting %s approvers: %v",
				nodeData.ApproversType, err)
			return result, false, ""
		}

		if len(users) == 0 {
			h.logger.Warn("No users found for approver value",
				"type", nodeData.ApproversType,
				"value", approverValue)
			continue
		}

		// Add to approvers with their level
		for _, user := range users {
			allApprovers = append(allApprovers, user)
		}
	}

	if len(allApprovers) == 0 {
		tx.Rollback()
		result["status"] = "failed"
		result["error"] = "no valid approvers found"
		return result, false, ""
	}

	// 6. Add new approvers
	if len(allApprovers) > 0 {
		// Get current approvers
		var currentApprovers []models.User
		if err := tx.Model(&approvalRequest).Association("Approvers").Find(&currentApprovers); err != nil {
			tx.Rollback()
			result["status"] = "failed"
			result["error"] = "failed to fetch current approvers: " + err.Error()
			return result, false, ""
		}

		// Create a map of new approver IDs for quick lookup
		newApproverIDs := make(map[string]struct{})
		for _, approver := range allApprovers {
			newApproverIDs[approver.ID] = struct{}{}
		}

		// Remove only the approvers that exist in both current and new approvers
		for _, current := range currentApprovers {
			if _, exists := newApproverIDs[current.ID]; exists {
				if err := tx.Model(&approvalRequest).Association("Approvers").Delete(&current); err != nil {
					tx.Rollback()
					result["status"] = "failed"
					result["error"] = "failed to remove existing approver: " + err.Error()
					return result, false, ""
				}
			}
		}

		// Add new approvers
		if err := tx.Model(&approvalRequest).Association("Approvers").Append(allApprovers); err != nil {
			tx.Rollback()
			result["status"] = "failed"
			result["error"] = "failed to add approvers: " + err.Error()
			return result, false, ""
		}
	}

	// 7. Update approval request
	updateData := map[string]interface{}{
		"approval_types":     nodeData.ApprovalType,
		"approval_rule":      nodeData.ApprovalRule,
		"status":             "pending",
		"current_level":      1,
		"min_approval_count": nodeData.MinApprovalCount,
		"updated_at":         time.Now(),
		"node_id":            nodeId,
	}

	if err := tx.Model(&models.ApprovalRequest{}).
		Where("id = ?", approvalRequest.ID).
		Updates(updateData).Error; err != nil {
		tx.Rollback()
		result["status"] = "failed"
		result["error"] = "failed to update approval request: " + err.Error()
		return result, false, ""
	}

	// 10. Prepare response
	result["approval_request_id"] = approvalRequest.ID.String()
	result["approval_type"] = nodeData.ApprovalType
	result["approval_rule"] = nodeData.ApprovalRule
	result["approvers_count"] = len(allApprovers)
	result["status"] = "pending"
	result["current_level"] = 1
	result["min_approval_count"] = nodeData.MinApprovalCount
	result["approvers"] = allApprovers

	// commit the transaction
	if err := tx.Commit().Error; err != nil {
		result["status"] = "failed"
		result["error"] = "failed to commit transaction: " + err.Error()
		return result, false, ""
	}

	result["status"] = "pending"
	result["message"] = "waiting for approval"
	outputMap := map[string]interface{}{
		"output": result,
	}
	return outputMap, true, ""
}

func (h *ExecutionHandler) executeTransformNode(nodeData *models.TransformNodeData, inputData map[string]interface{}) (models.NodeExecutionJSON, bool, string) {
	result := models.NodeExecutionJSON{
		"status": "completed",
	}

	if err := nodeData.Validate(); err != nil {
		result["status"] = "failed"
		result["error"] = err.Error()
		return result, false, err.Error()
	}

	rawOutput, ok := extractNestedWildcard(inputData, "result", "output")
	if !ok {
		result["status"] = "failed"
		result["error"] = `"output" field missing in input`
		return result, false, `"output" field missing in input`
	}
	if rawMap, ok := rawOutput.(map[string]interface{}); ok {
		inputData = map[string]interface{}{}
		for k, v := range rawMap {
			inputData[k] = v
		}
	}

	newInput := deepCopy(inputData)

	for _, rule := range nodeData.Keys {
		applyTransform(newInput, rule.CurrentKey, rule.NewKey)
	}

	result["output"] = inputData
	return result, true, ""
}

func applyTransform(root map[string]interface{}, currentPath string, newPath string) {
	currentParts := strings.Split(currentPath, ".")
	newParts := strings.Split(newPath, ".")

	applyRecursive(root, currentParts, newParts)
}

var arrayIndexRegex = regexp.MustCompile(`^([a-zA-Z0-9_]+)\[(\d+|\*)\]$`)

func applyRecursive(current interface{}, currentParts, newParts []string) {
	if len(currentParts) == 0 {
		return
	}

	currKey := currentParts[0]
	if match := arrayIndexRegex.FindStringSubmatch(currKey); len(match) == 3 {
		arrayKey := match[1]
		indexOrWildcard := match[2]

		if m, ok := current.(map[string]interface{}); ok {
			if listRaw, exists := m[arrayKey]; exists {
				if list, ok := listRaw.([]interface{}); ok {
					switch indexOrWildcard {
					case "*":
						for _, item := range list {
							if itemMap, ok := item.(map[string]interface{}); ok {
								applyRecursive(itemMap, currentParts[1:], newParts)
							}
						}
					default:
						idx, err := strconv.Atoi(indexOrWildcard)
						if err == nil && idx >= 0 && idx < len(list) {
							if itemMap, ok := list[idx].(map[string]interface{}); ok {
								applyRecursive(itemMap, currentParts[1:], newParts)
							}
						}
					}
				}
			}
		}
		return
	}

	if len(currentParts) == 1 {
		if m, ok := current.(map[string]interface{}); ok {
			if val, exists := m[currKey]; exists {
				// Handle nested new keys
				target := m
				for i := 0; i < len(newParts)-1; i++ {
					part := newParts[i]
					if next, ok := target[part].(map[string]interface{}); ok {
						target = next
					} else {
						newMap := make(map[string]interface{})
						target[part] = newMap
						target = newMap
					}
				}
				target[newParts[len(newParts)-1]] = val
				delete(m, currKey)
			}
		}
		return
	}

	if m, ok := current.(map[string]interface{}); ok {
		if next, exists := m[currKey]; exists {
			applyRecursive(next, currentParts[1:], newParts)
		}
	}
}
func deepCopy(input map[string]interface{}) map[string]interface{} {
	bytes, _ := json.Marshal(input)
	var copy map[string]interface{}
	json.Unmarshal(bytes, &copy)
	return copy
}
