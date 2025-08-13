package database

import (
	"encoding/json"
	"github.com/google/uuid"
	"log"
	"os"
	"woflo/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func InitNodeTypes() error {
	// Get the absolute path to the config file
	configPath := "nodetypes.json"
	file, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	// Parse the JSON file into a slice of maps
	var nodeTypes []map[string]interface{}
	if err := json.Unmarshal(file, &nodeTypes); err != nil {
		return err
	}

	// Create or update each node type
	for _, nodeType := range nodeTypes {
		// Convert node type to JSON
		typeData, err := json.Marshal(nodeType)
		if err != nil {
			log.Printf("Failed to marshal node type data: %v", err)
			continue
		}

		nodeTypeStr, ok := nodeType["type"].(string)
		if !ok {
			log.Printf("Node type is missing or invalid type field")
			continue
		}

		// Create NodeType instance
		nodeTypeDB := models.NodeType{
			ID:       uuid.New().String(),
			Type:     nodeTypeStr,
			TypeData: datatypes.JSON(typeData),
		}

		// Check if node type already exists
		existing := models.NodeType{}
		result := DB.Where("type = ?", nodeTypeStr).First(&existing)

		if result.Error == nil {
			// Update existing node type
			nodeTypeDB.ID = existing.ID
			if err := DB.Model(&models.NodeType{}).Where("id = ?", existing.ID).Updates(&nodeTypeDB).Error; err != nil {
				log.Printf("Failed to update node type %s: %v", nodeTypeStr, err)
			}
		} else if result.Error == gorm.ErrRecordNotFound {
			// Create new node type
			if err := DB.Create(&nodeTypeDB).Error; err != nil {
				log.Printf("Failed to create node type %s: %v", nodeTypeStr, err)
			}
		} else {
			log.Printf("Error checking for existing node type %s: %v", nodeTypeStr, result.Error)
		}
	}

	return nil
}

func InitNodeConfigs() error {
	// Get the absolute path to the config file
	configPath := "nodeconfigs.json"
	file, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	// Parse the JSON file into a map
	var nodeConfigs map[string]interface{}
	if err := json.Unmarshal(file, &nodeConfigs); err != nil {
		return err
	}

	// Process each node config
	for node, config := range nodeConfigs {
		// Marshal config to JSON
		configData, err := json.Marshal(config)
		if err != nil {
			log.Printf("Failed to marshal config for node %s: %v", node, err)
			continue
		}

		// Create NodeConfig instance
		nodeConfigDB := models.NodeConfig{
			UID:        uuid.New().String(),
			Node:       node,
			ConfigData: datatypes.JSON(configData),
		}

		// Check if config already exists
		existing := models.NodeConfig{}
		result := DB.Where("node = ?", node).First(&existing)

		if result.Error == nil {
			// Update existing config
			nodeConfigDB.UID = existing.UID
			if err := DB.Model(&models.NodeConfig{}).Where("node = ?", node).Updates(&nodeConfigDB).Error; err != nil {
				log.Printf("Failed to update config for node %s: %v", node, err)
			}
		} else if result.Error == gorm.ErrRecordNotFound {
			// Create new config
			if err := DB.Create(&nodeConfigDB).Error; err != nil {
				log.Printf("Failed to create config for node %s: %v", node, err)
			}
		} else {
			log.Printf("Error checking for existing config for node %s: %v", node, result.Error)
		}
	}

	log.Printf("Successfully processed %d node configurations", len(nodeConfigs))
	return nil
}

func InitCredentialConfigs() error {
	// Get the absolute path to the config file
	configPath := "credentialconfigs.json"
	file, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	// Parse the JSON file into a map
	var credentialConfigs []map[string]interface{}
	if err := json.Unmarshal(file, &credentialConfigs); err != nil {
		return err
	}

	// Process each credential config
	for _, config := range credentialConfigs {
		// Marshal config to JSON
		configData, err := json.Marshal(config)
		if err != nil {
			log.Printf("Failed to marshal config for credential : %v", err)
			continue
		}

		configName, ok := config["value"].(string)
		if !ok {
			log.Printf("Credential config is missing or invalid name field")
			continue
		}

		// Create CredentialConfig instance
		credentialConfigDB := models.CredentialConfig{
			UID:        uuid.New().String(),
			Name:       configName,
			ConfigData: datatypes.JSON(configData),
		}

		// Check if config already exists
		existing := models.CredentialConfig{}
		result := DB.Where("name = ?", configName).First(&existing)

		if result.Error == nil {
			// Update existing config
			credentialConfigDB.UID = existing.UID
			if err := DB.Model(&models.CredentialConfig{}).Where("name = ?", configName).Updates(&credentialConfigDB).Error; err != nil {
				log.Printf("Failed to update config for credential %s: %v", configName, err)
			}
		} else if result.Error == gorm.ErrRecordNotFound {
			// Create new config
			if err := DB.Create(&credentialConfigDB).Error; err != nil {
				log.Printf("Failed to create config for credential %s: %v", configName, err)
			}
		} else {
			log.Printf("Error checking for existing config for credential %s: %v", configName, result.Error)
		}
	}

	log.Printf("Successfully processed %d credential configurations", len(credentialConfigs))
	return nil
}

// InitDatabaseData initializes all database data
func InitDatabaseData() error {
	if err := InitNodeTypes(); err != nil {
		log.Printf("Failed to initialize node types: %v", err)
		return err
	}

	if err := InitNodeConfigs(); err != nil {
		log.Printf("Failed to initialize node configs: %v", err)
		return err
	}

	if err := InitCredentialConfigs(); err != nil {
		log.Printf("Failed to initialize credential configs: %v", err)
		return err
	}

	return nil
}
