package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"woflo/models"
	"woflo/webhook_repo"
)

// WebhookHandler handles webhook routes
// Frontend usage: Used to handle incoming webhook requests
// Backend usage: Registers and manages webhook routes
// Database tables: webhooks, workflow_executions, workflow_nodes
// API endpoints: /webhook/:id (POST, GET, etc.)

var (
	// Global maps for webhook state management
	webhookChans    = &sync.Map{} // map[webhookPath]chan string
	pollingSessions = &sync.Map{} // map[webhookPath]bool
)

type WebhookHandler struct {
	db                *gorm.DB
	logger            *slog.Logger
	credentialHandler *CredentialHandler
	executionHandler  *ExecutionHandler
	webhookRepo       *webhook_repo.WebhookRepo
}

// NewWebhookHandler creates a new WebhookHandler
func NewWebhookHandler(db *gorm.DB, executionHandler *ExecutionHandler) *WebhookHandler {
	logger := slog.Default().With("handler", "webhook")
	return &WebhookHandler{
		db:                db,
		logger:            logger,
		credentialHandler: NewCredentialHandler(),
		executionHandler:  executionHandler,
		webhookRepo:       webhook_repo.NewWebhookRepo(db),
	}
}

// StartPolling starts polling for webhook responses for a specific webhook path
func (h *WebhookHandler) StartPolling(webhookPath string) (chan string, error) {
	if webhookPath == "" {
		return nil, fmt.Errorf("webhook path cannot be empty")
	}

	h.logger.Info("Starting webhook polling",
		"path", webhookPath,
		"caller", string(debug.Stack()))

	// Create a new channel for this webhook path
	responseChan := make(chan string, 1)

	// Store the channel and mark as active
	webhookChans.Store(webhookPath, responseChan)
	pollingSessions.Store(webhookPath, true)

	h.logger.Debug("Started polling session",
		"path", webhookPath,
		"activeSessions", h.getAllActivePaths())

	return responseChan, nil
}

// StopPolling stops polling for a specific webhook path and returns true if a session was active
func (h *WebhookHandler) StopPolling(webhookPath string) bool {
	if webhookPath == "" {
		h.logger.Warn("Attempted to stop polling with empty path")
		return false
	}

	wasActive := false
	h.logger.Info("Stopping webhook polling", "path", webhookPath)

	// Clean up the channel
	if ch, ok := webhookChans.Load(webhookPath); ok {
		wasActive = true
		if notifyChan, ok := ch.(chan string); ok {
			close(notifyChan)
		} else {
			h.logger.Error("Invalid channel type during stop", "path", webhookPath)
		}
		webhookChans.Delete(webhookPath)
	}

	// Remove from active sessions
	pollingSessions.Delete(webhookPath)

	h.logger.Debug("Stopped polling session",
		"path", webhookPath,
		"was_active", wasActive,
		"remainingSessions", h.getActiveSessionsCount())

	return wasActive
}

// NotifyPolling notifies all polling clients about a webhook response
func (h *WebhookHandler) NotifyPolling(webhookPath string, body interface{}) {
	h.logger.Info("Notifying polling client", "webhookPath", webhookPath)

	// Convert body to JSON string if it's not nil
	var message string
	if body != nil {
		if jsonData, err := json.Marshal(body); err == nil {
			message = string(jsonData)
		} else {
			h.logger.Error("Failed to marshal webhook body", "error", err, "path", webhookPath)
			message = "{}" // Fallback to empty JSON object
		}
	} else {
		message = "{}" // Default to empty JSON object if body is nil
	}

	// Load the channel for this webhook path
	if ch, ok := webhookChans.Load(webhookPath); ok {
		if notifyChan, ok := ch.(chan string); ok {
			select {
			case notifyChan <- message:
				h.logger.Debug("Successfully sent notification with body", "path", webhookPath)
			default:
				h.logger.Warn("Notification channel blocked or closed", "path", webhookPath)
			}
		} else {
			h.logger.Error("Invalid channel type in webhookChans", "path", webhookPath)
		}
	} else {
		h.logger.Warn("No channel found for webhook path", "path", webhookPath)
	}
}

