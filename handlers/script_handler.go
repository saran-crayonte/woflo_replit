package handlers

import (
	"fmt"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"log"
	"woflo/models"
	"woflo/pkg/script"
)

// ScriptHandler handles script-related HTTP requests
type ScriptHandler struct {
	db           *gorm.DB
	scriptEngine *script.Engine
}

// NewScriptHandler creates a new ScriptHandler
func NewScriptHandler(db *gorm.DB) *ScriptHandler {
	handler := &ScriptHandler{
		db:           db,
		scriptEngine: script.NewEngine(),
	}
	// Initialize predefined scripts
	handler.initializePredefinedScripts()
	return handler
}

// initializePredefinedScripts creates system scripts if they don't exist
func (h *ScriptHandler) initializePredefinedScripts() {
	predefinedScripts := []models.Script{
		{
			Name:        "sum_numbers",
			Description: "Calculate the sum of an array of numbers",
			Code: `// Sum all numbers in the input array
return input.numbers.reduce((sum, num) => sum + num, 0);`,
			Parameters: []models.ScriptParameter{
				{Name: "numbers", Type: "array", Required: true, Description: "Array of numbers to sum"},
			},
			ReturnType: "number",
			IsSystem:   true,
			Tags:       "math,calculation",
		},
		{
			Name:        "format_date",
			Description: "Format a date string to the specified format",
			Code: `// Format date using the specified format
const date = new Date(input.date || new Date());
const format = input.format || 'YYYY-MM-DD';

const pad = (num) => num.toString().padStart(2, '0');

return format
  .replace(/YYYY/g, date.getFullYear())
  .replace(/MM/g, pad(date.getMonth() + 1))
  .replace(/DD/g, pad(date.getDate()))
  .replace(/HH/g, pad(date.getHours()))
  .replace(/mm/g, pad(date.getMinutes()))
  .replace(/ss/g, pad(date.getSeconds()));`,
			Parameters: []models.ScriptParameter{
				{Name: "date", Type: "string", Required: false, Description: "Date string (default: current date)"},
				{Name: "format", Type: "string", Required: false, Default: "YYYY-MM-DD", Description: "Output format (e.g., YYYY-MM-DD HH:mm:ss)"},
			},
			ReturnType: "string",
			IsSystem:   true,
			Tags:       "date,formatting",
		},
		{
			Name:        "generate_uuid",
			Description: "Generate a UUID v4",
			Code:        `return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) { var r = Math.random() * 16 | 0, v = c == 'x' ? r : (r & 0x3 | 0x8); return v.toString(16); });`,
			ReturnType:  "string",
			IsSystem:    true,
			Tags:        "utility,id",
		},
		{
			Name:        "calculate_discount",
			Description: "Calculate discount based on amount and discount percentage",
			Code: `// Calculate discount amount and final price
const amount = parseFloat(input.amount) || 0;
const discountPercent = parseFloat(input.discountPercent) || 0;
const discountAmount = (amount * discountPercent) / 100;
const finalAmount = amount - discountAmount;

return {
  originalAmount: amount,
  discountPercent: discountPercent,
  discountAmount: discountAmount,
  finalAmount: finalAmount
};`,
			Parameters: []models.ScriptParameter{
				{Name: "amount", Type: "number", Required: true, Description: "Original amount"},
				{Name: "discountPercent", Type: "number", Required: true, Description: "Discount percentage (0-100)"},
			},
			ReturnType: "object",
			IsSystem:   true,
			Tags:       "math,commerce",
		},
	}

	for _, script := range predefinedScripts {
		var existingScript models.Script
		if err := h.db.Where("name = ? AND is_system = ?", script.Name, true).First(&existingScript).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				script.CreatedBy = "system"
				script.UpdatedBy = "system"
				h.db.Create(&script)
			}
		}
	}
}

// CreateScript creates a new script
func (h *ScriptHandler) CreateScript(c *fiber.Ctx) error {
	var script models.Script
	if err := c.BodyParser(&script); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body: " + err.Error(),
		})
	}

	// Set created/updated by from context
	userID := c.Locals("user_id")
	if userID == nil {
		userID = "system"
	}
	script.CreatedBy = userID.(string)
	script.UpdatedBy = userID.(string)

	// Validate parameters
	for i, param := range script.Parameters {
		if param.Name == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": fmt.Sprintf("Parameter at index %d is missing a name", i),
			})
		}
	}

	if err := h.db.Create(&script).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create script: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusCreated).JSON(script)
}

// GetScript retrieves a script by ID
func (h *ScriptHandler) GetScript(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid script ID format",
		})
	}

	var script models.Script
	if err := h.db.Preload("Creator").Preload("Updater").First(&script, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Script not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch script: " + err.Error(),
		})
	}

	return c.JSON(script)
}

