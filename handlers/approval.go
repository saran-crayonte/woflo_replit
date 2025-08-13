package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"gorm.io/datatypes"
	"log"
	"log/slog"
	"regexp"
	"slices"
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

// ApprovalHandler handles approval-related operations
// Frontend usage: Used in ApprovalManagement, ApprovalDetail, ApprovalConfiguration, and ApprovalRequestForm components
type ApprovalHandler struct {
	db               *gorm.DB
	logger           *slog.Logger
	executionHandler *ExecutionHandler
}

func NewApprovalHandler(executionHandler *ExecutionHandler) *ApprovalHandler {
	return &ApprovalHandler{
		db:               database.GetDB(),
		logger:           slog.Default(),
		executionHandler: executionHandler,
	}
}

// Approval Type endpoints

// CreateApprovalTypeRequest represents approval type creation data
type CreateApprovalTypeRequest struct {
	Name        string         `json:"name" validate:"required,min=1,max=100"`
	Description string         `json:"description,omitempty"`
	Icon        string         `json:"icon,omitempty"`
	Label       string         `json:"label,omitempty"`
	Color       string         `json:"color,omitempty"`
	Settings    datatypes.JSON `json:"settings,omitempty"`
	IsActive    bool           `json:"is_active"`
}

// UpdateApprovalTypeRequest represents approval type update data
type UpdateApprovalTypeRequest struct {
	Name        string         `json:"name,omitempty" validate:"omitempty,min=1,max=100"`
	Description string         `json:"description,omitempty"`
	Icon        string         `json:"icon,omitempty"`
	Label       string         `json:"label,omitempty"`
	Color       string         `json:"color,omitempty"`
	Settings    datatypes.JSON `json:"settings,omitempty"`
	IsActive    *bool          `json:"is_active,omitempty"`
}

// GetApprovalTypes returns list of approval types
// GET /api/approvals/types
func (h *ApprovalHandler) GetApprovalTypes(c *fiber.Ctx) error {
	query := h.db.Model(&models.ApprovalType{}).
		Preload("Fields", func(db *gorm.DB) *gorm.DB { return db.Order("\"order\" ASC") }).
		Preload("ApprovalLevels").
		Preload("Workflows").
		Preload("ApprovalRequests")
	var approvalTypes []models.ApprovalType
	if err := query.Order("name").Find(&approvalTypes).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval types",
		})
	}

	return c.JSON(approvalTypes)
}

// CreateApprovalType creates a new approval type
// POST /api/approvals/types
func (h *ApprovalHandler) CreateApprovalType(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var req CreateApprovalTypeRequest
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

	var existingType models.ApprovalType
	if err := h.db.Where("name = ?", req.Name).First(&existingType).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "An approval type with this name already exists",
		})
	} else if err != gorm.ErrRecordNotFound {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check for existing approval type",
		})
	}

	approvalType := models.ApprovalType{
		Name:        req.Name,
		Description: req.Description,
		Icon:        req.Icon,
		Label:       req.Label,
		Color:       req.Color,
		Settings:    req.Settings,
		IsActive:    req.IsActive,
	}

	if err := h.db.Create(&approvalType).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create approval type",
		})
	}

	// Create audit log
	auditUserID := userID       // Create a new variable to avoid taking address of function parameter
	targetID := approvalType.ID // Create a new variable to avoid taking address of function parameter
	models.CreateAuditLog(h.db, &auditUserID, "create", "approval_type", &targetID,
		map[string]interface{}{},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(201).JSON(approvalType)
}

// UpdateApprovalType updates an existing approval type
// PUT /api/approvals/types/:id
func (h *ApprovalHandler) UpdateApprovalType(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}
	approvalTypeID := c.Params("id")

	var req UpdateApprovalTypeRequest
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

	var approvalType models.ApprovalType
	if err := h.db.Where("id = ?", approvalTypeID).First(&approvalType).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval type not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval type",
		})
	}

	// Check if name is being updated and if the new name already exists
	if req.Name != "" && req.Name != approvalType.Name {
		var existingType models.ApprovalType
		if err := h.db.Where("name = ? AND id != ?", req.Name, approvalTypeID).First(&existingType).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "An approval type with this name already exists",
			})
		} else if err != gorm.ErrRecordNotFound {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing approval type",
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
	if req.Icon != "" {
		updates["icon"] = req.Icon
	}
	if req.Label != "" {
		updates["label"] = req.Label
	}
	if req.Color != "" {
		updates["color"] = req.Color
	}
	if req.Settings != nil {
		updates["settings"] = req.Settings
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if err := h.db.Model(&approvalType).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update approval type",
		})
	}
	h.db.First(&approvalType, approvalTypeID)

	// Create audit log
	auditUserID := userID                     // Create a new variable to avoid taking address of function parameter
	targetID, _ := uuid.Parse(approvalTypeID) // Create a new variable to avoid taking address of function parameter
	models.CreateAuditLog(h.db, &auditUserID, "update", "approval_type", &targetID,
		map[string]interface{}{
			"name_updated":        req.Name != "",
			"description_updated": req.Description != "",
			"icon_updated":        req.Icon != "",
			"color_updated":       req.Color != "",
			"settings_updated":    req.Settings != nil,
			"status_updated":      req.IsActive != nil,
		},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(approvalType)
}
func (h *ApprovalHandler) GetApprovalType(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}
	approvalTypeID := c.Params("id")
	query := h.db.Model(&models.ApprovalType{}).
		Preload("Fields", func(db *gorm.DB) *gorm.DB { return db.Order("\"order\" ASC") }).
		Preload("ApprovalLevels").
		Preload("Workflows").
		Preload("ApprovalRequests")

	var approvalType models.ApprovalType
	if err := query.Where("id = ?", approvalTypeID).Order("name").First(&approvalType).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval type not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval type",
		})
	}

	return c.JSON(approvalType)
}
func (h *ApprovalHandler) DeleteApprovalType(c *fiber.Ctx) error {
	// Get user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	// Get approval type ID from URL parameters
	approvalTypeID := c.Params("id")
	if approvalTypeID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Approval type ID is required",
		})
	}

	// Start a transaction
	tx := h.db.Begin()
	if tx.Error != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to start database transaction",
		})
	}

	// Check if approval type exists
	var approvalType models.ApprovalType
	if err := tx.First(&approvalType, "id = ?", approvalTypeID).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Approval type not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch approval type",
		})
	}

	// Check for associated approval requests
	var requestCount int64
	if err := tx.Model(&models.ApprovalRequest{}).
		Where("approval_type_id = ?", approvalTypeID).
		Count(&requestCount).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to check associated approval requests",
		})
	}

	if requestCount > 0 {
		tx.Rollback()
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":         "Cannot delete approval type: there are approval requests associated with this type",
			"request_count": requestCount,
		})
	}

	//check for associated workflows
	var workflowCount int64
	if err := tx.Model(&models.Workflow{}).
		Where("approval_type_id = ?", approvalTypeID).
		Count(&workflowCount).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to check associated workflows",
		})
	}

	if workflowCount > 0 {
		tx.Rollback()
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error":          "Cannot delete approval type: there are workflows associated with this type",
			"workflow_count": workflowCount,
		})
	}

	// Delete associated fields first (if any)
	if err := tx.Where("approval_type_id = ?", approvalTypeID).
		Delete(&models.ApprovalField{}).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete associated approval fields",
		})
	}

	// Delete associated levels
	if err := tx.Where("approval_type_id = ?", approvalTypeID).
		Delete(&models.ApprovalLevel{}).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete associated approval levels",
		})
	}

	// Delete the approval type
	if err := tx.Delete(&approvalType).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete approval type: " + err.Error(),
		})
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to complete deletion",
		})
	}

	// Create audit log
	targetID, _ := uuid.Parse(approvalTypeID)
	models.CreateAuditLog(h.db, &userID, "delete", "approval_type", &targetID,
		map[string]interface{}{
			"name": approvalType.Name,
		},
		utils.StringPtr(c.IP()),
		utils.StringPtr(c.Get("User-Agent")),
	)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Approval type deleted successfully",
	})
}
func (h *ApprovalHandler) DuplicateApprovalType(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	// Start a transaction to ensure data consistency
	tx := h.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Get the original approval type
	approvalTypeID := c.Params("id")
	var originalApprovalType models.ApprovalType
	if err := tx.Preload("Fields").Preload("ApprovalLevels").
		First(&originalApprovalType, "id = ?", approvalTypeID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval type not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval type",
		})
	}

	// Generate a unique name for the duplicated approval type
	re := regexp.MustCompile(`^(.+?)(?:\s+\(\d+\))?$`)
	matches := re.FindStringSubmatch(originalApprovalType.Name)
	baseName := matches[1]

	// Find all existing copies with this base name
	var existingCopies []models.ApprovalType
	if err := tx.Model(&models.ApprovalType{}).
		Where("name LIKE ?", baseName+"%").Find(&existingCopies).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check existing approval types",
		})
	}

	// Find the highest number in use
	maxNum := 0
	numRe := regexp.MustCompile(`\((\d+)\)\s*$`)
	for _, at := range existingCopies {
		name := at.Name
		if name == baseName {
			if maxNum < 1 {
				maxNum = 1
			}
			continue
		}

		// Check for pattern "Name (number)"
		matches := numRe.FindStringSubmatch(name)
		if len(matches) > 1 {
			num, _ := strconv.Atoi(matches[1])
			if num > maxNum {
				maxNum = num
			}
		}
	}

	// Generate the new name
	var newName string
	if maxNum == 0 {
		newName = fmt.Sprintf("%s (1)", baseName)
	} else {
		newName = fmt.Sprintf("%s (%d)", baseName, maxNum+1)
	}

	// First, create the new approval type without fields and levels
	newApprovalType := models.ApprovalType{
		Name:        newName,
		Description: originalApprovalType.Description,
		Label:       originalApprovalType.Label,
		Icon:        originalApprovalType.Icon,
		Color:       originalApprovalType.Color,
		Settings:    originalApprovalType.Settings,
		IsActive:    originalApprovalType.IsActive,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	// Create the approval type first
	if err := tx.Create(&newApprovalType).Error; err != nil {
		tx.Rollback()
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create approval type: " + err.Error(),
		})
	}

	// Duplicate fields
	if len(originalApprovalType.Fields) > 0 {
		newFields := make([]models.ApprovalField, 0, len(originalApprovalType.Fields))

		for _, field := range originalApprovalType.Fields {
			newField := models.ApprovalField{
				ApprovalTypeID: newApprovalType.ID,
				Name:           field.Name,
				Type:           field.Type,
				Required:       field.Required,
				Label:          field.Label,
				Placeholder:    field.Placeholder,
				FileType:       field.FileType,
				AmountType:     field.AmountType,
				TableData:      field.TableData,
				MultiFile:      field.MultiFile,
				Options:        field.Options,
				Validation:     field.Validation,
				Order:          field.Order,
				CreatedAt:      time.Now(),
				UpdatedAt:      time.Now(),
			}
			newFields = append(newFields, newField)
		}

		// Create all fields in a batch
		if len(newFields) > 0 {
			if err := tx.Create(&newFields).Error; err != nil {
				tx.Rollback()
				return c.Status(500).JSON(fiber.Map{
					"error": "Failed to create approval fields: " + err.Error(),
				})
			}
		}
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to complete duplication",
		})
	}

	// Reload the new approval type with all its relationships
	var result models.ApprovalType
	if err := h.db.Preload("Fields").Preload("ApprovalLevels").
		First(&result, "id = ?", newApprovalType.ID).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch created approval type",
		})
	}

	return c.Status(201).JSON(result)
}

