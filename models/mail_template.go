package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
	"time"
)

// MailTemplate represents an email template that can be used in email nodes
type MailTemplate struct {
	ID        string    `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name      string    `json:"name" gorm:"not null" validate:"required,min=1,max=200"`
	Body      string    `json:"body" gorm:"type:text;not null" validate:"required,min=1"`
	IsActive  bool      `json:"is_active" gorm:"default:true"`
	CreatedBy string    `json:"created_by" gorm:"type:varchar(50);not null"`
	UpdatedBy string    `json:"updated_by" gorm:"type:varchar(50);not null"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	Creator *User `json:"creator,omitempty" gorm:"foreignKey:CreatedBy"`
	Updater *User `json:"updater,omitempty" gorm:"foreignKey:UpdatedBy"`
}

// TableName specifies the table name for the MailTemplate model
func (MailTemplate) TableName() string {
	return "mail_templates"
}

// BeforeCreate hook to set default values
func (m *MailTemplate) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = uuid.New().String()
	}
	m.CreatedAt = time.Now()
	m.UpdatedAt = time.Now()
	return nil
}
