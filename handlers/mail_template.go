package handlers

import (
	"woflo/models"
	"woflo/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MailTemplateHandler handles mail template related operations
type MailTemplateHandler struct {
	db *gorm.DB
}

// NewMailTemplateHandler creates a new MailTemplateHandler
func NewMailTemplateHandler(db *gorm.DB) *MailTemplateHandler {
	return &MailTemplateHandler{
		db: db,
	}
}

// CreateMailTemplateRequest represents the request body for creating a mail template
type CreateMailTemplateRequest struct {
	Name string `json:"name" validate:"required,min=1,max=200"`
	Body string `json:"body" validate:"required,min=1"`
}

// UpdateMailTemplateRequest represents the request body for updating a mail template
type UpdateMailTemplateRequest struct {
	Name     *string `json:"name,omitempty" validate:"omitempty,min=1,max=200"`
	Body     *string `json:"body,omitempty" validate:"omitempty,min=1"`
	IsActive *bool   `json:"is_active,omitempty"`
}

// CreateMailTemplate creates a new mail template
func (h *MailTemplateHandler) CreateMailTemplate(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	var req CreateMailTemplateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body: " + err.Error(),
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	template := models.MailTemplate{
		Name:      req.Name,
		Body:      req.Body,
		CreatedBy: userID,
		UpdatedBy: userID,
	}

	if err := h.db.Create(&template).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create mail template: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusCreated).JSON(template)
}

// GetMailTemplates returns a list of all mail templates
func (h *MailTemplateHandler) GetMailTemplates(c *fiber.Ctx) error {
	var templates []models.MailTemplate
	if err := h.db.Preload("Creator").Preload("Updater").Find(&templates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch mail templates: " + err.Error(),
		})
	}
	return c.JSON(templates)
}

// GetMailTemplate returns a single mail template by ID
func (h *MailTemplateHandler) GetMailTemplate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid template ID format",
		})
	}

	var template models.MailTemplate
	if err := h.db.Preload("Creator").Preload("Updater").First(&template, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Mail template not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch mail template: " + err.Error(),
		})
	}

	return c.JSON(template)
}

// UpdateMailTemplate updates an existing mail template
func (h *MailTemplateHandler) UpdateMailTemplate(c *fiber.Ctx) error {
	userID, ok := c.Locals("userID").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Unauthorized - Missing or invalid user ID",
		})
	}

	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid template ID format",
		})
	}

	var req UpdateMailTemplateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body: " + err.Error(),
		})
	}

	// Validate request
	if err := utils.ValidateStruct(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   "Validation failed",
			"details": err,
		})
	}

	// Check if template exists
	var template models.MailTemplate
	if err := h.db.First(&template, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Mail template not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch mail template: " + err.Error(),
		})
	}

	// Update fields if provided
	updates := map[string]interface{}{
		"updated_by": userID,
	}

	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Body != nil {
		updates["body"] = *req.Body
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if err := h.db.Model(&template).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update mail template: " + err.Error(),
		})
	}

	// Fetch the updated template with relationships
	var updatedTemplate models.MailTemplate
	if err := h.db.Preload("Creator").Preload("Updater").First(&updatedTemplate, "id = ?", id).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch updated template: " + err.Error(),
		})
	}

	return c.JSON(updatedTemplate)
}

// DeleteMailTemplate deletes a mail template
func (h *MailTemplateHandler) DeleteMailTemplate(c *fiber.Ctx) error {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid template ID format",
		})
	}

	// Check if template exists
	var template models.MailTemplate
	if err := h.db.First(&template, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Mail template not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch mail template: " + err.Error(),
		})
	}

	// Delete the template
	if err := h.db.Delete(&template).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete mail template: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusNoContent).Send(nil)
}