// ListScripts returns a list of scripts with pagination and filtering
func (h *ScriptHandler) ListScripts(c *fiber.Ctx) error {
	query := h.db.Model(&models.Script{}).Preload("Creator").Preload("Updater")

	// Get paginated results
	var scripts []models.Script
	if err := query.Find(&scripts).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch scripts: " + err.Error(),
		})
	}

	return c.JSON(scripts)
}

// UpdateScript updates an existing script
func (h *ScriptHandler) UpdateScript(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid script ID format",
		})
	}

	// Check if script exists and is not a system script
	var existingScript models.Script
	if err := h.db.First(&existingScript, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Script not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch script: " + err.Error(),
		})
	}

	if existingScript.IsSystem {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "System scripts cannot be modified",
		})
	}

	// Parse update data
	var updateData map[string]interface{}
	if err := c.BodyParser(&updateData); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}

	// Update only allowed fields
	allowedFields := []string{"name", "description", "code", "parameters", "return_type", "is_active", "tags"}
	updates := make(map[string]interface{})
	for _, field := range allowedFields {
		if val, ok := updateData[field]; ok {
			updates[field] = val
		}
	}

	// Set updated by from context
	userID := c.Locals("user_id")
	if userID == nil {
		userID = "system"
	}
	updates["updated_by"] = userID

	if err := h.db.Model(&existingScript).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update script: " + err.Error(),
		})
	}

	return c.JSON(existingScript)
}

// DeleteScript deletes a script
func (h *ScriptHandler) DeleteScript(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid script ID format",
		})
	}

	// Check if script exists and is not a system script
	var script models.Script
	if err := h.db.First(&script, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Script not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch script: " + err.Error(),
		})
	}

	if script.IsSystem {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "System scripts cannot be deleted",
		})
	}

	if err := h.db.Delete(&script).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete script: " + err.Error(),
		})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// ExecuteScript executes a script with the provided input
func (h *ScriptHandler) ExecuteScript(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid script ID format",
		})
	}

	// Get script from database
	var script models.Script
	if err := h.db.First(&script, "id = ? AND is_active = true", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Script not found or inactive",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch script: " + err.Error(),
		})
	}

	// Parse input data
	var inputData map[string]interface{}
	if err := c.BodyParser(&inputData); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid input data",
		})
	}

	// Validate required parameters
	for _, param := range script.Parameters {
		if param.Required {
			if _, exists := inputData[param.Name]; !exists && param.Default == nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"error": fmt.Sprintf("Missing required parameter: %s", param.Name),
				})
			}
		}

		// Set default values if not provided
		if _, exists := inputData[param.Name]; !exists && param.Default != nil {
			inputData[param.Name] = param.Default
		}

		// Type validation
		if val, exists := inputData[param.Name]; exists {
			switch param.Type {
			case "number":
				if _, ok := val.(float64); !ok {
					return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
						"error": fmt.Sprintf("Parameter %s must be a number", param.Name),
					})
				}
			case "boolean":
				if _, ok := val.(bool); !ok {
					return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
						"error": fmt.Sprintf("Parameter %s must be a boolean", param.Name),
					})
				}
			case "string":
				if _, ok := val.(string); !ok {
					return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
						"error": fmt.Sprintf("Parameter %s must be a string", param.Name),
					})
				}
			case "array":
				if _, ok := val.([]interface{}); !ok {
					return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
						"error": fmt.Sprintf("Parameter %s must be an array", param.Name),
					})
				}
			case "object":
				if _, ok := val.(map[string]interface{}); !ok {
					return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
						"error": fmt.Sprintf("Parameter %s must be an object", param.Name),
					})
				}
			}
		}
	}

	// Execute the script with input data
	result, err := h.scriptEngine.Execute(script.Code, inputData)
	if err != nil {
		log.Printf("Script execution error: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "Script execution failed",
			"details": err.Error(),
		})
	}

	// Validate return type if specified
	if script.ReturnType != "any" && script.ReturnType != "" {
		isValid := false
		switch script.ReturnType {
		case "string":
			_, isValid = result.(string)
		case "number":
			_, isValid = result.(float64)
		case "boolean":
			_, isValid = result.(bool)
		case "object":
			_, isValid = result.(map[string]interface{})
		case "array":
			_, isValid = result.([]interface{})
		}

		if !isValid {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": fmt.Sprintf("Script must return a %s, got %T", script.ReturnType, result),
			})
		}
	}

	return c.JSON(fiber.Map{
		"success": true,
		"result":  result,
	})
}
