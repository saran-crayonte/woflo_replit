package handlers

import (
	"encoding/json"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"log"
	"woflo/database"
	"woflo/models"
)

// NodeTypeHandler handles node type related operations
type NodeTypeHandler struct {
	db *gorm.DB
}

// NewNodeTypeHandler creates a new NodeTypeHandler
func NewNodeTypeHandler() *NodeTypeHandler {
	return &NodeTypeHandler{
		db: database.GetDB(),
	}
}

// GetNodeTypes returns all node types
// GET /api/node-types
func (h *NodeTypeHandler) GetNodeTypes(c *fiber.Ctx) error {
	var nodeTypes []models.NodeType
	if err := h.db.Find(&nodeTypes).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node types",
		})
	}

	response := make([]map[string]interface{}, 0)

	for _, nodeType := range nodeTypes {
		var typeData map[string]interface{}
		if err := json.Unmarshal(nodeType.TypeData, &typeData); err != nil {
			log.Printf("Error unmarshaling type data for %s: %v", nodeType.Type, err)
			continue
		}
		response = append(response, typeData)
	}

	return c.JSON(response)
}

// GetNodeType returns a single node type by ID
// GET /api/node-types/:type
func (h *NodeTypeHandler) GetNodeType(c *fiber.Ctx) error {
	typ := c.Params("type")
	if typ == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Node type is required",
		})
	}

	var nodeType models.NodeType
	if err := h.db.First(&nodeType, "type = ?", typ).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Node type not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node type",
		})
	}

	return c.JSON(nodeType.TypeData)
}

// DeleteNodeType deletes a node type by ID
// DELETE /api/node-types/:type
func (h *NodeTypeHandler) DeleteNodeType(c *fiber.Ctx) error {
	typ := c.Params("type")
	if typ == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Node type ID is required",
		})
	}

	result := h.db.Delete(&models.NodeType{}, "type = ?", typ)
	if result.Error != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete node type",
		})
	}

	if result.RowsAffected == 0 {
		return c.Status(404).JSON(fiber.Map{
			"error": "Node type not found",
		})
	}

	return c.SendStatus(204)
}
