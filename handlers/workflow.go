package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"log"
	"log/slog"
	"math"
	"os"
	"strings"
	"time"
	"woflo/database"
	"woflo/models"
	"woflo/utils"
	"woflo/webhook_repo"
)

// WorkflowHandler handles workflow-related operations
// Frontend usage: Used in WorkflowManagement, WorkflowCanvas, and workflow designer components
type WorkflowHandler struct {
	db          *gorm.DB
	webhookRepo *webhook_repo.WebhookRepo
	logger      *slog.Logger
}

func NewWorkflowHandler() *WorkflowHandler {
	db := database.GetDB()
	return &WorkflowHandler{
		db:          db,
		webhookRepo: webhook_repo.NewWebhookRepo(db),
		logger:      slog.Default().With("handler", "workflow"),
	}
}

// CreateWorkflowRequest represents workflow creation data
type CreateWorkflowRequest struct {
	Name        string                `json:"name" validate:"required,min=1,max=200"`
	Description string                `json:"description,omitempty"`
	Type        string                `json:"type" validate:"omitempty"`
	Status      models.WorkflowStatus `json:"status" validate:"omitempty,oneof=new draft active inactive running error deleted"`
	Tags        string                `json:"tags,omitempty"`
	//ApprovalTypeID *uuid.UUID            `json:"approval_type_id" gorm:"type:uuid;index"`
}

// UpdateWorkflowRequest represents workflow update data
type UpdateWorkflowRequest struct {
	Name        *string                `json:"name,omitempty" validate:"omitempty,min=1,max=200"`
	Description *string                `json:"description,omitempty"`
	Type        *string                `json:"type,omitempty" validate:"omitempty"`
	Status      *models.WorkflowStatus `json:"status,omitempty" validate:"omitempty,oneof=new draft active inactive running error deleted"`
	Favorite    *bool                  `json:"favorite,omitempty"`
	Tags        *string                `json:"tags,omitempty"`
	//ApprovalTypeID *uuid.UUID             `json:"approval_type_id" gorm:"type:uuid;index"`
}

type WorkflowStatsResp struct {
	WorkflowID    string     `json:"workflow_id"`
	TotalRuns     int64      `json:"total_runs"`
	AvgDurationMs *int64     `json:"avg_duration_ms,omitempty"`
	LastRun       *time.Time `json:"last_run,omitempty"`
	SuccessRate   *float64   `json:"success_rate,omitempty"` // percent, e.g. 94.2
}

// CreateWorkflow creates a new workflow
// POST /api/workflows
func (h *WorkflowHandler) CreateWorkflow(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	var req CreateWorkflowRequest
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

	workflowType := "standard"
	if req.Type != "" {
		workflowType = req.Type
	}
	// Check if a workflow with the same name already exists
	var existingWorkflow models.Workflow
	if err := h.db.Where("name = ?", req.Name).First(&existingWorkflow).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "A workflow with this name already exists",
		})
	} else if err != gorm.ErrRecordNotFound {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check for existing workflow",
		})
	}

	status := models.WorkflowStatusNew
	if req.Status != "" {
		status = req.Status
	}

	workflow := models.Workflow{
		Name:        req.Name,
		Description: &req.Description,
		Type:        workflowType,
		Status:      status,
		Tags:        req.Tags,
		//ApprovalTypeID: req.ApprovalTypeID,
		CreatedBy: userID,
		UpdatedBy: userID,
	}

	if err := h.db.Create(&workflow).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create workflow",
		})
	}

	// Load relationships
	h.db.Preload("Creator").Preload("Updater").First(&workflow, workflow.ID)

	// Create audit log
	targetID := workflow.ID // This is already a UUID
	auditUserID := userID   // Use the string user ID for the audit log

	models.CreateAuditLog(h.db, &auditUserID, "create", "workflow", &targetID,
		map[string]interface{}{"name": workflow.Name},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(201).JSON(workflow)
}

// GetWorkflows returns list of workflows with pagination
// GET /api/workflows
func (h *WorkflowHandler) GetWorkflows(c *fiber.Ctx) error {
	query := h.db.Model(&models.Workflow{}).
		Preload("Creator").
		Preload("Updater").
		Preload("Nodes").
		Preload("Connections")

	var workflows []models.Workflow

	if err := query.Find(&workflows).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflows",
		})
	}
	// fetch executions (only the columns we need)
	var executions []models.WorkflowExecution
	if err := h.db.
		Select("workflow_id, status, duration, created_at").
		Find(&executions).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch executions"})
	}

	// aggregate executions per workflow
	type rawStat struct {
		TotalRuns    int64
		SuccessCount int64
		DurationSum  int64 // sum of durations in ms (if durations stored in ms)
		LastRun      time.Time
	}
	statsMap := make(map[string]*rawStat)

	for _, ex := range executions {
		wid := ex.WorkflowID
		rs, ok := statsMap[wid]
		if !ok {
			rs = &rawStat{}
			statsMap[wid] = rs
		}

		rs.TotalRuns++

		if ex.Duration != nil {
			rs.DurationSum += *ex.Duration
		}

		if rs.LastRun.IsZero() || ex.CreatedAt.After(rs.LastRun) {
			rs.LastRun = ex.CreatedAt
		}

		// treat common success statuses as success — adjust to match your app's statuses
		st := strings.ToLower(strings.TrimSpace(ex.Status))
		if st == "completed" {
			rs.SuccessCount++
		}
	}

	// build response stats in the same order as workflows (one stat per workflow)
	var workflowStats []WorkflowStatsResp
	for _, wf := range workflows {
		rs := statsMap[wf.ID.String()]

		var avgPtr *int64
		var lastPtr *time.Time
		var ratePtr *float64
		var total int64

		if rs != nil && rs.TotalRuns > 0 {
			total = rs.TotalRuns
			avg := rs.DurationSum / rs.TotalRuns // integer ms
			avgPtr = &avg

			last := rs.LastRun
			lastPtr = &last

			rate := (float64(rs.SuccessCount) * 100.0) / float64(rs.TotalRuns)
			// round to 1 decimal like screenshot (e.g. 94.2)
			rate = math.Round(rate*10) / 10
			ratePtr = &rate
		}

		workflowStats = append(workflowStats, WorkflowStatsResp{
			WorkflowID:    wf.ID.String(),
			TotalRuns:     total,
			AvgDurationMs: avgPtr,
			LastRun:       lastPtr,
			SuccessRate:   ratePtr,
		})
	}

	// attach nodes count for UI
	for i := range workflows {
		workflows[i].NodesCount = len(workflows[i].Nodes)
	}

	return c.JSON(fiber.Map{
		"data":  workflows,
		"stats": workflowStats,
	})
}

