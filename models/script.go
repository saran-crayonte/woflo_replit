package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ScriptParameter defines a parameter for a script
type ScriptParameter struct {
	Name        string      `json:"name"`
	Type        string      `json:	ype"` // string, number, boolean, object, array
	Default     interface{} `json:"default,omitempty"`
	Required    bool        `json:"required"`
	Description string      `json:"description,omitempty"`
}

// Script represents a reusable JavaScript code snippet that can be executed in the workflow
type Script struct {
	ID          uuid.UUID         `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name        string            `json:"name" gorm:"not null;uniqueIndex" validate:"required,min=1,max=200"`
	Description string            `json:"description"`
	Code        string            `json:"code" gorm:"type:text;not null" validate:"required"`
	Parameters  []ScriptParameter `json:"parameters" gorm:"type:jsonb;default:'[]'"`
	ReturnType  string            `json:"return_type" gorm:"default:'any'"` // any, string, number, boolean, object, array
	IsActive    bool              `json:"is_active" gorm:"default:true"`
	IsSystem    bool              `json:"is_system" gorm:"default:false"` // System scripts cannot be modified
	Tags        string            `json:"tags" gorm:"type:varchar(500);default:''"`
	CreatedBy   string            `json:"created_by" gorm:"type:varchar(50);not null"`
	UpdatedBy   string            `json:"updated_by" gorm:"type:varchar(50);not null"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	DeletedAt   gorm.DeletedAt    `json:"-" gorm:"index"`

	// Relationships
	Creator *User `json:"creator,omitempty" gorm:"foreignKey:CreatedBy"`
	Updater *User `json:"updater,omitempty" gorm:"foreignKey:UpdatedBy"`
}

// TableName specifies the table name for the Script model
func (Script) TableName() string {
	return "scripts"
}

// BeforeCreate hook to set default values
func (s *Script) BeforeCreate(tx *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	s.CreatedAt = time.Now()
	s.UpdatedAt = time.Now()

	// Ensure parameters is never nil
	if s.Parameters == nil {
		s.Parameters = []ScriptParameter{}
	}

	return nil
}

// BeforeUpdate hook to update timestamps
func (s *Script) BeforeUpdate(tx *gorm.DB) error {
	s.UpdatedAt = time.Now()
	return nil
}