// Approval Field endpoints

// CreateApprovalFieldRequest represents approval field creation data
type CreateApprovalFieldRequest struct {
	ApprovalTypeID    uuid.UUID                  `json:"approval_type_id" validate:"required"`
	Name              string                     `json:"name" validate:"required"`
	Type              string                     `json:"type" validate:"required,oneof=text textarea number date select file checkbox radio table amount"`
	AmountType        string                     `json:"amount_type,omitempty"`
	Required          bool                       `json:"required"`
	FileType          string                     `json:"file_type,omitempty"`
	TableData         datatypes.JSON             `json:"table_data,omitempty"`
	MultiFile         bool                       `json:"multi_file,omitempty"`
	Options           pq.StringArray             `json:"options,omitempty" gorm:"type:text[]"`
	DisplayField      bool                       `json:"display_field"`
	DefaultFieldValue string                     `json:"default_value"`
	DisableField      bool                       `json:"disable_field"`
	Validation        models.FieldValidationJSON `json:"validation,omitempty"`
	Order             int                        `json:"order"`
	Label             string                     `json:"label,omitempty"`
	Placeholder       string                     `json:"placeholder,omitempty"`
}

type UpdateApprovalFieldRequest struct {
	ApprovalFieldID   uuid.UUID                   `json:"approval_field_id,omitempty" `
	Name              *string                     `json:"name,omitempty"`
	Type              string                      `json:"type" validate:"required,oneof=text textarea number date select file checkbox radio table amount"`
	AmountType        string                      `json:"amount_type,omitempty"`
	Required          *bool                       `json:"required,omitempty"`
	FileType          *string                     `json:"file_type,omitempty"`
	MultiFile         *bool                       `json:"multi_file,omitempty"`
	TableData         *datatypes.JSON             `json:"table_data,omitempty"`
	Options           *pq.StringArray             `json:"options,omitempty" gorm:"type:text[]"`
	DisplayField      bool                        `json:"display_field"`
	DefaultFieldValue string                      `json:"default_value"`
	DisableField      bool                        `json:"disable_field"`
	Validation        *models.FieldValidationJSON `json:"validation,omitempty"`
	Order             *int                        `json:"order,omitempty"`
	Label             *string                     `json:"label,omitempty"`
	Placeholder       *string                     `json:"placeholder,omitempty"`
}

// CreateApprovalField creates a new approval field
// POST /api/approvals/fields
func (h *ApprovalHandler) CreateApprovalField(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var req CreateApprovalFieldRequest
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

	// Verify approval type exists
	var approvalType models.ApprovalType
	if err := h.db.Where("id = ?", req.ApprovalTypeID).First(&approvalType).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{
			"error": "Approval type not found",
		})
	}

	var existingType models.ApprovalField
	if err := h.db.Where("name = ? AND approval_type_id = ?", req.Name, req.ApprovalTypeID).First(&existingType).Error; err == nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Approval field already exists in this approval type",
		})
	} else if err != gorm.ErrRecordNotFound {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to check for existing approval field",
		})
	}

	field := models.ApprovalField{
		ApprovalTypeID:    req.ApprovalTypeID,
		Name:              req.Name,
		Type:              req.Type,
		Required:          req.Required,
		Validation:        req.Validation,
		Order:             req.Order,
		DefaultFieldValue: req.DefaultFieldValue,
		DisableField:      req.DisableField,
		DisplayField:      req.DisplayField,
		Label:             req.Label,
		Placeholder:       req.Placeholder,
	}

	//check if the file type is empty
	if req.Type == "file" {
		// Disallow invalid delimiters and patterns
		if strings.Contains(req.FileType, ",") || strings.Contains(req.FileType, ".") && !strings.HasPrefix(req.FileType, ".") {
			return c.Status(400).JSON(fiber.Map{
				"error": "File types must be separated using '|' and each type must start with '.' (e.g., .pdf|.png)",
			})
		}

		fileTypes := strings.Split(req.FileType, "|")
		if len(fileTypes) == 0 {
			return c.Status(400).JSON(fiber.Map{
				"error": "File Type is required",
			})
		}

		for _, ft := range fileTypes {
			ft = strings.TrimSpace(ft)
			if ft == "" {
				return c.Status(400).JSON(fiber.Map{
					"error": "File type cannot be empty",
				})
			}
			if !strings.HasPrefix(ft, ".") || strings.Contains(ft[1:], ".") {
				return c.Status(400).JSON(fiber.Map{
					"error": "Each file type must start with '.' and contain only one dot (e.g., .pdf)",
				})
			}
		}
		field.FileType = req.FileType
		field.MultiFile = req.MultiFile
	}

	field.Options = req.Options
	//check if the options are present for other types
	if req.Type != "select" && req.Type != "checkbox" && req.Type != "radio" && req.Type != "table" && req.Type != "amount" {
		if len(req.Options) > 0 {
			req.Options = nil
		}
		field.Options = req.Options
	}

	if req.Type == "table" {
		if req.TableData == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "Table Data is required",
			})
		}
		var data map[string]interface{}
		if err := json.Unmarshal(req.TableData, &data); err != nil {
			return fmt.Errorf("failed to unmarshal table data: %v", err)
		}

		// Access top-level fields
		maxRows, _ := data["max_rows"].(float64) // JSON numbers become float64 in Go
		minRows, _ := data["min_rows"].(float64)

		columnData, ok := data["columnData"].([]interface{})
		if !ok {
			return fmt.Errorf("columnData is not an array or doesn't exist")
		}

		// Get the length of columnData array
		columnCount := len(columnData)

		if columnCount < int(minRows) || columnCount > int(maxRows) {
			return c.Status(400).JSON(fiber.Map{
				"error": fmt.Sprintf("Table data must have between %v and %v columns", minRows, maxRows),
			})
		}
		field.TableData = req.TableData
	}

	if req.Type == "amount" {
		if req.AmountType == "" {
			return c.Status(400).JSON(fiber.Map{
				"error": "Amount Type is required",
			})
		}
		field.AmountType = req.AmountType
	}

	if err := h.db.Create(&field).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to create approval field",
		})
	}

	// Create audit log
	models.CreateAuditLog(h.db, &userID, "create", "approval_field", &field.ID,
		map[string]interface{}{"approval_type_id": req.ApprovalTypeID, "name": req.Name, "type": req.Type},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(201).JSON(field)
}

// GetApprovalFields returns list of approval fields
// GET /api/approvals/fields
func (h *ApprovalHandler) GetApprovalFields(c *fiber.Ctx) error {
	approvalTypeID := c.Query("approval_type_id")
	var fields []models.ApprovalField
	query := h.db.Order("\"order\" ASC")

	if approvalTypeID != "" {
		query = query.Where("approval_type_id = ?", approvalTypeID)
	}

	if err := query.Find(&fields).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval fields",
		})
	}

	return c.JSON(fields)
}

// GetApprovalFieldsByTypeID returns approval fields for a specific approval type
// GET /api/approvals/types/:id/fields
func (h *ApprovalHandler) GetApprovalFieldsByTypeID(c *fiber.Ctx) error {
	approvalTypeID := c.Params("id")
	if approvalTypeID == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Approval type ID is required",
		})
	}

	// Validate UUID format
	if _, err := uuid.Parse(approvalTypeID); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid approval type ID format",
		})
	}

	var fields []models.ApprovalField
	if err := h.db.Where("approval_type_id = ?", approvalTypeID).
		Order("\"order\" ASC").
		Find(&fields).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval fields",
		})
	}

	return c.JSON(fields)
}

// GetApprovalField returns a single approval field
// GET /api/approvals/fields/:id
func (h *ApprovalHandler) GetApprovalField(c *fiber.Ctx) error {
	fieldID := c.Params("id")

	var field models.ApprovalField
	if err := h.db.Preload("ApprovalType").First(&field, "id = ?", fieldID).Order("\"order\" ASC").Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval field not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval field",
		})
	}

	return c.JSON(field)
}