// GetWorkflow returns a single workflow with full details
// GET /api/workflows/:id
func (h *WorkflowHandler) GetWorkflow(c *fiber.Ctx) error {
	// Get workflow ID from URL
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	// Get workflow with related data
	var workflow models.Workflow
	if err := h.db.Preload("Creator").
		Preload("Updater").
		Preload("Nodes").
		Preload("Connections").
		First(&workflow, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	// Calculate nodes count on the fly
	workflow.NodesCount = len(workflow.Nodes)
	// Fetch executions for this workflow only (only needed fields)
	var executions []models.WorkflowExecution
	if err := h.db.Select("status, duration, created_at").
		Where("workflow_id = ?", workflow.ID).
		Find(&executions).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch executions"})
	}

	// Aggregate stats (same as in GetWorkflows)
	type rawStat struct {
		TotalRuns    int64
		SuccessCount int64
		DurationSum  int64
		LastRun      time.Time
	}
	rs := rawStat{}

	for _, ex := range executions {
		rs.TotalRuns++
		if ex.Duration != nil {
			rs.DurationSum += *ex.Duration
		}
		if rs.LastRun.IsZero() || ex.CreatedAt.After(rs.LastRun) {
			rs.LastRun = ex.CreatedAt
		}
		st := strings.ToLower(strings.TrimSpace(ex.Status))
		if st == "completed" {
			rs.SuccessCount++
		}
	}

	var stats WorkflowStatsResp
	if rs.TotalRuns > 0 {
		avg := rs.DurationSum / rs.TotalRuns
		stats.AvgDurationMs = &avg
		stats.LastRun = utils.TimePtr(rs.LastRun)
		stats.TotalRuns = rs.TotalRuns

		rate := (float64(rs.SuccessCount) * 100.0) / float64(rs.TotalRuns)
		rate = math.Round(rate*10) / 10
		stats.SuccessRate = &rate
	}
	return c.JSON(fiber.Map{
		"data":  workflow,
		"stats": stats,
	})
}

// UpdateWorkflowStatus updates the status of a workflow
// PATCH /api/workflows/:id/status
func (h *WorkflowHandler) UpdateWorkflowStatus(c *fiber.Ctx) error {
	// Get workflow ID from URL
	workflowID := c.Params("id")
	if workflowID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Workflow ID is required",
		})
	}

	// Parse request body
	var req struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate status
	status := models.WorkflowStatus(req.Status)
	if status != models.WorkflowStatusActive && status != models.WorkflowStatusInactive {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid status. Must be 'active' or 'inactive'",
		})
	}

	// Start transaction
	tx := h.db.Begin()
	if tx.Error != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to start transaction",
		})
	}

	// Get the workflow with its nodes
	var workflow models.Workflow
	if err := tx.Preload("Nodes").First(&workflow, "id = ?", workflowID).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	// Update workflow status
	workflow.Status = models.WorkflowStatus(req.Status)
	if err := tx.Save(&workflow).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update workflow status",
		})
	}

	// Handle webhook registration based on status
	if status == models.WorkflowStatusActive {
		// Register webhooks for all webhook nodes
		for _, node := range workflow.Nodes {
			if node.Type == "webhook" {
				nodeDataJSON, _ := json.Marshal(node.Data)
				var webhookData models.WebhookNodeData
				if err := json.Unmarshal(nodeDataJSON, &webhookData); err != nil {
					tx.Rollback()
					return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
						"error": fmt.Sprintf("Failed to parse webhook data for node %s: %v", node.ID, err),
					})
				}
				if err := h.webhookRepo.CreateOrUpdateWebhook(node.ID, workflow.ID, &webhookData); err != nil {
					tx.Rollback()
					return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
						"error": fmt.Sprintf("Failed to register webhook for node %s: %v", node.ID, err),
					})
				}
			}
		}
	} else {
		// Unregister webhooks for all webhook nodes
		for _, node := range workflow.Nodes {
			if node.Type == "webhook" {
				if err := h.webhookRepo.DeleteWebhook(node.ID, workflow.ID); err != nil {
					h.logger.Error("Failed to delete webhook",
						"node_id", node.ID,
						"workflow_id", workflow.ID,
						"error", err,
					)
				}
			}
		}
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}

	return c.JSON(fiber.Map{
		"message": fmt.Sprintf("Workflow %s successfully", req.Status),
	})
}

// UpdateWorkflow updates an existing workflow
// PUT /api/workflows/:id
func (h *WorkflowHandler) UpdateWorkflow(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse user ID to UUID for the database
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	var req UpdateWorkflowRequest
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

	var workflow models.Workflow
	if err := h.db.Where("id = ?", workflowID).First(&workflow).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}
	// Check if name is being updated and if the new name already exists
	if req.Name != nil && *req.Name != workflow.Name {
		var existingWorkflow models.Workflow
		if err := h.db.Where("name = ? AND id != ?", *req.Name, workflowID).First(&existingWorkflow).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "A workflow with this name already exists",
			})
		} else if err != gorm.ErrRecordNotFound {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing workflow",
			})
		}
	}
	updates := make(map[string]interface{})

	if req.Name != nil {
		updates["name"] = *req.Name
	}

	if req.Description != nil {
		updates["description"] = *req.Description
	}

	if req.Type != nil {
		updates["type"] = *req.Type
	}

	if req.Status != nil {
		updates["status"] = *req.Status
	}

	if req.Favorite != nil {
		updates["favorite"] = *req.Favorite
	}

	if req.Tags != nil {
		updates["tags"] = *req.Tags
	}
	updates["updated_by"] = userUUID // Use the parsed UUID for the database

	if err := h.db.Model(&workflow).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update workflow",
		})
	}
	//h.db.First(&workflow, workflowID)

	// Load updated workflow
	h.db.Preload("Nodes").Preload("Creator").Preload("Updater").First(&workflow, workflowID)

	if workflow.Status == models.WorkflowStatusActive {
		for _, node := range workflow.Nodes {
			if node.Type == "scheduler" || node.Type == "schedule" {
				nodeJSON, _ := json.Marshal(node.Data)
				var schedulerData models.SchedulerNodeData
				json.Unmarshal(nodeJSON, &schedulerData)
				ScheduleJob(node.ID.String(), &schedulerData)
			}
		}
	} else {
		for _, node := range workflow.Nodes {
			if node.Type == "scheduler" || node.Type == "schedule" {
				RemoveScheduler(node.ID.String())
			}
		}
	}

	// Create audit log
	auditUserID := userID  // Use the string user ID for the audit log
	targetID := workflowID // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "update", "workflow", &targetID,
		map[string]interface{}{"updates": updates},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(workflow)
}

