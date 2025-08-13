package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Webhook represents a webhook configuration in the database
type Webhook struct {
	ID           uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	NodeID       uuid.UUID `json:"node_id" gorm:"type:uuid;not null;uniqueIndex"`
	WorkflowID   uuid.UUID `json:"workflow_id" gorm:"type:uuid;not null;Index"`
	URL          string    `json:"url" gorm:"not null"`
	Path         string    `json:"path" gorm:"not null"`
	Method       string    `json:"method" gorm:"not null"`
	AuthType     string    `json:"auth_type" gorm:"not null"`
	CredentialID string    `json:"credential_id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	// Relationships
	Node *WorkflowNode `json:"node,omitempty" gorm:"foreignKey:NodeID;constraint:OnDelete:CASCADE"`
}

// TableName specifies the table name for the Webhook model
func (Webhook) TableName() string {
	return "webhooks"
}

// BeforeCreate hooks
func (w *Webhook) BeforeCreate(tx *gorm.DB) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	return nil
}