// authenticateRequest authenticates the incoming webhook request
func (h *WebhookHandler) authenticateRequest(c *fiber.Ctx, data models.WebhookNodeData) error {
	switch data.AuthType {
	case "none":
		return nil

	case "api_key":
		// Get API key from header or query parameter
		apiKey := c.Get("X-API-Key")
		if apiKey == "" {
			apiKey = c.Query("api_key")
		}

		// If we have a credential ID, use it to validate the API key
		if data.CredentialID != "" {
			var credential models.Credential
			if err := h.db.Where("id = ?", data.CredentialID).First(&credential).Error; err != nil {
				return fmt.Errorf("invalid credential: %v", err)
			}

			decrypted, err := h.credentialHandler.decryptSensitiveFields(credential.Type, credential.Config)
			if err != nil {
				return fmt.Errorf("failed to decrypt credential config: %v", err)
			}

			expectedKey, ok := decrypted["api_key"].(string)
			if !ok || apiKey != expectedKey {
				return errors.New("invalid or missing API key")
			}
		} else {
			return errors.New("API key authentication requires a valid credential")
		}

	case "basic", "basic_auth":
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return errors.New("missing authorization header")
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Basic" {
			return errors.New("invalid authorization header format")
		}

		auth, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return errors.New("failed to decode basic auth")
		}

		credentials := strings.SplitN(string(auth), ":", 2)
		if len(credentials) != 2 {
			return errors.New("invalid basic auth format")
		}

		// Get username and password from credentials
		username := credentials[0]
		password := credentials[1]

		if data.CredentialID != "" {
			var credential models.Credential
			if err := h.db.Where("id = ?", data.CredentialID).First(&credential).Error; err != nil {
				return fmt.Errorf("invalid credential: %v", err)
			}

			decrypted, err := h.credentialHandler.decryptSensitiveFields(credential.Type, credential.Config)
			if err != nil {
				return fmt.Errorf("failed to decrypt credential config: %v", err)
			}

			expectedUsername, ok1 := decrypted["username"].(string)
			expectedPassword, ok2 := decrypted["password"].(string)

			if !ok1 || !ok2 || username != expectedUsername || password != expectedPassword {
				return errors.New("invalid username or password")
			}
		} else {
			return errors.New("basic auth authentication requires a valid credential")
		}

	case "jwt", "jwt_auth":
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return errors.New("missing authorization header")
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			return errors.New("invalid authorization header format")
		}

		// Get the JWT token
		tokenString := parts[1]

		if data.CredentialID != "" {
			var credential models.Credential
			if err := h.db.Where("id = ?", data.CredentialID).First(&credential).Error; err != nil {
				return fmt.Errorf("invalid credential: %v", err)
			}

			decrypted, err := h.credentialHandler.decryptSensitiveFields(credential.Type, credential.Config)
			if err != nil {
				return fmt.Errorf("failed to decrypt credential config: %v", err)
			}

			secret, ok := decrypted["secret"].(string)
			if !ok {
				return errors.New("missing JWT secret in credential configuration")
			}

			// Parse and validate the token
			token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
				}
				return []byte(secret), nil
			})

			if err != nil || !token.Valid {
				return errors.New("invalid or expired token")
			}

			// Store the token claims in the context for later use
			if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
				c.Locals("jwt_claims", claims)
			}
		} else {
			return errors.New("JWT authentication requires a valid credential")
		}

	default:
		return fmt.Errorf("unsupported authentication type: %s", data.AuthType)
	}

	return nil
}