// UpdateApprovalField updates an existing approval field
// PUT /api/approvals/fields/:id
func (h *ApprovalHandler) UpdateApprovalField(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	fieldID := c.Params("id")

	var req UpdateApprovalFieldRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Validate the request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	// Find the existing field
	var field models.ApprovalField
	if err := h.db.First(&field, "id = ?", fieldID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval field not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval field",
		})
	}

	// Update fields
	updates := make(map[string]interface{})

	if req.Type != "" {
		updates["type"] = req.Type
	}
	if req.Required != nil {
		updates["required"] = *req.Required
	}

	if req.Validation != nil {
		updates["validation"] = req.Validation
	}
	if req.Order != nil {
		updates["order"] = *req.Order
	}
	if *req.Label != "" {
		updates["label"] = req.Label
	}
	if *req.Placeholder != "" {
		updates["placeholder"] = req.Placeholder
	}

	if req.DefaultFieldValue != "" {
		updates["default_value"] = req.DefaultFieldValue
	}
	updates["disable_field"] = req.DisableField
	updates["display_field"] = req.DisplayField

	var existingType models.ApprovalField
	if *req.Name != "" && *req.Name != field.Name {
		if err := h.db.Where("name = ? AND approval_type_id = ?", req.Name, field.ApprovalTypeID).First(&existingType).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "Approval field already exists in this approval type",
			})
		} else if err != gorm.ErrRecordNotFound {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to check for existing approval field",
			})
		}
		updates["name"] = req.Name
	}
	if req.Type == "file" {
		// Disallow invalid delimiters and patterns
		if strings.Contains(*req.FileType, ",") || strings.Contains(*req.FileType, ".") && !strings.HasPrefix(*req.FileType, ".") {
			return c.Status(400).JSON(fiber.Map{
				"error": "File types must be separated using '|' and each type must start with '.' (e.g., .pdf|.png)",
			})
		}

		fileTypes := strings.Split(*req.FileType, "|")
		if len(fileTypes) == 0 {
			return c.Status(400).JSON(fiber.Map{
				"error": "File Type is required",
			})
		}

		for _, ft := range fileTypes {
			ft = strings.TrimSpace(ft)
			if ft == "" {
				return c.Status(400).JSON(fiber.Map{
					"error": "File type cannot be empty",
				})
			}
			if !strings.HasPrefix(ft, ".") || strings.Contains(ft[1:], ".") {
				return c.Status(400).JSON(fiber.Map{
					"error": "Each file type must start with '.' and contain only one dot (e.g., .pdf)",
				})
			}
		}
		updates["file_type"] = req.FileType
		updates["multi_file"] = req.MultiFile
	}
	updates["options"] = req.Options
	//check if the options are present for other types
	if req.Type != "select" && req.Type != "checkbox" && req.Type != "radio" && req.Type != "table" && req.Type != "amount" {
		if len(*req.Options) > 0 {
			req.Options = nil
		}
		updates["options"] = req.Options
	}

	if req.Type == "table" {
		if req.TableData == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "Table Data is required",
			})
		}
		var data map[string]interface{}
		if err := json.Unmarshal(*req.TableData, &data); err != nil {
			return fmt.Errorf("failed to unmarshal table data: %v", err)
		}

		// Access top-level fields
		maxRows, _ := data["max_rows"].(float64) // JSON numbers become float64 in Go
		minRows, _ := data["min_rows"].(float64)

		columnData, ok := data["columnData"].([]interface{})
		if !ok {
			return fmt.Errorf("columnData is not an array or doesn't exist")
		}

		// Get the length of columnData array
		columnCount := len(columnData)

		if columnCount < int(minRows) || columnCount > int(maxRows) {
			return c.Status(400).JSON(fiber.Map{
				"error": fmt.Sprintf("Table data must have between %v and %v columns", minRows, maxRows),
			})
		}
		updates["table_data"] = req.TableData
	}

	if req.Type == "amount" {
		if req.AmountType == "" {
			return c.Status(400).JSON(fiber.Map{
				"error": "Amount Type is required",
			})
		}
		updates["amount_type"] = req.AmountType
	}

	if err := h.db.Model(&field).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update approval field",
		})
	}

	// Create audit log
	auditUserID := userID
	targetID, _ := uuid.Parse(fieldID)
	models.CreateAuditLog(h.db, &auditUserID, "update", "approval_field", &targetID,
		updates,
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(field)
}

func (h *ApprovalHandler) UpdateApprovalFieldsOrder(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var reqs []struct {
		ApprovalFieldID string `json:"approval_field_id"`
		Order           int    `json:"order"`
	}

	if err := c.BodyParser(&reqs); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	for _, v := range reqs {
		if err := utils.ValidateStruct(v); err != nil {
			return c.Status(400).JSON(fiber.Map{
				"error":   "Validation failed",
				"details": err,
			})
		}

		// Find the existing field
		var field models.ApprovalField
		if err := h.db.First(&field, "id = ?", v.ApprovalFieldID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(404).JSON(fiber.Map{
					"error": "Approval field not found",
				})
			}
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to fetch approval field",
			})
		}

		// Update fields
		updates := make(map[string]interface{})
		updates["order"] = v.Order
		if err := h.db.Model(&field).Updates(updates).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to update approval field",
			})
		}

		// Create audit log
		auditUserID := userID
		targetID, _ := uuid.Parse(field.ID.String())
		models.CreateAuditLog(h.db, &auditUserID, "update", "approval_field", &targetID,
			updates,
			utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))
	}
	return c.JSON(reqs)
}

// DeleteApprovalField deletes an approval field
// DELETE /api/approvals/fields/:id
func (h *ApprovalHandler) DeleteApprovalField(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	fieldID := c.Params("id")

	// Check if the field exists
	var field models.ApprovalField
	if err := h.db.First(&field, "id = ?", fieldID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval field not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval field",
		})
	}

	// Soft delete the field
	if err := h.db.Delete(&field).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete approval field",
		})
	}

	// Create audit log
	auditUserID := userID
	targetID, _ := uuid.Parse(fieldID)
	models.CreateAuditLog(h.db, &auditUserID, "delete", "approval_field", &targetID,
		map[string]interface{}{"approval_type_id": field.ApprovalTypeID, "name": field.Name},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(200).JSON(fiber.Map{
		"message": "Approval field deleted successfully",
	})
}

// Approval Level endpoints
// CreateApprovalLevelRequest represents approval level creation data
type CreateApprovalLevelRequest struct {
	ApprovalTypeID uuid.UUID `json:"approval_type_id" validate:"required"`
	Name           string    `json:"name,omitempty" validate:"required"`
	Level          int       `json:"level" validate:"required,min=0"`
	ApproverType   string    `json:"approver_type" validate:"required,oneof=role user department-manager multi-user"`
	ApproverValue  string    `json:"approver_value" validate:"required"`
	Required       bool      `json:"required,omitempty"`
}

// UpdateApprovalLevelRequest represents approval level update data
type UpdateApprovalLevelRequest struct {
	Name          *string `json:"name,omitempty"`
	Level         *int    `json:"level,omitempty" validate:"omitempty,min=0"`
	ApproverType  string  `json:"approver_type,omitempty" validate:"omitempty,oneof=role user department-manager multi-user"`
	ApproverValue string  `json:"approver_value,omitempty"`
	Required      *bool   `json:"required,omitempty"`
}

// GetApprovalLevels returns list of approval levels
// GET /api/approvals/levels
func (h *ApprovalHandler) GetApprovalLevels(c *fiber.Ctx) error {
	query := h.db.Model(&models.ApprovalLevel{})

	var levels []models.ApprovalLevel
	if err := query.Order("\"order\"").Find(&levels).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval levels",
		})
	}

	return c.JSON(levels)
}

// GetApprovalLevel returns a single approval level
// GET /api/approvals/levels/:id
func (h *ApprovalHandler) GetApprovalLevel(c *fiber.Ctx) error {
	levelID := c.Params("id")

	var level models.ApprovalLevel
	if err := h.db.Preload("ApprovalType").First(&level, "id = ?", levelID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval level not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval level",
		})
	}

	return c.JSON(level)
}

// CreateApprovalLevel creates a new approval level
func (h *ApprovalHandler) CreateApprovalLevel(c *fiber.Ctx) error {
	// Get user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	// Parse request
	var req CreateApprovalLevelRequest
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

	// Call the reusable function
	level, err := CreateApprovalLevel(h.db, req)

	// Handle response
	if err != nil {
		statusCode := 500
		errorMsg := err.Error()

		// Map specific errors to appropriate status codes
		if strings.Contains(errorMsg, "not found") {
			statusCode = 404
		} else if strings.Contains(errorMsg, "already exists") {
			statusCode = 400
		}

		return c.Status(statusCode).JSON(fiber.Map{
			"error": errorMsg,
		})
	}

	// Create audit log
	targetID := level.ID
	models.CreateAuditLog(h.db, &userID, "create", "approval_level", &targetID,
		map[string]interface{}{
			"approval_type_id": level.ApprovalTypeID,
			"name":             level.Name,
			"approver_type":    level.ApproverType,
		},
		utils.StringPtr(c.IP()),
		utils.StringPtr(c.Get("User-Agent")),
	)

	return c.Status(201).JSON(level)
}

// CreateApprovalLevel creates a new approval level
func CreateApprovalLevel(db *gorm.DB, req CreateApprovalLevelRequest) (*models.ApprovalLevel, error) {
	// Validate required fields
	if req.ApprovalTypeID.String() == "" || req.Name == "" || req.ApproverType == "" {
		return nil, fmt.Errorf("missing required fields")
	}

	// Check if approval type exists
	var approvalType models.ApprovalType
	if err := db.First(&approvalType, "id = ?", req.ApprovalTypeID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("approval type not found")
		}
		return nil, fmt.Errorf("failed to verify approval type: %v", err)
	}

	// Check if approval level already exists
	var existingLevel models.ApprovalLevel
	if err := db.Where("approval_type_id = ? AND name = ?", req.ApprovalTypeID, req.Name).
		First(&existingLevel).Error; err == nil {
		return nil, fmt.Errorf("approval level already exists in this approval type")
	}

	// Validate approver value
	if req.ApproverValue != "" {
		switch req.ApproverType {
		case "role":
			var role models.Role
			if err := db.First(&role, "id = ?", req.ApproverValue).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return nil, fmt.Errorf("role not found")
				}
				return nil, fmt.Errorf("failed to verify role: %v", err)
			}
		case "department":
			var department models.Department
			if err := db.First(&department, "id = ?", req.ApproverValue).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return nil, fmt.Errorf("department not found")
				}
				return nil, fmt.Errorf("failed to verify department: %v", err)
			}
		case "user":
			var user models.User
			if err := db.First(&user, "id = ?", req.ApproverValue).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return nil, fmt.Errorf("user not found")
				}
				return nil, fmt.Errorf("failed to verify user: %v", err)
			}
		default:
			return nil, fmt.Errorf("invalid approver type: %s", req.ApproverType)
		}
	}

	// Create the approval level
	level := models.ApprovalLevel{
		ApprovalTypeID: req.ApprovalTypeID,
		Name:           req.Name,
		Level:          req.Level,
		ApproverType:   req.ApproverType,
		ApproverValue:  req.ApproverValue,
		Required:       req.Required,
	}

	if err := db.Create(&level).Error; err != nil {
		return nil, fmt.Errorf("failed to create approval level: %v", err)
	}
	return &level, nil
}

