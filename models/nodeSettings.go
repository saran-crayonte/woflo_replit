package models

import (
	"gorm.io/datatypes"
)

type NodeType struct {
	ID       string         `gorm:"type:varchar(50)" json:"id"`
	Type     string         `gorm:"primaryKey;type:varchar(100);uniqueIndex;not null" json:"type"`
	TypeData datatypes.JSON `gorm:"type:jsonb;not null" json:"type_data"`
}

// NodeConfig represents a configuration for a specific node in the workflow
type NodeConfig struct {
	UID        string         `gorm:"type:uuid;not null" json:"uid"`
	Node       string         `gorm:"primaryKey;type:varchar(100);uniqueIndex;not null" json:"node"`
	ConfigData datatypes.JSON `gorm:"type:jsonb" json:"config_data"`
}

type CredentialConfig struct {
	UID        string         `gorm:"type:uuid;not null" json:"uid"`
	Name       string         `gorm:"primaryKey;type:varchar(100);uniqueIndex;not null" json:"name"`
	ConfigData datatypes.JSON `gorm:"type:jsonb" json:"config_data"`
}