// DeleteWorkflow deletes a workflow
// DELETE /api/workflows/:id
func (h *WorkflowHandler) DeleteWorkflow(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	var workflow models.Workflow
	if err := h.db.Where("id = ?", workflowID).First(&workflow).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	// Start transaction
	tx := h.db.Begin()

	// Delete connections first
	if err := tx.Where("workflow_id = ?", workflowID).Delete(&models.WorkflowConnection{}).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete workflow connections",
		})
	}

	// Delete nodes
	if err := tx.Where("workflow_id = ?", workflowID).Delete(&models.WorkflowNode{}).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete workflow nodes",
		})
	}

	// Delete workflow
	if err := tx.Delete(&workflow).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete workflow",
		})
	}

	tx.Commit()

	// Create audit log
	auditUserID := userID  // Use the string user ID for the audit log
	targetID := workflowID // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "delete", "workflow", &targetID,
		map[string]interface{}{"name": workflow.Name},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(fiber.Map{
		"message": "Workflow deleted successfully",
	})
}

// GetNode retrieves a single workflow node
// GET /api/workflows/:id/nodes/:nodeId
func (h *WorkflowHandler) GetNode(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	workflowID := c.Params("id")
	nodeID := c.Params("nodeId")

	// Validate workflow exists and user has access
	var workflow models.Workflow
	if err := h.db.Preload("Nodes", "id = ?", nodeID).First(&workflow, "id = ?", workflowID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow or node not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to retrieve workflow",
		})
	}

	if len(workflow.Nodes) == 0 {
		return c.Status(404).JSON(fiber.Map{
			"error": "Node not found",
		})
	}

	// Create audit log
	targetID := workflow.ID
	auditUserID := userID

	models.CreateAuditLog(h.db, &auditUserID, "read", "workflow_node", &targetID,
		map[string]interface{}{"node_id": nodeID},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(workflow.Nodes[0])
}

// CreateNode creates a new node in a workflow
// POST /api/workflows/:id/nodes
// buildCondition builds a single condition with the given field, operator, and value
func buildCondition(field string, operator string, value interface{}) (string, error) {
	// Handle NULL checks first
	if value == nil {
		switch strings.ToUpper(operator) {
		case "IS NULL", "IS NOT NULL":
			return fmt.Sprintf("%s %s", field, operator), nil
		case "=", "IS":
			return fmt.Sprintf("%s IS NULL", field), nil
		case "!=", "<>", "IS NOT":
			return fmt.Sprintf("%s IS NOT NULL", field), nil
		default:
			return "", fmt.Errorf("operator '%s' cannot be used with NULL value", operator)
		}
	}

	// Handle different operators
	switch strings.ToUpper(operator) {
	// Basic comparisons
	case "=", "!=", "<>", "<", "<=", ">", ">=":
		return fmt.Sprintf("%s %s %s", field, operator, formatValue(value)), nil

	// Pattern matching
	case "LIKE", "NOT LIKE", "ILIKE", "NOT ILIKE":
		return fmt.Sprintf("%s %s %s", field, operator, formatValue(value)), nil

	// Set operations
	case "IN", "NOT IN":
		if values, ok := value.([]interface{}); ok && len(values) > 0 {
			formattedValues := make([]string, len(values))
			for i, v := range values {
				formattedValues[i] = formatValue(v)
			}
			return fmt.Sprintf("%s %s (%s)", field, operator, strings.Join(formattedValues, ", ")), nil
		}
		return "", fmt.Errorf("IN/NOT IN operator requires a non-empty array of values")

	// Range
	case "BETWEEN":
		if values, ok := value.([]interface{}); ok && len(values) == 2 {
			return fmt.Sprintf("%s BETWEEN %s AND %s",
				field,
				formatValue(values[0]),
				formatValue(values[1])), nil
		}
		return "", fmt.Errorf("BETWEEN operator requires an array of two values")

	// String operations
	case "STARTS WITH":
		return fmt.Sprintf("%s LIKE '%s%%' ESCAPE '\\'", field, escapeLikeValue(fmt.Sprintf("%v", value))), nil
	case "ENDS WITH":
		return fmt.Sprintf("%s LIKE '%%%s' ESCAPE '\\'", field, escapeLikeValue(fmt.Sprintf("%v", value))), nil
	case "CONTAINS":
		return fmt.Sprintf("%s LIKE '%%%s%%' ESCAPE '\\'", field, escapeLikeValue(fmt.Sprintf("%v", value))), nil

	// Array operations
	case "CONTAINS ANY":
		return fmt.Sprintf("%s && ARRAY[%s]::text[]", field, formatValue(value)), nil
	case "CONTAINS ALL":
		return fmt.Sprintf("%s @> ARRAY[%s]::text[]", field, formatValue(value)), nil
	case "IS CONTAINED BY":
		return fmt.Sprintf("%s <@ ARRAY[%s]::text[]", field, formatValue(value)), nil

	// JSON operations
	case "JSON CONTAINS":
		return fmt.Sprintf("%s::jsonb @> '%s'::jsonb", field, formatValue(value)), nil
	case "JSON HAS KEY":
		return fmt.Sprintf("%s::jsonb ? '%s'", field, value), nil
	case "JSON CONTAINS PATH":
		return fmt.Sprintf("jsonb_path_exists(%s::jsonb, '%s')", field, value), nil

	default:
		return "", fmt.Errorf("unsupported operator: %s", operator)
	}
}