// POST /api/approvals/levels
//func (h *ApprovalHandler) CreateApprovalLevel(c *fiber.Ctx) error {
//	userID, ok := c.Locals("userID").(string)
//	if !ok || userID == "" {
//		return c.Status(401).JSON(fiber.Map{
//			"error": "Unauthorized - Missing or invalid user ID",
//		})
//	}
//
//	var req CreateApprovalLevelRequest
//	if err := c.BodyParser(&req); err != nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "Invalid request body",
//		})
//	}
//
//	if err := utils.ValidateStruct(req); err != nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error":   "Validation failed",
//			"details": err,
//		})
//	}
//
//	// Check if approval type exists
//	var approvalType models.ApprovalType
//	if err := h.db.First(&approvalType, "id = ?", req.ApprovalTypeID).Error; err != nil {
//		if err == gorm.ErrRecordNotFound {
//			return c.Status(404).JSON(fiber.Map{
//				"error": "Approval type not found",
//			})
//		}
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to verify approval type",
//		})
//	}
//	//Check if approv already exists
//	var existingLevel models.ApprovalLevel
//	if err := h.db.Where("approval_type_id = ? AND name = ?", req.ApprovalTypeID, req.Name).First(&existingLevel).Error; err == nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "approval level already exists in this approval type",
//		})
//	}
//
//	//check if approver exists
//	if req.ApproverValue != "" {
//		if req.ApproverType == "role" {
//			var role models.Role
//			if err := h.db.First(&role, "id = ?", req.ApproverValue).Error; err != nil {
//				if err == gorm.ErrRecordNotFound {
//					return c.Status(404).JSON(fiber.Map{
//						"error": "Role not found",
//					})
//				}
//				return c.Status(500).JSON(fiber.Map{
//					"error": "Failed to verify role",
//				})
//			}
//		} else if req.ApproverType == "department" {
//			var department models.Department
//			if err := h.db.First(&department, "id = ?", req.ApproverValue).Error; err != nil {
//				if err == gorm.ErrRecordNotFound {
//					return c.Status(404).JSON(fiber.Map{
//						"error": "Department not found",
//					})
//				}
//				return c.Status(500).JSON(fiber.Map{
//					"error": "Failed to verify department",
//				})
//			}
//		} else if req.ApproverType == "user" {
//			var user models.User
//			if err := h.db.First(&user, "id = ?", req.ApproverValue).Error; err != nil {
//				if err == gorm.ErrRecordNotFound {
//					return c.Status(404).JSON(fiber.Map{
//						"error": "User not found",
//					})
//				}
//				return c.Status(500).JSON(fiber.Map{
//					"error": "Failed to verify user",
//				})
//			}
//		}
//	}
//
//	level := models.ApprovalLevel{
//		ApprovalTypeID: req.ApprovalTypeID,
//		Name:           req.Name,
//		Level:          req.Level,
//		ApproverType:   req.ApproverType,
//		ApproverValue:  req.ApproverValue,
//		Required:       req.Required,
//	}
//
//	if err := h.db.Create(&level).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to create approval level",
//		})
//	}
//
//	// Create audit log
//	auditUserID := userID
//	targetID := level.ID
//	models.CreateAuditLog(h.db, &auditUserID, "create", "approval_level", &targetID,
//		map[string]interface{}{
//			"approval_type_id": level.ApprovalTypeID,
//			"name":             level.Name,
//			"approver_type":    level.ApproverType,
//		},
//		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))
//
//	return c.Status(201).JSON(level)
//}

// UpdateApprovalLevel updates an existing approval level
// PUT /api/approvals/levels/:id
func (h *ApprovalHandler) UpdateApprovalLevel(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	levelID := c.Params("id")

	var req UpdateApprovalLevelRequest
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

	// Find the existing level
	var level models.ApprovalLevel
	if err := h.db.First(&level, "id = ?", levelID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval level not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval level",
		})
	}

	//Check if approval level already exists
	var existingLevel models.ApprovalLevel
	if req.Name != nil && *req.Name != level.Name {
		if err := h.db.Where("approval_type_id = ? AND name = ?", level.ApprovalTypeID, req.Name).First(&existingLevel).Error; err == nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "approval level already exists in this approval type",
			})
		}
	}

	//check if approver exists
	if req.ApproverValue != "" {
		if req.ApproverType == "role" {
			var role models.Role
			if err := h.db.First(&role, "id = ?", req.ApproverValue).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return c.Status(404).JSON(fiber.Map{
						"error": "Role not found",
					})
				}
				return c.Status(500).JSON(fiber.Map{
					"error": "Failed to verify role",
				})
			}
		} else if req.ApproverType == "department" {
			var department models.Department
			if err := h.db.First(&department, "id = ?", req.ApproverValue).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return c.Status(404).JSON(fiber.Map{
						"error": "Department not found",
					})
				}
				return c.Status(500).JSON(fiber.Map{
					"error": "Failed to verify department",
				})
			}
		} else if req.ApproverType == "user" {
			var user models.User
			if err := h.db.First(&user, "id = ?", req.ApproverValue).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return c.Status(404).JSON(fiber.Map{
						"error": "User not found",
					})
				}
				return c.Status(500).JSON(fiber.Map{
					"error": "Failed to verify user",
				})
			}
		}
	}
	// Update fields
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Level != nil {
		updates["level"] = *req.Level
	}
	if req.ApproverType != "" {
		updates["approver_type"] = req.ApproverType
	}
	if req.ApproverValue != "" {
		updates["approver_value"] = req.ApproverValue
	}
	if req.Required != nil {
		updates["required"] = *req.Required
	}

	if err := h.db.Model(&level).Updates(updates).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to update approval level",
		})
	}

	// Create audit log
	auditUserID := userID
	targetID, _ := uuid.Parse(levelID)
	models.CreateAuditLog(h.db, &auditUserID, "update", "approval_level", &targetID,
		updates,
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.JSON(level)
}

// DeleteApprovalLevel deletes an approval level
// DELETE /api/approvals/levels/:id
func (h *ApprovalHandler) DeleteApprovalLevel(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	levelID := c.Params("id")

	// Check if the level exists
	var level models.ApprovalLevel
	if err := h.db.First(&level, "id = ?", levelID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Approval level not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval level",
		})
	}

	// Delete the level
	if err := h.db.Delete(&level).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete approval level",
		})
	}

	// Create audit log
	auditUserID := userID
	targetID, _ := uuid.Parse(levelID)
	models.CreateAuditLog(h.db, &auditUserID, "delete", "approval_level", &targetID,
		map[string]interface{}{
			"approval_type_id": level.ApprovalTypeID,
			"name":             level.Name,
			"approver_type":    level.ApproverType,
		},
		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))

	return c.Status(200).JSON(
		fiber.Map{
			"message": "Approval level deleted successfully",
		})
}

// Approval Request endpoints

// CreateApprovalRequestRequest represents approval request creation data
type CreateApprovalRequestRequest struct {
	ApprovalTypeID uuid.UUID                      `json:"approval_type_id" validate:"required"`
	RequesterID    string                         `json:"requester_id" gorm:"type:varchar(50);not null"`
	Title          string                         `json:"title" validate:"required"`
	Description    string                         `json:"description,omitempty"`
	Priority       string                         `json:"priority,omitempty" validate:"oneof=low medium high urgent"`
	DueDays        int                            `json:"due_days,omitempty"`
	Data           models.ApprovalRequestDataJSON `json:"data,omitempty" gorm:"type:jsonb"`
}

// UpdateApprovalRequestRequest represents approval request update data
type UpdateApprovalRequestRequest struct {
	Title       string     `json:"title,omitempty"`
	Description string     `json:"description,omitempty"`
	Priority    string     `json:"priority,omitempty" validate:"omitempty,oneof=low medium high urgent"`
	DueDate     *time.Time `json:"due_date,omitempty"`
	DueDays     int        `json:"due_days,omitempty"`
	Status      string     `json:"status,omitempty" validate:"omitempty,oneof=pending approved rejected cancelled in_progress"`
}

// CreateApprovalActionRequest represents data for creating an approval action
// Frontend usage: Used when submitting approval actions (approve, reject, request changes, etc.)
type CreateApprovalActionRequest struct {
	Action  string `json:"action" validate:"required,oneof=approve reject request_changes comment"`
	Comment string `json:"comment,omitempty"`
}

