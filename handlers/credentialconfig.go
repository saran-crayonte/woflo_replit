package handlers

import (
	"encoding/json"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"log"
	"woflo/database"
	"woflo/models"
)

type CredentialConfigHandler struct {
	db *gorm.DB
}

func NewCredentialConfigHandler() *CredentialConfigHandler {
	return &CredentialConfigHandler{
		db: database.GetDB(),
	}
}

func (h *CredentialConfigHandler) GetCredentialConfigs(c *fiber.Ctx) error {
	var credentialConfigs []models.CredentialConfig
	if err := h.db.Find(&credentialConfigs).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to fetch credential configurations",
		})
	}
	response := make([]map[string]interface{}, 0)

	for _, cred := range credentialConfigs {
		var credData map[string]interface{}
		if err := json.Unmarshal(cred.ConfigData, &credData); err != nil {
			log.Printf("Error unmarshaling config data for %s: %v", cred.ConfigData, err)
			continue
		}
		response = append(response, credData)
	}

	return c.JSON(response)
}