// formatValue formats a value for SQL queries
func formatValue(value interface{}) string {
	if value == nil {
		return "NULL"
	}

	switch v := value.(type) {
	case string:
		// Check if the string is a JSON object or array
		if len(v) > 0 && (v[0] == '{' || v[0] == '[') {
			// It's a JSON string, don't add extra quotes
			return v
		}
		return fmt.Sprintf("'%s'", strings.ReplaceAll(v, "'", "''"))
	case bool:
		if v {
			return "TRUE"
		}
		return "FALSE"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return fmt.Sprintf("%v", v)
	case []interface{}:
		values := make([]string, len(v))
		for i, item := range v {
			values[i] = formatValue(item)
		}
		return strings.Join(values, ", ")
	default:
		// Try to marshal as JSON if it's a map or slice
		if jsonBytes, err := json.Marshal(value); err == nil {
			return string(jsonBytes)
		}
		return fmt.Sprintf("'%v'", value)
	}
}

// escapeLikeValue escapes special characters in LIKE patterns
func escapeLikeValue(value string) string {
	return strings.ReplaceAll(
		strings.ReplaceAll(
			strings.ReplaceAll(value, "\\", "\\\\"),
			"%", "%%",
		),
		"_", "\\_",
	)
}

// buildConditions recursively builds the WHERE clause from conditions
func buildConditions(conditions []interface{}, logicalOp string) (string, error) {
	var result []string

	for _, cond := range conditions {
		if condMap, ok := cond.(map[string]interface{}); ok {
			// Handle nested conditions group
			if group, ok := condMap["group"]; ok {
				groupOp, _ := condMap["logicalOp"].(string)
				if groupOp == "" {
					groupOp = "AND" // Default to AND if not specified
				}

				groupConditions, ok := group.([]interface{})
				if !ok {
					return "", fmt.Errorf("invalid condition group format")
				}

				nestedCond, err := buildConditions(groupConditions, groupOp)
				if err != nil {
					return "", err
				}
				result = append(result, "("+nestedCond+")")
			} else {
				// Handle single condition
				field, _ := condMap["field"].(string)
				operator, _ := condMap["operator"].(string)
				value := condMap["value"]

				if field == "" || operator == "" {
					return "", fmt.Errorf("field and operator are required for conditions")
				}

				condStr, err := buildCondition(field, operator, value)
				if err != nil {
					return "", err
				}
				result = append(result, condStr)
			}
		}
	}

	if len(result) == 0 {
		return "", nil
	}

	return strings.Join(result, " "+logicalOp+" "), nil
}

// buildDatabaseQuery constructs a SQL query from JSONB for database operations
func buildDatabaseQuery(data models.JSONB) (string, error) {
	// Extract operation type (required)
	operation, ok := data["operation"].(string)
	if !ok {
		return "", fmt.Errorf("operation is required")
	}

	// Extract table name (required)
	table, ok := data["table"].(string)
	if !ok || table == "" {
		return "", fmt.Errorf("table name is required")
	}

	var query strings.Builder

	switch strings.ToLower(operation) {
	case "select":
		// Handle SELECT query
		query.WriteString("SELECT ")

		// Handle columns
		if columns, ok := data["columns"].([]interface{}); ok && len(columns) > 0 {
			// Convert interface{} slice to string slice
			colStrs := make([]string, 0, len(columns))
			for _, col := range columns {
				if colStr, ok := col.(string); ok {
					colStrs = append(colStrs, colStr)
				}
			}
			query.WriteString(strings.Join(colStrs, ", "))
		} else {
			query.WriteString("*")
		}

		query.WriteString(" FROM " + table)

		// Handle WHERE clause
		if where, ok := data["where"].(map[string]interface{}); ok && len(where) > 0 {
			// New condition format with operators and groups
			if conditions, ok := where["conditions"].([]interface{}); ok && len(conditions) > 0 {
				logicalOp, _ := where["logicalOp"].(string)
				if logicalOp == "" {
					logicalOp = "AND" // Default to AND if not specified
				}

				// Process conditions to handle JSON values
				processedConditions := make([]interface{}, len(conditions))
				for i, cond := range conditions {
					if condMap, ok := cond.(map[string]interface{}); ok {
						// Create a copy of the condition to avoid modifying the original
						condCopy := make(map[string]interface{})
						for k, v := range condMap {
							condCopy[k] = v
						}
						processedConditions[i] = condCopy
					} else {
						processedConditions[i] = cond
					}
				}

				whereClause, err := buildConditions(processedConditions, logicalOp)
				if err != nil {
					return "", fmt.Errorf("error building WHERE clause: %v", err)
				}

				if whereClause != "" {
					query.WriteString(" WHERE " + whereClause)
				}
			}
		}

		// Handle ORDER BY
		if orderBy, ok := data["orderBy"].(string); ok && orderBy != "" {
			query.WriteString(" ORDER BY " + orderBy)
			if order, ok := data["order"].(string); ok && strings.ToUpper(order) == "DESC" {
				query.WriteString(" DESC")
			} else {
				query.WriteString(" ASC")
			}
		}

		// Handle LIMIT
		if limit, ok := data["limit"].(float64); ok && limit > 0 {
			query.WriteString(fmt.Sprintf(" LIMIT %d", int(limit)))
		}

	case "insert":
		// Handle INSERT query
		if values, ok := data["values"].(map[string]interface{}); ok && len(values) > 0 {
			columns := make([]string, 0, len(values))
			placeholders := make([]string, 0, len(values))
			i := 1

			for col, _ := range values {
				columns = append(columns, col)
				placeholders = append(placeholders, fmt.Sprintf("$%d", i))
				i++
			}

			query.WriteString(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
				table,
				strings.Join(columns, ", "),
				strings.Join(placeholders, ", ")))
		} else {
			return "", fmt.Errorf("values are required for INSERT operation")
		}

	case "update":
		// Handle UPDATE query
		if values, ok := data["values"].(map[string]interface{}); ok && len(values) > 0 {
			query.WriteString("UPDATE " + table + " SET ")

			updates := make([]string, 0, len(values))
			i := 1

			for col, _ := range values {
				updates = append(updates, fmt.Sprintf("%s = $%d", col, i))
				i++
			}

			query.WriteString(strings.Join(updates, ", "))

			// Handle WHERE clause
			if where, ok := data["where"].(map[string]interface{}); ok && len(where) > 0 {
				query.WriteString(" WHERE ")
				conditions := make([]string, 0, len(where))
				for col, _ := range where {
					conditions = append(conditions, fmt.Sprintf("%s = $%d", col, i))
					i++
				}
				query.WriteString(strings.Join(conditions, " AND "))
			} else {
				return "", fmt.Errorf("WHERE clause is required for UPDATE operation")
			}
		} else {
			return "", fmt.Errorf("values are required for UPDATE operation")
		}

	case "delete":
		// Handle DELETE query
		query.WriteString("DELETE FROM " + table)

		// WHERE clause is required for DELETE
		if where, ok := data["where"].(map[string]interface{}); ok && len(where) > 0 {
			query.WriteString(" WHERE ")
			conditions := make([]string, 0, len(where))
			i := 1
			for col, _ := range where {
				conditions = append(conditions, fmt.Sprintf("%s = $%d", col, i))
				i++
			}
			query.WriteString(strings.Join(conditions, " AND "))
		} else {
			return "", fmt.Errorf("WHERE clause is required for DELETE operation")
		}

	default:
		return "", fmt.Errorf("unsupported operation: %s", operation)
	}

	return query.String(), nil
}

