package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"strings"
	"time"
)

// Credential represents stored credentials for external services
// Frontend usage: Used in CredentialManagement component
type Credential struct {
	ID          uuid.UUID            `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name        string               `json:"name" gorm:"not null" validate:"required,min=1,max=100"`
	Description *string              `json:"description"`
	Type        string               `json:"type" gorm:"not null" validate:"oneof=api_key oauth2 basic_auth database smtp webhook custom header_auth jwt_auth bearer_token"`
	Config      CredentialConfigJSON `json:"config" gorm:"type:jsonb"`
	IsActive    bool                 `json:"is_active" gorm:"default:true"`
	CreatedBy   string               `json:"created_by" gorm:"type:varchar(50);not null"`
	UpdatedBy   string               `json:"updated_by" gorm:"type:varchar(50);not null"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`

	// Relationships
	Creator *User `json:"creator,omitempty" gorm:"foreignKey:CreatedBy"`
	Updater *User `json:"updater,omitempty" gorm:"foreignKey:UpdatedBy"`
}

// AuditLog represents audit trail for all system actions
// Frontend usage: Used in WorkflowHistory and system monitoring
type AuditLog struct {
	ID         uuid.UUID        `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID     *string          `json:"user_id" gorm:"type:varchar(50)"`
	Action     string           `json:"action" gorm:"not null"`
	Resource   string           `json:"resource" gorm:"not null"`
	ResourceID *uuid.UUID       `json:"resource_id" gorm:"type:uuid"`
	Details    AuditDetailsJSON `json:"details" gorm:"type:jsonb"`
	IPAddress  *string          `json:"ip_address"`
	UserAgent  *string          `json:"user_agent"`
	CreatedAt  time.Time        `json:"created_at"`

	// Relationships
	//User *User `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

// UserSession represents user authentication sessions
// Frontend usage: Used for session management and security
type UserSession struct {
	ID        uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID    string    `json:"user_id" gorm:"type:varchar(50);not null"`
	Token     string    `json:"token" gorm:"uniqueIndex;not null"`
	ExpiresAt time.Time `json:"expires_at" gorm:"not null"`
	IsActive  bool      `json:"is_active" gorm:"default:true"`
	IPAddress *string   `json:"ip_address"`
	UserAgent *string   `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Relationships
	User *User `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

// Custom JSON types
type CredentialConfigJSON map[string]interface{}

type AuditDetailsJSON map[string]interface{}

// Implement driver.Valuer and sql.Scanner for JSONB support
func (cc CredentialConfigJSON) Value() (driver.Value, error) {
	if cc == nil {
		return nil, nil
	}
	return json.Marshal(cc)
}

func (cc *CredentialConfigJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into CredentialConfigJSON", value)
	}
	return json.Unmarshal(bytes, cc)
}

func (ad AuditDetailsJSON) Value() (driver.Value, error) {
	if ad == nil {
		return nil, nil
	}
	return json.Marshal(ad)
}

func (ad *AuditDetailsJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into AuditDetailsJSON", value)
	}
	return json.Unmarshal(bytes, ad)
}

// BeforeCreate hooks
func (c *Credential) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}

func (al *AuditLog) BeforeCreate(tx *gorm.DB) error {
	if al.ID == uuid.Nil {
		al.ID = uuid.New()
	}
	return nil
}

func (us *UserSession) BeforeCreate(tx *gorm.DB) error {
	if us.ID == uuid.Nil {
		us.ID = uuid.New()
	}
	return nil
}

// Helper methods
func (us *UserSession) IsExpired() bool {
	return time.Now().After(us.ExpiresAt)
}

func (us *UserSession) IsValid() bool {
	return us.IsActive && !us.IsExpired()
}

// Credential security helpers
func (c *Credential) MaskSensitiveData() {
	if c.Config == nil {
		return
	}

	// List of sensitive field names to mask
	sensitiveFields := []string{
		"password", "secret", "key", "token", "api_key",
		"client_secret", "private_key", "access_token", "refresh_token",
	}

	for _, field := range sensitiveFields {
		if value, exists := c.Config[field]; exists {
			if str, ok := value.(string); ok && len(str) > 0 {
				// Mask all but first and last 2 characters
				if len(str) <= 4 {
					c.Config[field] = "****"
				} else {
					masked := str[:2] + strings.Repeat("*", len(str)-4) + str[len(str)-2:]
					c.Config[field] = masked
				}
			}
		}
	}
}

// Helper function for audit logging
func CreateAuditLog(db *gorm.DB, userID *string, action, resource string, resourceID *uuid.UUID, details map[string]interface{}, ipAddress, userAgent *string) error {
	logEntry := AuditLog{
		UserID:     userID,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Details:    details,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
	}

	result := db.Create(&logEntry)
	return result.Error
}