// GetApprovalRequests returns list of approval requests
// GET /api/approvals/requests
func (h *ApprovalHandler) GetApprovalRequests(c *fiber.Ctx) error {
	// Get current user
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	// Build base query with preloads
	query := h.db.Model(&models.ApprovalRequest{}).
		Preload("ApprovalType").
		Preload("Requester").
		Preload("Requester.Department").
		Preload("Files", func(db *gorm.DB) *gorm.DB {
			return db.Preload("UploadedByUser")
		}).
		Preload("Approvers").
		Preload("Approvers.Department").
		Preload("Actions", func(db *gorm.DB) *gorm.DB {
			return db.Preload("User").Order("created_at DESC")
		}).
		Order("created_at DESC")

	// Check if user is a manager
	var managedDepartments []models.Department
	var directReports []models.User
	isManager := false

	// Get departments where user is a manager
	if err := h.db.Where("manager_id = ?", userID).Find(&managedDepartments).Error; err == nil && len(managedDepartments) > 0 {
		isManager = true
	}

	// Get direct reports
	if err := h.db.Where("manager_id = ?", userID).Find(&directReports).Error; err == nil && len(directReports) > 0 {
		isManager = true
	}

	// Apply filters based on user role
	if isManager {
		// For managers, get their team members
		departmentIDs := make([]string, len(managedDepartments))
		for i, d := range managedDepartments {
			departmentIDs[i] = d.ID
		}

		userIDs := make([]string, len(directReports))
		for i, u := range directReports {
			userIDs[i] = u.ID
		}

		// Add the manager's own ID
		userIDs = append(userIDs, userID)

		// For managers, show:
		// 1. Their own requests
		// 2. Requests where they are approvers
		// 3. Requests from their team members
		// 4. Requests where their team members are approvers
		query = query.Joins("LEFT JOIN approval_request_approvers ON approval_requests.id = approval_request_approvers.approval_request_id").
			Joins("LEFT JOIN users AS requesters ON approval_requests.requester_id = requesters.id").
			Joins("LEFT JOIN users AS approvers ON approval_request_approvers.user_id = approvers.id").
			Where("approval_requests.requester_id = ? "+
				"OR approval_request_approvers.user_id = ? "+
				"OR (approval_requests.requester_id IN (?) OR requesters.department_id IN (?)) "+
				"OR (approval_request_approvers.user_id IN (?) OR approvers.department_id IN (?))",
				userID, userID, userIDs, departmentIDs, userIDs, departmentIDs)
	} else {
		// For regular users, show their own requests and requests where they are approvers
		query = query.Joins("LEFT JOIN approval_request_approvers ON approval_requests.id = approval_request_approvers.approval_request_id").
			Where("approval_requests.requester_id = ? OR approval_request_approvers.user_id = ?", userID, userID)
	}

	// Execute the query
	var requests []models.ApprovalRequest
	if err := query.Distinct("approval_requests.*").Find(&requests).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch requests"})
	}

	if len(requests) == 0 {
		return c.JSON([]interface{}{})
	}

	return c.JSON(requests)
}

func (h *ApprovalHandler) getApprovalFields(approvalTypeID uuid.UUID) []models.ApprovalField {
	var fields []models.ApprovalField
	if err := h.db.
		Where("approval_type_id = ?", approvalTypeID).
		Order("\"order\" ASC").
		Find(&fields).Error; err != nil {
		log.Printf("Failed to fetch approval fields: %v", err)
	}
	return fields
}

// Helper function to get approvers with their levels
func (h *ApprovalHandler) getApproversWithLevels(approvalTypeID uuid.UUID, approvers []models.User) []ApproverWithLevel {
	// Get all levels for this approval type
	var levels []models.ApprovalLevel
	if err := h.db.
		Where("approval_type_id = ?", approvalTypeID).
		Order("level").
		Find(&levels).Error; err != nil {
		log.Printf("Failed to fetch approval levels: %v", err)
		return []ApproverWithLevel{}
	}

	// Create a map of user ID to level
	userLevels := make(map[string]int)
	for _, level := range levels {
		var users []models.User
		query := h.db.Model(&models.User{})

		switch level.ApproverType {
		case "user":
			query = query.Where("id = ?", level.ApproverValue)
		case "role":
			query = query.Where("role_ids @> ?", pq.StringArray{level.ApproverValue})
		case "department-manager":
			query = query.Where("department_id = ?", level.ApproverValue)
		}

		if err := query.Find(&users).Error; err == nil {
			for _, user := range users {
				userLevels[user.ID] = level.Level
			}
		}
	}

	// Map approvers to their levels
	result := make([]ApproverWithLevel, 0, len(approvers))
	for _, approver := range approvers {
		result = append(result, ApproverWithLevel{
			User:  approver,
			Level: userLevels[approver.ID],
		})
	}

	return result
}

func (h *ApprovalHandler) getFileURLs(files []models.ApprovalRequestFile) []FileResponse {
	var result []FileResponse
	baseURL := "/api/files/"

	for _, file := range files {
		resp := FileResponse{
			ID:         file.ID,
			Name:       file.OriginalName,
			Size:       file.FileSize,
			MimeType:   file.MimeType,
			UploadedAt: file.CreatedAt,
			URL:        baseURL + file.ID.String(),
			PreviewURL: baseURL + "preview/" + file.ID.String(),
			UploadedBy: file.UploadedByUser, // This will be populated by Preload
		}
		result = append(result, resp)
	}
	return result
}

type ApproverWithLevel struct {
	models.User
	Level int `json:"level"`
}
type ApprovalRequestResponse struct {
	models.ApprovalRequest
	ApproversWithLevel []ApproverWithLevel     `json:"approvers_with_level"`
	Fields             []models.ApprovalField  `json:"fields,omitempty"`
	Files              []FileResponse          `json:"files,omitempty"` // Changed type here
	Actions            []models.ApprovalAction `json:"actions,omitempty"`
}
type FileResponse struct {
	ID         uuid.UUID    `json:"id"`
	Name       string       `json:"name"`
	Size       int64        `json:"size"`
	MimeType   string       `json:"mime_type"`
	URL        string       `json:"url"`
	PreviewURL string       `json:"preview_url,omitempty"`
	UploadedAt time.Time    `json:"uploaded_at"`
	UploadedBy *models.User `json:"uploaded_by,omitempty"`
}

// CreateApprovalRequest creates a new approval request
// POST /api/approvals/requests
//func (h *ApprovalHandler) CreateApprovalRequest(c *fiber.Ctx) error {
//	userID, ok := c.Locals("userID").(string)
//	if !ok || userID == "" {
//		return c.Status(401).JSON(fiber.Map{
//			"error": "Unauthorized - Missing or invalid user ID",
//		})
//	}
//
//	var req CreateApprovalRequestRequest
//	if err := c.BodyParser(&req); err != nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "Invalid request body",
//		})
//	}
//
//	if err := utils.ValidateStruct(req); err != nil {
//		return c.Status(400).JSON(fiber.Map{
//			"error":   "Validation failed",
//			"details": err,
//		})
//	}
//
//	// Verify approval type exists and is active
//	var approvalType models.ApprovalType
//	if err := h.db.Where("id = ? AND is_active = true", req.ApprovalTypeID).First(&approvalType).Error; err != nil {
//		return c.Status(404).JSON(fiber.Map{
//			"error": "Approval type not found or inactive",
//		})
//	}
//
//	request := models.ApprovalRequest{
//		ApprovalTypeID: req.ApprovalTypeID,
//		RequesterID:    userID,
//		Title:          req.Title,
//		Description:    req.Description,
//		Status:         "pending",
//		Priority:       req.Priority,
//		DueDate:        req.DueDate,
//		Data:           req.Data,
//		CurrentLevel:   1,
//	}
//	var approvalLevels []models.ApprovalLevel
//	if err := h.db.Where("approval_type_id = ?", req.ApprovalTypeID).Find(&approvalLevels).Error; err != nil {
//		return c.Status(404).JSON(fiber.Map{
//			"error": "Approval Level not found: " + err.Error(),
//		})
//	}
//
//	var approversWithLevel []ApproverWithLevel
//
//	for _, approverLevel := range approvalLevels {
//		var users []models.User
//		switch approverLevel.ApproverType {
//		case "user":
//			var user models.User
//			if err := h.db.Where("id = ?", approverLevel.ApproverValue).First(&user).Error; err != nil {
//				return c.Status(404).JSON(fiber.Map{
//					"error": "User not found: " + err.Error(),
//				})
//			}
//			users = append(users, user)
//
//		case "role":
//			if err := h.db.Where("role_id = ?", approverLevel.ApproverValue).Find(&users).Error; err != nil {
//				return c.Status(404).JSON(fiber.Map{
//					"error": "Error fetching users by role: " + err.Error(),
//				})
//			}
//			if len(users) == 0 {
//				return c.Status(404).JSON(fiber.Map{
//					"error": "No users found for role ID: " + approverLevel.ApproverValue,
//				})
//			}
//
//		case "department":
//			if err := h.db.Where("department_id = ?", approverLevel.ApproverValue).Find(&users).Error; err != nil {
//				return c.Status(404).JSON(fiber.Map{
//					"error": "Error fetching users by department: " + err.Error(),
//				})
//			}
//			if len(users) == 0 {
//				return c.Status(404).JSON(fiber.Map{
//					"error": "No users found for department ID: " + approverLevel.ApproverValue,
//				})
//			}
//		}
//
//		// Add users with their level to approversWithLevel
//		for _, user := range users {
//			approversWithLevel = append(approversWithLevel, ApproverWithLevel{
//				User:  user,
//				Level: approverLevel.Level,
//			})
//		}
//
//	}
//	var approvers []models.User
//	for _, awl := range approversWithLevel {
//		approvers = append(approvers, awl.User)
//	}
//
//	request.Approvers = approvers
//
//	if err := h.db.Create(&request).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to create approval request",
//		})
//	}
//
//	// Load relationships
//	h.db.Preload("ApprovalType").Preload("Requester").First(&request, request.ID)
//
//	// TODO: Assign approvers based on approval levels and trigger workflows
//	// This would integrate with the workflow system
//
//	// Create audit log
//	auditUserID := userID  // Create a new variable to avoid taking address of function parameter
//	targetID := request.ID // Create a new variable to avoid taking address of function parameter
//	models.CreateAuditLog(h.db, &auditUserID, "create", "approval_request", &targetID,
//		map[string]interface{}{
//			"title":    request.Title,
//			"priority": request.Priority,
//			"status":   request.Status,
//		},
//		utils.StringPtr(c.IP()), utils.StringPtr(c.Get("User-Agent")))
//
//	response := ApprovalRequestResponse{
//		ApprovalRequest:    request,
//		ApproversWithLevel: approversWithLevel,
//	}
//
//	return c.Status(201).JSON(response)
//}