func (h *WorkflowHandler) CreateNode(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	// Parse request body
	type CreateNodeRequest struct {
		Type        string       `json:"type" validate:"required,oneof=starter webhook scheduler formsubmission postgres mssql mysql sendemail http approval approver if switch transform filter merge wait log convertfile"`
		Name        string       `json:"name" validate:"required,min=1,max=100"`
		Category    string       `json:"category" validate:"required,oneof=trigger action database logic utility"`
		Description string       `json:"description,omitempty"`
		X           float64      `json:"x" validate:"required"`
		Y           float64      `json:"y" validate:"required"`
		Width       float64      `json:"width" validate:"gt=0"`
		Height      float64      `json:"height" validate:"gt=0"`
		Data        models.JSONB `json:"data,omitempty"`
		InputPorts  models.Ports `json:"input_ports,omitempty"`
		OutputPorts models.Ports `json:"output_ports,omitempty"`
	}

	var req CreateNodeRequest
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

	// Handle database nodes - build SQL query from options
	//if req.Type == "postgres" || req.Type == "mysql" || req.Type == "mssql" {
	//	if req.Data == nil {
	//		return c.Status(400).JSON(fiber.Map{
	//			"error": "Data is required for database nodes",
	//		})
	//	}
	//
	//	// Build the SQL query
	//	query, err := buildDatabaseQuery(req.Data)
	//	if err != nil {
	//		return c.Status(400).JSON(fiber.Map{
	//			"error": "Failed to build database query: " + err.Error(),
	//		})
	//	}
	//
	//	// Add the generated query to the node data
	//	if req.Data == nil {
	//		req.Data = make(models.JSONB)
	//	}
	//	req.Data["query"] = query
	//}

	// Verify workflow exists
	var workflow models.Workflow
	if err := h.db.Where("id = ?", workflowID).First(&workflow).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}
	//check if the node already exists in the workflow
	var existingNode models.WorkflowNode
	if err := h.db.Where("workflow_id = ? AND type = ? AND name = ?", workflowID, req.Type, req.Name).First(&existingNode).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "A node with this name already exists in this workflow",
		})
	} else if err != gorm.ErrRecordNotFound {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check for existing node in workflow",
		})
	}

	// Set default values if not provided
	width := req.Width
	height := req.Height
	//if width <= 0 {
	//	width = 238.0 // Default width
	//}
	//if height <= 0 {
	//	height = 93.0 // Default height
	//}
	req.Data, err = setInitialData(c, req.Type, req.Data)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Failed to set initial data for node type: " + err.Error(),
		})
	}
	node := models.WorkflowNode{
		WorkflowID:  workflowID,
		Type:        req.Type,
		Name:        req.Name,
		Category:    req.Category,
		X:           req.X,
		Y:           req.Y,
		Width:       width,
		Height:      height,
		Data:        req.Data,
		InputPorts:  req.InputPorts,
		OutputPorts: req.OutputPorts,
	}
	//TODO: validate node data
	//if err := validateNodeData(node.Type, node.Data); err != nil {
	//	return c.Status(400).JSON(fiber.Map{
	//		"error":   "Validation failed",
	//		"details": err,
	//	})
	//}

	// Save the node to the database
	if err := h.db.Create(&node).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to create node: %v", err),
		})
	}

	// Handle webhook node if needed
	if node.Type == "webhook" {
		if err := h.handleWebhookNode(&node, false); err != nil {
			// Log the error but don't fail the request
			log.Printf("Failed to create webhook entry: %v", err)
		}
	}

	// Parse user ID to UUID for the database
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}
	updates := map[string]interface{}{
		"updated_by": userUUID,
	}
	if node.Type == "formsubmission" {
		updates["approval_type_id"] = node.Data["approval_type_id"]
	}
	h.db.Model(&workflow).Updates(updates)

	// Create audit log
	auditUserID := userID // Use the string user ID for the audit log
	targetID := node.ID   // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "create", "workflow_node", &targetID,
		map[string]interface{}{"workflow_id": workflowID, "type": req.Type, "name": req.Name},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(201).JSON(node)
}