// validateWebhook validates the webhook configuration and authentication
// Returns the webhook node and data if valid, otherwise returns an error
func (h *WebhookHandler) validateWebhook(c *fiber.Ctx) (*models.WorkflowNode, *models.WebhookNodeData, error) {
	// Extract webhook path from URL parameters
	webhookPath := c.Params("*")
	if webhookPath == "" {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "Webhook path is required")
	}

	h.logger.Debug("Validating webhook", "request_path", c.Path(), "webhook_path", webhookPath)

	// Find the webhook in the database by path
	webhook, err := h.webhookRepo.GetWebhookByPath(webhookPath)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, fiber.NewError(fiber.StatusNotFound, "Webhook not found")
		}
		return nil, nil, fmt.Errorf("failed to query webhook: %v", err)
	}
	var test string
	if strings.Contains(c.OriginalURL(), "/webhook-test/") {
		test = strings.Replace(c.OriginalURL(), "/webhook-test/", "/webhook/", 1)
	}
	fmt.Println("url", c.OriginalURL(), test)
	if !strings.HasSuffix(webhook.URL, test) {
		return nil, nil, fiber.NewError(fiber.StatusNotFound, "Webhook not found")
	}

	if webhook.Method != c.Method() {
		return nil, nil, fiber.NewError(fiber.StatusMethodNotAllowed, "Method not allowed")
	}

	// Find the webhook node
	var node models.WorkflowNode
	if err := h.db.Preload("Workflow").First(&node, "id = ? AND type = 'webhook'", webhook.NodeID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, fiber.NewError(fiber.StatusNotFound, "Webhook node not found")
		}
		return nil, nil, fmt.Errorf("failed to query webhook node: %v", err)
	}

	jsonData, err := json.Marshal(node.Data)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal node data: %v", err)
	}

	// Parse the webhook data
	var webhookData models.WebhookNodeData
	if err := json.Unmarshal(jsonData, &webhookData); err != nil {
		return nil, nil, fmt.Errorf("invalid webhook data: %v", err)
	}

	// Validate the webhook data
	if err := webhookData.Validate(); err != nil {
		return nil, nil, fmt.Errorf("invalid webhook configuration: %v", err)
	}

	// Check if the workflow is active
	//if node.Workflow.Status != models.WorkflowStatusActive {
	//	return nil, nil, fiber.NewError(fiber.StatusForbidden, "Workflow is not active")
	//}

	// Authenticate the request
	//requestURL := c.OriginalURL()
	//if !strings.HasSuffix(requestURL, webhookData.Path) {
	//	h.logger.Warn("Webhook URL not registered", "request_url", requestURL, "registered_path", webhookData.Path)
	//	return nil, nil, fmt.Errorf("unauthorized webhook URL")
	//}

	// Authenticate the request based on the configured auth type
	if err := h.authenticateRequest(c, webhookData); err != nil {
		h.logger.Error("Webhook authentication failed", "webhook_id", node.ID, "error", err)
		return nil, nil, fmt.Errorf("webhook authentication failed: %v", err)
	}

	return &node, &webhookData, nil
}

// TestWebhook handles webhook test requests
// POST /webhook-test/*
func (h *WebhookHandler) TestWebhook(c *fiber.Ctx) error {
	node, _, err := h.validateWebhook(c)
	if err != nil {
		h.logger.Error("Webhook test validation failed", "error", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	// Get the webhook path from the URL
	webhookPath := c.Params("*")
	if webhookPath == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Webhook path is required",
		})
	}

	h.logger.Info("Webhook received", "path", webhookPath, "method", c.Method(), "node", node.ID)
	// Get the request body
	var body interface{}
	if err := c.BodyParser(&body); err != nil && c.Request().Header.ContentLength() > 0 {
		h.logger.Error("Failed to parse webhook body", "error", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Failed to parse request body",
		})
	}
	//resp := fiber.Map{
	//	"status":  "webhook_received_successfully",
	//	"webhook": node.ID,
	//	"path":    webhookData.Path,
	//	"data":    body,
	//}

	// Check for active polling session
	if _, ok := pollingSessions.Load(webhookPath); !ok {
		h.logger.Warn("No active polling session", "webhookPath", webhookPath, "activeSessions", h.getAllActivePaths())
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "No active polling session for this webhook path",
		})
	}

	// Notify any polling clients using the actual webhook path that was called
	h.logger.Debug("Notifying polling clients", "webhook_path", webhookPath)
	h.NotifyPolling(webhookPath, body)

	return c.JSON(body)
}