func (h *ApprovalHandler) CreateApprovalRequest(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(401).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}
	var request CreateApprovalRequestRequest
	if err := c.BodyParser(&request); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Set the requester ID from the authenticated user
	request.RequesterID = userID

	// Validate the request
	if err := utils.ValidateStruct(request); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	approvalRequest, err := CreateApprovalRequest(true, false, h.db, request)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	return c.Status(201).JSON(fiber.Map{
		"message": "Approval request created successfully",
		"data":    approvalRequest,
	})
}
func CreateApprovalRequest(isUserSubmit bool, isTest bool, db *gorm.DB, request CreateApprovalRequestRequest) (*models.ApprovalRequest, error) {
	// Verify approval type exists and is active
	var approvalType models.ApprovalType
	if err := db.Preload("Workflows").Preload("Fields").Where("id = ? AND is_active = true", request.ApprovalTypeID).First(&approvalType).Error; err != nil {
		return nil, fmt.Errorf("approval type not found or inactive: %v", err)
	}

	//validate form data
	if approvalType.Fields == nil || len(approvalType.Fields) == 0 {
		return nil, fmt.Errorf("approval type has no fields")
	}

	for _, wrk := range approvalType.Fields {
		if wrk.Required {
			if _, ok := request.Data[wrk.Name]; !ok {
				return nil, fmt.Errorf("field %s is required", wrk.Name)
			}
		}
	}

	if !isUserSubmit {
		for _, field := range approvalType.Fields {
			if field.DisplayField {
				if _, ok := request.Data[field.Name]; ok {
					request.Title = request.Data[field.Name].(string)
					break
				}
			}
		}
	} else {
		//calculate the total request for the approval type
		var totalRequest int64
		if err := db.Model(&models.ApprovalRequest{}).Where("approval_type_id = ?", request.ApprovalTypeID).Count(&totalRequest).Error; err != nil {
			return nil, fmt.Errorf("failed to calculate total request: %v", err)
		}
		//format the title as "TITLE - 00001" where number is totalRequest+1
		request.Title = fmt.Sprintf("%s - %05d", request.Title, totalRequest+1)
	}

	req := models.ApprovalRequest{
		RequesterID:    request.RequesterID,
		ApprovalTypeID: request.ApprovalTypeID,
		Title:          request.Title,
		Priority:       request.Priority,
	}

	if request.Data != nil {
		req.Data = request.Data
	}
	if request.DueDays != 0 {
		req.DueDays = request.DueDays
	}
	req.RequestType = "user-created"
	if !isUserSubmit {
		req.RequestType = "system-created"
	}

	// Create the request in database
	if err := db.Create(&req).Error; err != nil {
		return nil, fmt.Errorf("failed to create approval request: %v", err)
	}

	//Load relationships
	//db.Preload("ApprovalType").Preload("Requester").First(&request, request.ID)
	if err := db.Preload("ApprovalType").Preload("Requester").First(&req, req.ID).Error; err != nil {
		return nil, fmt.Errorf("failed to load request relationships: %v", err)
	}

	if !isTest {
		for _, wrk := range approvalType.Workflows {
			if wrk.Status == "active" {
				go func() {
					exc := NewExecutionHandler(slog.Default())
					exc.TriggerWorkflowFromFormSubmission(wrk.ID, &req)
				}()
			}
		}
	}

	return &req, nil
}

// GetApprovalRequest returns a single approval request
// GET /api/approvals/requests/:id
type approvalFieldResponse struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Order int    `json:"order"`
}
type TableDataItem struct {
	Name  string      `json:"name"`
	Value interface{} `json:"value"`
	Order int         `json:"order"`
}

// GetApprovalRequest returns a single approval request
// GET /api/approvals/requests/:id
func (h *ApprovalHandler) GetApprovalRequest(c *fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Request ID is required"})
	}

	// Get the approval request with all necessary relations
	var request models.ApprovalRequest
	if err := h.db.
		Preload("ApprovalType").
		Preload("Requester").
		Preload("Requester.Department").
		Preload("Files", func(db *gorm.DB) *gorm.DB {
			return db.Preload("UploadedByUser")
		}).
		Preload("Approvers").
		Preload("Approvers.Department").
		Preload("Actions", func(db *gorm.DB) *gorm.DB {
			return db.Preload("User").Order("created_at DESC")
		}).
		First(&request, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(404).JSON(fiber.Map{"error": "Approval request not found"})
		}
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch approval request"})
	}

	var fields []approvalFieldResponse
	if err := h.db.Table("approval_fields").Select("name", "label", "type", "\"order\"").
		Where("approval_type_id = ?", request.ApprovalTypeID).
		Order("\"order\" ASC").
		Find(&fields).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch approval fields: " + err.Error()})
	}

	var tableData []map[string]interface{}
	var regularData = make(map[string]interface{})

	// Initialize request.Data if nil
	if request.Data == nil {
		request.Data = make(map[string]interface{})
	}

	// Process fields and separate table data from regular data
	// In the Process fields and separate table data from regular data loop
	for _, field := range fields {
		if field.Type == "table" {
			if val, ok := request.Data[field.Name]; ok {
				tableMap := map[string]interface{}{
					"tab_data": val,
				}
				tableData = append(tableData, tableMap)
			}
		} else if val, ok := request.Data[field.Name]; ok {
			regularData[field.Name] = val
		}
	}

	// Update request data to exclude table fields
	request.Data = regularData

	// Create the response
	response := struct {
		models.ApprovalRequest
		TableData []map[string]interface{} `json:"table_data"`
		Fields    []approvalFieldResponse  `json:"fields"`
	}{
		ApprovalRequest: request,
		TableData:       tableData,
		Fields:          fields,
	}
	return c.JSON(response)
}

//func (h *ApprovalHandler) GetApprovalRequest(c *fiber.Ctx) error {
//	id := c.Params("id")
//
//	if id == "" {
//		return c.Status(400).JSON(fiber.Map{
//			"error": "Request ID is required",
//		})
//	}
//
//	// Get the approval request with basic relations
//	var request models.ApprovalRequest
//	if err := h.db.
//		Preload("ApprovalType").
//		Preload("Requester").
//		Preload("Files").
//		Preload("Files.UploadedByUser").
//		Preload("Actions").
//		First(&request, "id = ?", id).Error; err != nil {
//		if err == gorm.ErrRecordNotFound {
//			return c.Status(404).JSON(fiber.Map{
//				"error": "Approval request not found",
//			})
//		}
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch approval request",
//		})
//	}
//
//	// Get approvers with their levels
//	var approversWithLevel []ApproverWithLevel
//
//	// First, get the approval levels for this approval type
//	var levels []models.ApprovalLevel
//	if err := h.db.
//		Where("approval_type_id = ?", request.ApprovalTypeID).
//		Order("level").
//		Find(&levels).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch approval levels",
//		})
//	}
//
//	// Create a map of user IDs to their approval levels
//	userLevels := make(map[string]int)
//	for _, level := range levels {
//		// For each level, find the users who are approvers
//		var users []models.User
//		switch level.ApproverType {
//		case "user":
//			// Direct user assignment
//			if err := h.db.
//				Where("id = ?", level.ApproverValue).
//				Find(&users).Error; err != nil {
//				continue
//			}
//		case "role":
//			// Users with specific role
//			if err := h.db.
//				Where("role_id = ?", level.ApproverValue).
//				Find(&users).Error; err != nil {
//				continue
//			}
//		case "department":
//			// Users in specific department
//			if err := h.db.
//				Where("department_id = ?", level.ApproverValue).
//				Find(&users).Error; err != nil {
//				continue
//			}
//		case "manager":
//			// Managers of the requester's department
//			if request.Requester != nil && request.Requester.DepartmentID != nil {
//				if err := h.db.
//					Where("department_id = ? AND is_manager = ?",
//						request.Requester.DepartmentID, true).
//					Find(&users).Error; err != nil {
//					continue
//				}
//			}
//		}
//
//		// Add users to the approvers list with their level
//		for _, user := range users {
//			userLevels[user.ID] = level.Level
//		}
//	}
//
//	// Get the actual approvers for this request
//	var approvers []models.User
//	if err := h.db.
//		Table("users").
//		Joins("JOIN approval_request_approvers ON users.id = approval_request_approvers.user_id").
//		Where("approval_request_approvers.approval_request_id = ?", request.ID).
//		Find(&approvers).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch approvers",
//		})
//	}
//
//	// Combine approvers with their levels
//	for _, approver := range approvers {
//		level := userLevels[approver.ID]
//		approversWithLevel = append(approversWithLevel, struct {
//			models.User
//			Level int `json:"level"`
//		}{
//			User:  approver,
//			Level: level,
//		})
//	}
//
//	// Get approval fields for this request type
//	var fields []models.ApprovalField
//	if err := h.db.
//		Where("approval_type_id = ?", request.ApprovalTypeID).
//		Order("\"order\"").
//		Find(&fields).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch approval fields",
//		})
//	}
//
//	// Get approval actions (history)
//	var actions []models.ApprovalAction
//	if err := h.db.
//		Preload("User").
//		Where("approval_request_id = ?", request.ID).
//		Order("created_at").
//		Find(&actions).Error; err != nil {
//		return c.Status(500).JSON(fiber.Map{
//			"error": "Failed to fetch approval actions",
//		})
//	}
//
//	// Create the response
//	response := ApprovalRequestResponse{
//		ApprovalRequest:    request,
//		ApproversWithLevel: approversWithLevel,
//		Fields:             fields,
//		Files:              request.Files,
//		Actions:            actions,
//	}
//
//	return c.JSON(response)
//}