func setInitialData(c *fiber.Ctx, nodeType string, data models.JSONB) (models.JSONB, error) {
	if nodeType == "webhook" {
		data["path"] = uuid.New().String()
		data["method"] = "GET"
		data["auth_type"] = "none"
		fmt.Println("Hostname", c.Hostname())
		//data["port"] = strings.Split(c.Hostname(), ":")[1]
		//data["url"] = fmt.Sprintf("%s/webhook/%s", c.Protocol()+"://"+c.Hostname(), data["path"])
		//data["url"] = fmt.Sprintf("%s/webhook/%s", c.Protocol()+"://"+os.Getenv("WEBHOOK_URL"), data["path"])
		data["url"] = fmt.Sprintf("%s/webhook/%s", os.Getenv("WEBHOOK_URL"), data["path"])
	}
	return data, nil
}

// validateNodeData validates node data based on node type
func validateNodeData(nodeType string, data models.JSONB) error {
	if data == nil || nodeType != "webhook" {
		log.Println("Node data is nil")
		return nil
	}
	_, err := models.ParseNodeData(nodeType, data)
	return err
}

// handleWebhookNode manages webhook entries in the database
func (h *WorkflowHandler) handleWebhookNode(node *models.WorkflowNode, isDelete bool) error {
	// Only process webhook nodes
	if node.Type != "webhook" {
		return nil
	}

	if isDelete {
		// Delete the webhook entry if it exists
		return h.webhookRepo.DeleteWebhook(node.ID, node.WorkflowID)
	}

	jsonData, err := json.Marshal(node.Data)
	if err != nil {
		return fmt.Errorf("failed to marshal node data: %v", err)
	}

	// For create/update, parse the webhook data
	var webhookData models.WebhookNodeData
	if err := json.Unmarshal(jsonData, &webhookData); err != nil {
		return fmt.Errorf("invalid webhook data: %v", err)
	}

	// Create or update the webhook entry
	return h.webhookRepo.CreateOrUpdateWebhook(node.ID, node.WorkflowID, &webhookData)
}

// UpdateNode updates a workflow node
// PUT /api/workflows/:id/nodes/:nodeId
func (h *WorkflowHandler) UpdateNode(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	// Parse node ID
	nodeID, err := uuid.Parse(c.Params("nodeId"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid node ID",
		})
	}

	type UpdateNodeRequest struct {
		Name        string       `json:"name,omitempty"`
		X           *float64     `json:"x,omitempty"`
		Y           *float64     `json:"y,omitempty"`
		Width       *float64     `json:"width,omitempty"`
		Height      *float64     `json:"height,omitempty"`
		Data        models.JSONB `json:"data,omitempty"`
		InputPorts  models.Ports `json:"input_ports,omitempty"`
		OutputPorts models.Ports `json:"output_ports,omitempty"`
	}

	var req UpdateNodeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	var node models.WorkflowNode
	if err := h.db.Where("id = ? AND workflow_id = ?", nodeID, workflowID).First(&node).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Node not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node",
		})
	}
	// Check if name is being updated and if the new name already exists
	if req.Name != "" {
		var existingNode models.WorkflowNode
		if err := h.db.Where("name = ? AND workflow_id = ? AND id != ?", req.Name, workflowID, nodeID).First(&existingNode).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "A node with the same name already exists",
			})
		}
	}

	// Update node fields if provided
	updates := make(map[string]interface{})

	if req.Name != "" {
		updates["name"] = req.Name
	}

	if req.X != nil {
		updates["x"] = *req.X
	}
	if req.Y != nil {
		updates["y"] = *req.Y
	}

	if req.Width != nil && *req.Width > 0 {
		updates["width"] = *req.Width
	}

	if req.Height != nil && *req.Height > 0 {
		updates["height"] = *req.Height
	}

	if req.Data != nil {
		// TODO: Validate data
		//if err := validateNodeData(node.Type, req.Data); err != nil {
		//	return c.Status(400).JSON(fiber.Map{
		//		"error":   "Invalid node data",
		//		"details": err.Error(),
		//	})
		//}
		if node.Type == "webhook" {
			//req.Data["port"] = strings.Split(c.Hostname(), ":")[1]
			//req.Data["url"] = fmt.Sprintf("%s/webhook/%s", c.Protocol()+"://"+c.Hostname(), req.Data["path"])
			req.Data["url"] = fmt.Sprintf("%s/webhook/%s", os.Getenv("WEBHOOK_URL"), req.Data["path"])
		}
		updates["data"] = req.Data
	}

	if req.InputPorts != nil {
		updates["input_ports"] = req.InputPorts
	}

	if req.OutputPorts != nil {
		updates["output_ports"] = req.OutputPorts
	}

	if err := h.db.Model(&node).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update node",
		})
	}
	h.db.First(&node, nodeID)

	// If this is a webhook node and data was updated, update the webhook entry
	if node.Type == "webhook" && req.Data != nil {
		// Reload the node to get the updated data
		if err := h.db.First(&node, "id = ?", nodeID).Error; err != nil {
			log.Printf("Failed to reload node after update: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to update webhook configuration",
			})
		}

		// Update the webhook entry
		if err := h.handleWebhookNode(&node, false); err != nil {
			log.Printf("Failed to update webhook entry: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to update webhook configuration",
			})
		}
	}

	// Parse user ID to UUID for the database
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Update workflow timestamp
	var workflow models.Workflow
	updatesWorkflow := map[string]interface{}{
		"updated_by": userUUID,
	}
	if node.Type == "formsubmission" {
		updatesWorkflow["approval_type_id"] = node.Data["approval_type_id"]
	}
	h.db.Model(&workflow).Where("id = ?", workflowID).Updates(updatesWorkflow)

	if node.Type == "scheduler" || node.Type == "schedule" {
		if entryID, ok := JobEntries.LoadAndDelete(nodeID); ok {
			// Remove from cron scheduler
			CronScheduler.Remove(entryID.(cron.EntryID))
			// Remove from JobEntries map
			JobEntries.Delete(nodeID)
		}
		if workflow.Status == models.WorkflowStatusActive {
			nodeJSON, _ := json.Marshal(node.Data)
			var schedulerData models.SchedulerNodeData
			json.Unmarshal(nodeJSON, &schedulerData)
			ScheduleJob(node.ID.String(), &schedulerData)
		}
	}

	// Create audit log
	auditUserID := userID // Use the string user ID for the audit log
	targetID := nodeID    // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "update", "workflow_node", &targetID,
		map[string]interface{}{"workflow_id": workflowID, "updates": updates},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(node)
}

