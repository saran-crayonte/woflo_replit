package handlers

import (
	"encoding/json"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"log"
	"woflo/database"
	"woflo/models"
)

// NodeConfigHandler handles node configuration related operations
type NodeConfigHandler struct {
	db *gorm.DB
}

// NewNodeConfigHandler creates a new NodeConfigHandler
func NewNodeConfigHandler() *NodeConfigHandler {
	return &NodeConfigHandler{
		db: database.GetDB(),
	}
}

// GetNodeConfigs returns all node configurations
// GET /api/node-configs
func (h *NodeConfigHandler) GetNodeConfigs(c *fiber.Ctx) error {
	var nodeConfigs []models.NodeConfig
	if err := h.db.Find(&nodeConfigs).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node configurations",
		})
	}
	response := make(map[string]interface{})

	for _, config := range nodeConfigs {
		var configData interface{}
		if err := json.Unmarshal(config.ConfigData, &configData); err != nil {
			log.Printf("Error unmarshaling config for node %s: %v", config.Node, err)
			continue
		}
		response[config.Node] = configData
	}

	return c.JSON(response)
}

// GetNodeConfig returns a single node configuration by node ID
// GET /api/node-configs/:id
func (h *NodeConfigHandler) GetNodeConfig(c *fiber.Ctx) error {
	node := c.Params("node")
	if node == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Node ID is required",
		})
	}

	var nodeConfig models.NodeConfig
	if err := h.db.First(&nodeConfig, "node = ?", node).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(404).JSON(fiber.Map{
				"error": "Node configuration not found",
			})
		}
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch node configuration",
		})
	}

	return c.JSON(nodeConfig)
}

// DeleteNodeConfig deletes a node configuration by node ID
// DELETE /api/node-configs/:id
func (h *NodeConfigHandler) DeleteNodeConfig(c *fiber.Ctx) error {
	node := c.Params("node")
	if node == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Node ID is required",
		})
	}

	result := h.db.Delete(&models.NodeConfig{}, "node = ?", node)
	if result.Error != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to delete node configuration",
		})
	}

	if result.RowsAffected == 0 {
		return c.Status(404).JSON(fiber.Map{
			"error": "Node configuration not found",
		})
	}

	return c.SendStatus(204)
}