// UpdateApprovalRequest updates an approval request
// PUT /api/approvals/requests/:id
func (h *ApprovalHandler) UpdateApprovalRequest(c *fiber.Ctx) error {
	// Get user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	requestID := c.Params("id")
	if requestID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Request ID is required",
		})
	}

	// Parse request body
	var req UpdateApprovalRequestRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body: " + err.Error(),
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": fmt.Sprintf("Validation failed: %v", err),
		})
	}

	// Start transaction
	tx := h.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Get the approval request with relations
	var request models.ApprovalRequest
	if err := tx.Preload("ApprovalType").
		Preload("Requester").
		Preload("Approvers").
		Preload("Actions.User").
		Where("id = ?", requestID).
		First(&request).Error; err != nil {
		tx.Rollback()
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Approval request not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch approval request: " + err.Error(),
		})
	}

	// Check permissions - only requester or admin can update
	if request.RequesterID != userID {
		// TODO: Add admin permission check if needed
		tx.Rollback()
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Insufficient permissions to update this request",
		})
	}

	// Check if request is in a state that can be updated
	if request.Status != "pending" && request.Status != "in_progress" {
		tx.Rollback()
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot update request in " + request.Status + " status",
		})
	}

	// Prepare updates
	updates := make(map[string]interface{})
	if req.Title != "" {
		updates["title"] = req.Title
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.Priority != "" {
		updates["priority"] = req.Priority
	}
	if req.DueDate != nil {
		updates["due_date"] = req.DueDate
	}
	updates["due_days"] = req.DueDays
	// Only allow status updates if the new status is valid
	if req.Status != "" && req.Status != request.Status {
		if !slices.Contains([]string{"pending", "in_progress", "cancelled"}, req.Status) {
			tx.Rollback()
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid status transition",
			})
		}
		updates["status"] = req.Status
	}

	if len(updates) == 0 {
		tx.Rollback()
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "No valid fields to update",
		})
	}

	// Update the request
	if err := tx.Model(&request).Updates(updates).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update approval request: " + err.Error(),
		})
	}

	// Create audit log
	auditLog := models.AuditLog{
		UserID:     &userID,
		Action:     "update_approval_request",
		Resource:   "approval_request",
		ResourceID: &request.ID,
		Details: models.AuditDetailsJSON{
			"changes": updates,
		},
	}

	if err := tx.Create(&auditLog).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create audit log: " + err.Error(),
		})
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction: " + err.Error(),
		})
	}

	// Get the updated request with all relations
	var updatedRequest models.ApprovalRequest
	if err := h.db.Preload("ApprovalType").
		Preload("Requester").
		Preload("Approvers").
		Preload("Actions.User").
		First(&updatedRequest, "id = ?", requestID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch updated request: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(updatedRequest)
}

// CreateApprovalAction handles all approval actions (approve, reject, request_changes, comment)
func (h *ApprovalHandler) CreateApprovalAction(c *fiber.Ctx, actionType string) error {
	user, ok := c.Locals("user").(models.User)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "Unauthorized - Missing or invalid user")
	}

	userID := user.ID

	requestID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request ID",
		})
	}

	var req CreateApprovalActionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Override action type from URL
	req.Action = actionType

	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	// Start a transaction
	tx := h.db.Begin()
	if tx.Error != nil {
		h.logger.Error("Failed to start transaction", "error", tx.Error)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to start transaction",
		})
	}

	// Deferred rollback in case of panic
	var success bool
	defer func() {
		if !success {
			tx.Rollback()
		}
	}()

	// Get request with necessary relations
	var request models.ApprovalRequest
	if err := tx.Preload("Requester").Preload("ApprovalType").Preload("Approvers").
		First(&request, "id = ?", requestID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Approval request not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch approval request",
		})
	}

	// Check if request is still pending
	//if request.Status != "pending" && request.Status != "in_progress" {
	//	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
	//		"error": "Request is no longer pending or in progress and cannot be acted upon",
	//	})
	//}

	//check if the user can act on this request
	//var isApprover bool
	//err := tx.Model(&models.User{}).
	// Joins("JOIN approval_request_approvers ON approval_request_approvers.user_id = users.id").
	// Where("approval_request_approvers.approval_request_id = ? AND users.id = ?", requestID, userID).
	// Select("count(*) > 0").
	// Find(&isApprover).Error
	//
	//if err != nil {
	// return fmt.Errorf("failed to check user approver status: %w", err)
	//}
	isApprover := false
	for _, approver := range request.Approvers {
		if approver.ID == userID {
			isApprover = true
			break
		}
	}
	if !isApprover {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "You are not an approver for this request",
		})
	}
	if actionType == "reject" || actionType == "comment" {
		comment := strings.TrimSpace(req.Comment)
		if comment == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Comment cannot be empty",
			})
		}
	}

	if actionType == "comment" {
		// Validate required fields
		comment := strings.TrimSpace(req.Comment)

		// Create the approval action
		action := models.ApprovalAction{
			ID:                uuid.New(),
			ApprovalRequestID: requestID,
			UserID:            userID,
			NodeID:            request.NodeID,
			Action:            req.Action,
			Comment:           utils.StringPtr(comment),
			Level:             request.CurrentLevel,
			CreatedAt:         time.Now(),
			UpdatedAt:         time.Now(),
		}

		// Add the action to the request's actions
		if request.Actions == nil {
			request.Actions = []models.ApprovalAction{action}
		} else {
			request.Actions = append(request.Actions, action)
		}

		// Save the updated request with the new action
		if err := tx.Create(&action).Error; err != nil {
			h.logger.Error("Failed to create approval action",
				"error", err,
				"request_id", requestID,
				"user_id", userID,
			)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to save comment",
			})
		}

		// Commit the transaction
		if err := tx.Commit().Error; err != nil {
			h.logger.Error("Failed to commit transaction after adding comment",
				"error", err,
				"request_id", requestID,
			)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to process your comment",
			})
		}

		// Log the successful comment addition
		h.logger.Info("Comment added to approval request",
			"request_id", requestID,
			"user_id", userID,
			"action_id", action.ID,
		)

		// Return the created action with 201 status
		return c.Status(fiber.StatusCreated).JSON(action)
	}

	// Check if user has already acted on this request
	var existingAction models.ApprovalAction
	if err := tx.Where("approval_request_id = ? AND user_id = ? AND node_id = ? AND action != 'comment'",
		requestID, userID, request.NodeID).First(&existingAction).Error; err == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "You have already acted on this request",
		})
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		h.logger.Error("Failed to check existing actions", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to process your request",
		})
	}

	// Create the approval action
	action := models.ApprovalAction{
		ApprovalRequestID: requestID,
		UserID:            userID,
		NodeID:            request.NodeID,
		Action:            req.Action,
		Comment:           utils.StringPtr(req.Comment),
		Level:             request.CurrentLevel,
	}

	if err := tx.Create(&action).Error; err != nil {
		return fmt.Errorf("failed to create approval action: %w", err)
	}
	tx.Preload("User").First(&action, "id = ?", action.ID)

	// Update request status based on action
	updateData := map[string]interface{}{}
	// Get all actions for this request
	var totalActions []models.ApprovalAction
	if err := tx.Where("approval_request_id = ?",
		requestID).Find(&totalActions).Error; err != nil {
		return fmt.Errorf("failed to fetch level actions: %w", err)
	}

	switch req.Action {
	case "approve":
		if request.ApprovalTypes == "parallel" {
			// Check if approval rule is satisfied using request's approval rule
			if isApprovalRuleSatisfied(request, totalActions, tx) {
				updateData["status"] = "approved"

			} else {
				updateData["status"] = "in_progress"
			}
		} else if request.ApprovalTypes == "single" {
			updateData["status"] = "approved"
		} else {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid approval type",
			})
		}

	case "reject":
		if request.ApprovalTypes == "parallel" {
			// Count current rejections including this one
			currentRejections := 0 // current action
			for _, a := range totalActions {
				if a.Action == "reject" {
					currentRejections++
				}
			}

			// Handle different approval rules for rejection
			switch request.ApprovalRule {
			case "any", "all":
				// For "any" rule, a single rejection is enough to reject the request
				updateData["status"] = "rejected"

			default: // min_approval_count
				// For min_approval_count, check if rejections meet the threshold
				if currentRejections >= request.MinApprovalCount {
					updateData["status"] = "rejected"
				} else {
					updateData["status"] = "in_progress"
				}
			}
		} else if request.ApprovalTypes == "single" {
			// For single approval type, any rejection results in rejection
			updateData["status"] = "rejected"
		} else {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid approval type",
			})
		}

	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid action",
		})
	}

	//get existing approval request status
	var existingRequest models.ApprovalRequest
	if err := tx.Where("id = ?", requestID).First(&existingRequest).Error; err != nil {
		return fmt.Errorf("failed to fetch approval request: %w", err)
	}

	//check if the user has already approved this request
	isApproved := false
	if action.Action == "approve" {
		for _, approver := range existingRequest.ApprovedBy {
			if approver == userID {
				isApproved = true
				break
			}
		}
		if !isApproved {
			//add userid to approved_by array
			approvedList := []string(existingRequest.ApprovedBy)
			approvedList = append(approvedList, user.Name)
			updateData["approved_by"] = pq.StringArray(approvedList)
		}
	}

	//check if the user has already rejected this request
	isRejected := false
	if action.Action == "reject" {
		for _, rejecter := range existingRequest.RejectedBy {
			if rejecter == userID {
				isRejected = true
				break
			}
		}
		if !isRejected {
			//add userid to approved_by array
			rejectedList := []string(existingRequest.RejectedBy)
			rejectedList = append(rejectedList, user.Name)
			updateData["rejected_by"] = pq.StringArray(rejectedList)
		}
	}

	log.Printf("Update data before update: %+v", updateData)
	if status, ok := updateData["status"].(string); ok {
		log.Printf("Status type: %T, value: %q, length: %d", status, status, len(status))
	} else {
		log.Printf("Status is not a string: %T", updateData["status"])
	}

	// Improved version with better error handling and logging
	if len(updateData) > 0 {
		// First, log what we're about to update
		log.Printf("Attempting to update approval request %s with data: %+v", requestID, updateData)
		if existingRequest.Status != "rejected" && existingRequest.Status != "approved" {
			// Update status if present
			if status, ok := updateData["status"].(string); ok {
				log.Printf("Updating status to: %s", status)
				result := tx.Model(&models.ApprovalRequest{}).
					Where("id = ?", requestID).
					Update("status", status)

				if result.Error != nil {
					log.Printf("Failed to update status: %v", result.Error)
					return fmt.Errorf("failed to update status: %w", result.Error)
				}
				log.Printf("Status update affected %d rows", result.RowsAffected)
			}
		}
		// Update approved_by if present
		if approvedBy, ok := updateData["approved_by"].(pq.StringArray); ok && len(approvedBy) > 0 {
			log.Printf("Updating approved_by with: %v", approvedBy)
			result := tx.Model(&models.ApprovalRequest{}).
				Where("id = ?", requestID).
				Update("approved_by", approvedBy)

			if result.Error != nil {
				log.Printf("Failed to update approved_by: %v", result.Error)
				return fmt.Errorf("failed to update approved_by: %w", result.Error)
			}
			log.Printf("Approved_by update affected %d rows", result.RowsAffected)
		}

		// Update rejected_by if present
		if rejectedBy, ok := updateData["rejected_by"].(pq.StringArray); ok && len(rejectedBy) > 0 {
			log.Printf("Updating rejected_by with: %v", rejectedBy)
			result := tx.Model(&models.ApprovalRequest{}).
				Where("id = ?", requestID).
				Update("rejected_by", rejectedBy)

			if result.Error != nil {
				log.Printf("Failed to update rejected_by: %v", result.Error)
				return fmt.Errorf("failed to update rejected_by: %w", result.Error)
			}
			log.Printf("Rejected_by update affected %d rows", result.RowsAffected)
		}

		// Add updated_at timestamp
		if err := tx.Model(&models.ApprovalRequest{}).
			Where("id = ?", requestID).
			Update("updated_at", time.Now()).Error; err != nil {
			log.Printf("Warning: failed to update updated_at: %v", err)
		}
	}

	//get workflow id of approval request
	var node models.WorkflowNode
	if err := tx.Where("id = ?", existingRequest.NodeID).First(&node).Error; err != nil {
		return fmt.Errorf("failed to fetch workflow: %w", err)
	}

	// convert node id to uuid
	nodeID, err := uuid.Parse(existingRequest.NodeID)
	if err != nil {
		return fmt.Errorf("failed to parse node id: %w", err)
	}

	canApprove := existingRequest.Status == "approved" && updateData["status"] == "approved"
	canReject := existingRequest.Status == "rejected" && updateData["status"] == "rejected"
	isTargetStatus := updateData["status"] == "approved" || updateData["status"] == "rejected"

	if isTargetStatus && !canApprove && !canReject {
		var execution models.WorkflowExecution
		if err := tx.Where("workflow_id = ? AND paused_node_id = ? AND status = 'pending' AND approval_request_id = ?", node.WorkflowID, nodeID, requestID.String()).First(&execution).Error; err != nil {
			return fmt.Errorf("failed to fetch workflow: %w", err)
		}
		if nodeID == execution.PausedNodeID {
			go func() {
				outputData := map[string]interface{}{
					"output": map[string]interface{}{
						"approval_request_id": requestID.String(),
						"status":              updateData["status"],
						"comments":            action.Comment,
						"action_at":           action.CreatedAt.Format("Monday, 02-Jan-2006 15:04:05"),
						"requester_details":   request.Requester,
						"data":                request.Data,
						"approved_by":         updateData["approved_by"],
						"rejected_by":         updateData["rejected_by"],
					},
				}
				runWorkflow(node.WorkflowID, userID, nodeID, outputData, h.executionHandler, &execution.ID)
			}()
		}
		// check if the approval request has approvers already
		if len(request.Approvers) > 0 {
			// For each approver, check if they have already taken an action
			for _, approver := range request.Approvers {
				var action models.ApprovalAction
				err := tx.Where("approval_request_id = ? AND user_id = ? AND node_id = ?",
					request.ID, approver.ID, existingRequest.NodeID).
					First(&action).Error

				// If no action exists for this approver, create a "didn't respond" action
				if errors.Is(err, gorm.ErrRecordNotFound) {
					action := models.ApprovalAction{
						ID:                uuid.New(),
						ApprovalRequestID: request.ID,
						UserID:            approver.ID,
						Action:            "did_not_respond",
						Level:             request.CurrentLevel,
						NodeID:            existingRequest.NodeID,
						CreatedAt:         time.Now(),
						UpdatedAt:         time.Now(),
					}

					if err := tx.Create(&action).Error; err != nil {
						tx.Rollback()
						return fmt.Errorf("failed to create approval action: %w", err)
					}
				} else if err != nil {
					// Handle other potential errors from the query
					tx.Rollback()
					return fmt.Errorf("failed to fetch approval action: %w", err)
				}
				// If action already exists, just continue to the next approver
			}
		}
	} else if canApprove && canReject {
		log.Printf("Condition already satisfied for the request")
	}

	// Create audit log
	auditLog := models.AuditLog{
		UserID:     &userID,
		Action:     req.Action,
		Resource:   "approval_request",
		ResourceID: &requestID,
		Details: map[string]interface{}{
			"comment": req.Comment,
			"action":  req.Action,
			"level":   request.CurrentLevel,
		},
		IPAddress: utils.StringPtr(c.IP()),
		UserAgent: utils.StringPtr(c.Get("User-Agent")),
		CreatedAt: time.Now(),
	}

	if err := tx.Create(&auditLog).Error; err != nil {
		h.logger.Error("Failed to create audit log", "error", err)
		// Don't fail the request just because audit log failed
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		h.logger.Error("Failed to commit transaction", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to complete the request",
		})
	}
	success = true
	// Return the created action
	return c.Status(fiber.StatusCreated).JSON(action)
}