// DeleteNode deletes a workflow node
// DELETE /api/workflows/:id/nodes/:nodeId
func (h *WorkflowHandler) DeleteNode(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	// Parse node ID
	nodeID, err := uuid.Parse(c.Params("nodeId"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid node ID",
		})
	}

	// Start a transaction
	tx := h.db.Begin()
	if tx.Error != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to start transaction",
		})
	}

	// Check if workflow exists and user has access
	var workflow models.Workflow
	if err := tx.First(&workflow, "id = ?", workflowID).Error; err != nil {
		tx.Rollback()
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	// First, check if node exists
	var node models.WorkflowNode
	if err := tx.Where("id = ? AND workflow_id = ?", nodeID, workflowID).First(&node).Error; err != nil {
		tx.Rollback()
		if err == gorm.ErrRecordNotFound {
			log.Printf("Node not found: workflow_id=%s, node_id=%s", workflowID, nodeID)
			return c.Status(404).JSON(fiber.Map{
				"error": "Node not found in the specified workflow",
			})
		}
		log.Printf("Error checking node existence: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to verify node existence",
		})
	}

	// If this is a webhook node, delete the associated webhook entry
	if node.Type == "webhook" {
		log.Printf("Deleting webhook entry for node %s", nodeID)
		if err := h.webhookRepo.DeleteWebhook(nodeID, workflowID); err != nil {
			tx.Rollback()
			log.Printf("Failed to delete webhook entry for node %s: %v", nodeID, err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to clean up webhook configuration",
			})
		}
	}
	if node.Type == "scheduler" && workflow.Status == models.WorkflowStatusActive {
		log.Printf("Cannot delete scheduler node %s while workflow is active", nodeID)
		return c.Status(400).JSON(fiber.Map{
			"error": "Cannot delete scheduler node while workflow is active",
		})
	}
	if node.Type == "scheduler" {
		RemoveScheduler(node.ID.String())
	}

	// Get all connections that will be deleted for audit logging
	var connections []models.WorkflowConnection
	if err := tx.Where("workflow_id = ? AND (source_node_id = ? OR target_node_id = ?)",
		workflowID, nodeID, nodeID).Find(&connections).Error; err != nil {
		tx.Rollback()
		log.Printf("Failed to fetch node connections for node %s: %v", nodeID, err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node connections: " + err.Error(),
		})
	}

	// Delete all related connections if any exist
	if len(connections) > 0 {
		if err := tx.Where("workflow_id = ? AND (source_node_id = ? OR target_node_id = ?)",
			workflowID, nodeID, nodeID).Delete(&models.WorkflowConnection{}).Error; err != nil {
			tx.Rollback()
			log.Printf("Failed to delete connections for node %s: %v", nodeID, err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to clean up node connections: " + err.Error(),
			})
		}

		// Log deletion of each connection
		auditUserID := userID
		for _, conn := range connections {
			connID := conn.ID
			models.CreateAuditLog(tx, &auditUserID, "delete", "workflow_connection", &connID,
				map[string]interface{}{
					"workflow_id":     workflowID,
					"source_node_id":  conn.SourceNodeID,
					"target_node_id":  conn.TargetNodeID,
					"source_port":     conn.SourceNodePort,
					"target_port":     conn.TargetNodePort,
					"deleted_by_node": nodeID,
				},
				utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")),
			)
		}
	}

	// Now delete the node
	if err := tx.Delete(&node).Error; err != nil {
		tx.Rollback()
		log.Printf("Failed to delete node %s: %v", nodeID, err)
		return c.Status(500).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to delete node: %v", err),
		})
	}

	log.Printf("Successfully deleted node %s from workflow %s", nodeID, workflowID)

	// Parse user ID to UUID for the database
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Update workflow timestamp
	if err := tx.Model(&models.Workflow{}).Where("id = ?", workflowID).
		Update("updated_by", userUUID).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update workflow timestamp",
		})
	}

	// Create audit log
	auditUserID := userID // Use the string user ID for the audit log
	targetID := nodeID    // This is already a UUID

	models.CreateAuditLog(tx, &auditUserID, "delete", "workflow_node", &targetID,
		map[string]interface{}{"workflow_id": workflowID},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		log.Printf("Failed to commit transaction: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to complete node deletion: " + err.Error(),
		})
	}

	log.Printf("Successfully completed deletion of node %s and its connections", nodeID)

	return c.JSON(fiber.Map{
		"message": "Node deleted successfully",
	})
}