// HandleWebhook handles incoming webhook requests and triggers workflow execution
// POST /webhook/*
func (h *WebhookHandler) HandleWebhook(c *fiber.Ctx) error {
	node, webhookData, err := h.validateWebhook(c)
	if err != nil {
		h.logger.Error("Webhook validation failed", "error", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	// Get the webhook path from the URL
	//webhookPath := c.Params("*")
	//if webhookPath == "" {
	//	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
	//		"error": "Webhook path is required",
	//	})
	//}

	//h.logger.Info("Webhook received", "path", webhookPath, "method", c.Method(), "node", node.ID)
	// Get the request body
	var body interface{}
	if err := c.BodyParser(&body); err != nil && c.Request().Header.ContentLength() > 0 {
		h.logger.Error("Failed to parse webhook body", "error", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Failed to parse request body",
		})
	}
	resp := fiber.Map{
		"status":  "completed",
		"webhook": node.ID,
		"path":    webhookData.Path,
		"output":  body,
	}

	if node.Workflow.Status != models.WorkflowStatusActive {
		h.logger.Warn("Workflow is not active", "workflow_id", node.Workflow.ID)
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Workflow is not active",
		})
	} else {
		//if _, ok := pollingSessions.Load(webhookPath); !ok {
		//	h.logger.Warn("No active polling session", "webhookPath", webhookPath, "activeSessions", h.getAllActivePaths())
		//	return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
		//		"error": "No active polling session for this webhook path",
		//	})
		//}
		//// Notify any polling clients using the actual webhook path that was called
		//h.logger.Debug("Notifying polling clients", "webhook_path", webhookPath)
		//h.NotifyPolling(webhookPath, resp)

		go func() {
			//Execute the workflow
			err := h.executionHandler.TriggerWorkflowFromWebhook(node.Workflow.ID, node.ID, resp, node.Workflow.UpdatedBy)
			if err != nil {
				h.logger.Error("Failed to trigger workflow", "error", err)
			}
		}()
		return c.JSON(resp)
	}
}

// RegisterRoutes sets up the webhook routes

// Helper function to get all active webhook paths
func (h *WebhookHandler) getAllActivePaths() []string {
	var paths []string
	pollingSessions.Range(func(key, value interface{}) bool {
		if path, ok := key.(string); ok {
			paths = append(paths, path)
		}
		return true
	})
	return paths
}

// getActiveSessionsCount returns the number of active polling sessions
func (h *WebhookHandler) getActiveSessionsCount() int {
	count := 0
	pollingSessions.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

// StopPollingHandler handles the API request to stop webhook polling for a specific path
// DELETE /webhook/polling/:path
func (h *WebhookHandler) StopPollingHandler(c *fiber.Ctx) error {
	path := c.Params("*")
	if path == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"error":   "Webhook path is required",
		})
	}

	// URL decode the path in case it contains encoded characters
	decodedPath, err := url.PathUnescape(path)
	if err != nil {
		h.logger.Error("Failed to decode path", "path", path, "error", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"error":   "Invalid path encoding",
		})
	}

	wasActive := h.StopPolling(decodedPath)

	return c.JSON(fiber.Map{
		"success":    true,
		"path":       decodedPath,
		"was_active": wasActive,
		"message":    "Webhook polling stopped successfully",
	})
}

func (h *WebhookHandler) RegisterRoutes(app *fiber.App) {
	app.All("/webhook-test/*", h.TestWebhook)          // Test endpoint - only validates webhook config
	app.All("/webhook/*", h.HandleWebhook)             // Production endpoint - triggers workflow execution
	app.Delete("/api/polling/*", h.StopPollingHandler) // Endpoint to stop webhook polling
}