// Helper function to check if approval rule is satisfied
func isApprovalRuleSatisfied(request models.ApprovalRequest, actions []models.ApprovalAction, tx *gorm.DB) bool {
	// Count approvals
	approvalCount := 0
	for _, action := range actions {
		if action.Action == "approve" {
			approvalCount++
		}
	}

	// Use the approval rule from the request
	switch request.ApprovalRule {
	case "any":
		return approvalCount >= 1

	case "all":
		// Get total approvers based on approval type
		var totalApproversCount int64
		err := tx.Model(&models.User{}).
			Joins("JOIN approval_request_approvers ON approval_request_approvers.user_id = users.id").
			Where("approval_request_approvers.approval_request_id = ?", request.ID).
			Count(&totalApproversCount).Error

		if err != nil {
			return false
		}

		// Now you can use totalApproversCount as needed
		if totalApproversCount == 0 {
			return false
		}
		return approvalCount >= int(totalApproversCount)

	case "majority":

		minApprovals := request.MinApprovalCount
		if minApprovals == 0 {
			minApprovals = (int(approvalCount) / 2) + 1
		}
		return approvalCount >= minApprovals

	default:
		return false
	}
}

func (h *ApprovalHandler) GetApprovalActions(c *fiber.Ctx) error {
	reqID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request ID",
		})
	}

	var actions []models.ApprovalAction
	if err := h.db.Preload("User").Where("approval_request_id = ?", reqID).Order("created_at DESC").
		Find(&actions).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch approval actions",
		})
	}

	return c.JSON(actions)
}

// GetMyApprovals returns approval requests assigned to current user
// @Summary Get approval requests assigned to current user
// @Description Returns a list of approval requests assigned to the currently authenticated user
// @Tags Approvals
// @Accept json
// @Produce json
// @Param page query int false "Page number" default(1)
// @Param limit query int false "Items per page" default(10)
// @Param status query string false "Filter by status" Enums(pending, approved, rejected, cancelled, in_progress)
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /api/approvals/my-approvals [get]
func (h *ApprovalHandler) GetMyApprovals(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	query := h.db.Model(&models.ApprovalRequest{}).
		Preload("ApprovalType").
		Preload("Requester").
		Joins("JOIN approval_request_approvers ON approval_requests.id = approval_request_approvers.approval_request_id").
		Where("approval_request_approvers.user_id = ?", userID)

	// Get requests
	var requests []models.ApprovalRequest
	if err := query.Order("approval_requests.created_at DESC").Find(&requests).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch my approvals",
		})
	}

	return c.JSON(requests)
}

// GetApprovalStats returns approval statistics
// GET /api/approvals/stats
func (h *ApprovalHandler) GetApprovalStats(c *fiber.Ctx) error {
	// Get and validate user ID from context
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized: User ID not found in context",
		})
	}

	var stats struct {
		TotalRequests      int64 `json:"total_requests"`
		PendingRequests    int64 `json:"pending_requests"`
		ApprovedRequests   int64 `json:"approved_requests"`
		RejectedRequests   int64 `json:"rejected_requests"`
		MyPendingApprovals int64 `json:"my_pending_approvals"`
		MyRequests         int64 `json:"my_requests"`
	}

	// Get overall stats
	h.db.Model(&models.ApprovalRequest{}).Count(&stats.TotalRequests)
	h.db.Model(&models.ApprovalRequest{}).Where("status = 'pending'").Count(&stats.PendingRequests)
	h.db.Model(&models.ApprovalRequest{}).Where("status = 'approved'").Count(&stats.ApprovedRequests)
	h.db.Model(&models.ApprovalRequest{}).Where("status = 'rejected'").Count(&stats.RejectedRequests)

	// Get user-specific stats
	h.db.Model(&models.ApprovalRequest{}).Where("requester_id = ?", userID).Count(&stats.MyRequests)

	// Get pending approvals assigned to user
	h.db.Model(&models.ApprovalRequest{}).
		Joins("JOIN approval_request_approvers ON approval_requests.id = approval_request_approvers.approval_request_id").
		Where("approval_request_approvers.user_id = ? AND approval_requests.status = 'pending'", userID).
		Count(&stats.MyPendingApprovals)

	return c.JSON(stats)
}