// GetConnections returns all connections for a workflow
// GET /api/workflows/:id/connections
func (h *WorkflowHandler) GetConnections(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	// Check if workflow exists and user has access
	var workflow models.Workflow
	if err := h.db.Preload("Connections").First(&workflow, "id = ?", workflowID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	return c.JSON(workflow.Connections)
}

// GetConnection returns a single workflow connection
// GET /api/workflows/:id/connections/:connectionId
func (h *WorkflowHandler) GetConnection(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse IDs
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	connectionID, err := uuid.Parse(c.Params("connectionId"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	// Check if workflow exists and user has access
	var workflow models.Workflow
	if err := h.db.First(&workflow, "id = ?", workflowID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	// Get the connection
	var connection models.WorkflowConnection
	if err := h.db.Where("id = ? AND workflow_id = ?", connectionID, workflowID).First(&connection).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Connection not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch connection",
		})
	}

	return c.JSON(connection)
}

// CreateConnection creates a connection between workflow nodes
// POST /api/workflows/:id/connections
func (h *WorkflowHandler) CreateConnection(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	type CreateConnectionRequest struct {
		Name           string    `json:"name"`
		SourceNodeID   uuid.UUID `json:"source_node_id" validate:"required"`
		SourceNodePort string    `json:"source_node_port" validate:"required"`
		TargetNodeID   uuid.UUID `json:"target_node_id" validate:"required"`
		TargetNodePort string    `json:"target_node_port" validate:"required"`
	}

	var req CreateConnectionRequest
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

	// Check if connection already exists
	var existingConnection models.WorkflowConnection
	if err := h.db.Where("workflow_id = ? AND source_node_id = ? AND target_node_id = ? AND source_node_port = ? AND target_node_port = ?",
		workflowID, req.SourceNodeID, req.TargetNodeID).First(&existingConnection).Error; err == nil {
		return c.Status(409).JSON(fiber.Map{
			"error": "Connection already exists",
		})
	}

	// Verify nodes exist
	var sourceNode, targetNode models.WorkflowNode
	if err := h.db.Where("id = ? AND workflow_id = ?", req.SourceNodeID, workflowID).First(&sourceNode).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "Source node not found",
		})
	}
	if err := h.db.Where("id = ? AND workflow_id = ?", req.TargetNodeID, workflowID).First(&targetNode).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "Target node not found",
		})
	}

	connection := models.WorkflowConnection{
		Name:           req.Name,
		WorkflowID:     workflowID,
		SourceNodeID:   req.SourceNodeID,
		SourceNodePort: req.SourceNodePort,
		TargetNodeID:   req.TargetNodeID,
		TargetNodePort: req.TargetNodePort,
	}

	if err := h.db.Create(&connection).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create connection",
		})
	}

	// Parse user ID to UUID for the database
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Update workflow timestamp
	var workflow models.Workflow
	h.db.Model(&workflow).Where("id = ?", workflowID).Update("updated_by", userUUID)

	// Create audit log
	auditUserID := userID     // Use the string user ID for the audit log
	targetID := connection.ID // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "create", "workflow_connection", &targetID,
		map[string]interface{}{"workflow_id": workflowID, "source_node_id": req.SourceNodeID, "target_node_id": req.TargetNodeID},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(201).JSON(connection)
}

// UpdateConnection updates an existing workflow connection
// PUT /api/workflows/:id/connections/:connectionId
func (h *WorkflowHandler) UpdateConnection(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse IDs
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	connectionID, err := uuid.Parse(c.Params("connectionId"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	type UpdateConnectionRequest struct {
		Name           *string    `json:"name"`
		SourceNodePort *string    `json:"source_node_port"`
		TargetNodePort *string    `json:"target_node_port"`
		SourceNodeID   *uuid.UUID `json:"source_node_id"`
		TargetNodeID   *uuid.UUID `json:"target_node_id"`
	}

	var req UpdateConnectionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Check if workflow exists
	var workflow models.Workflow
	if err := h.db.First(&workflow, "id = ?", workflowID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Workflow not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch workflow",
		})
	}

	// Get the existing connection
	var connection models.WorkflowConnection
	if err := h.db.Where("id = ? AND workflow_id = ?", connectionID, workflowID).First(&connection).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Connection not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch connection",
		})
	}

	// Update fields if provided
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.SourceNodePort != nil {
		updates["source_node_port"] = *req.SourceNodePort
	}
	if req.TargetNodePort != nil {
		updates["target_node_port"] = *req.TargetNodePort
	}

	// If updating node references, verify the nodes exist and belong to the workflow
	if req.SourceNodeID != nil || req.TargetNodeID != nil {
		// Verify source node if being updated
		if req.SourceNodeID != nil {
			var sourceNode models.WorkflowNode
			if err := h.db.Where("id = ? AND workflow_id = ?", *req.SourceNodeID, workflowID).First(&sourceNode).Error; err != nil {
				return c.Status(404).JSON(fiber.Map{
					"error": "Source node not found in this workflow",
				})
			}
			updates["source_node_id"] = *req.SourceNodeID
		}

		// Verify target node if being updated
		if req.TargetNodeID != nil {
			var targetNode models.WorkflowNode
			if err := h.db.Where("id = ? AND workflow_id = ?", *req.TargetNodeID, workflowID).First(&targetNode).Error; err != nil {
				return c.Status(404).JSON(fiber.Map{
					"error": "Target node not found in this workflow",
				})
			}
			updates["target_node_id"] = *req.TargetNodeID
		}

		// Check if the new connection already exists
		sourceID := connection.SourceNodeID
		targetID := connection.TargetNodeID
		if req.SourceNodeID != nil {
			sourceID = *req.SourceNodeID
		}
		if req.TargetNodeID != nil {
			targetID = *req.TargetNodeID
		}

		var existingConnection models.WorkflowConnection
		if err := h.db.Where("workflow_id = ? AND source_node_id = ? AND target_node_id = ? AND id != ?",
			workflowID, sourceID, targetID, connectionID).First(&existingConnection).Error; err == nil {
			return c.Status(409).JSON(fiber.Map{
				"error": "A connection between these nodes already exists",
			})
		}
	}

	// Update the connection
	if err := h.db.Model(&connection).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update connection",
		})
	}

	// Update workflow timestamp
	h.db.Model(&workflow).Update("updated_by", userID)

	// Create audit log
	targetID := connection.ID
	models.CreateAuditLog(h.db, &userID, "update", "workflow_connection", &targetID,
		updates, utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(connection)
}

// DeleteConnection deletes a workflow connection
// DELETE /api/workflows/:id/connections/:connectionId
func (h *WorkflowHandler) DeleteConnection(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	// Parse workflow ID
	workflowID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid workflow ID",
		})
	}

	// Parse connection ID
	connectionID, err := uuid.Parse(c.Params("connectionId"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid connection ID",
		})
	}

	var connection models.WorkflowConnection
	if err := h.db.Where("id = ? AND workflow_id = ?", connectionID, workflowID).First(&connection).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Connection not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch connection",
		})
	}

	if err := h.db.Delete(&connection).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete connection",
		})
	}

	// Parse user ID to UUID for the database
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Invalid user ID format",
		})
	}

	// Update workflow timestamp
	var workflow models.Workflow
	h.db.Model(&workflow).Where("id = ?", workflowID).Update("updated_by", userUUID)

	// Create audit log
	auditUserID := userID    // Use the string user ID for the audit log
	targetID := connectionID // This is already a UUID

	models.CreateAuditLog(h.db, &auditUserID, "delete", "workflow_connection", &targetID,
		map[string]interface{}{"workflow_id": workflowID},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(fiber.Map{
		"message": "Connection deleted successfully",
	})
}
