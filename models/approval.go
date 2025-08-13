package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"github.com/lib/pq"
	"gorm.io/datatypes"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ApprovalType represents different types of approvals
// Frontend usage: Used in ApprovalConfiguration and ApprovalRequestForm components
type ApprovalType struct {
	ID          uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name        string         `json:"name" gorm:"not null" validate:"required,min=1,max=100"`
	Description string         `json:"description"`
	Label       string         `json:"label"`
	Icon        string         `json:"icon"`
	Color       string         `json:"color"`
	Settings    datatypes.JSON `json:"settings" gorm:"type:jsonb"`
	IsActive    bool           `json:"is_active"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`

	// Relationships
	Fields           []ApprovalField   `json:"fields,omitempty" gorm:"foreignKey:ApprovalTypeID"`
	ApprovalLevels   []ApprovalLevel   `json:"approval_levels,omitempty" gorm:"foreignKey:ApprovalTypeID"`
	ApprovalRequests []ApprovalRequest `json:"approval_requests,omitempty" gorm:"foreignKey:ApprovalTypeID"`
	Workflows        []Workflow        `json:"workflows,omitempty" gorm:"foreignKey:ApprovalTypeID"`
}

// ApprovalField represents form fields for approval types
// Frontend usage: Used in ApprovalRequestForm for dynamic form generation
type ApprovalField struct {
	ID                uuid.UUID           `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ApprovalTypeID    uuid.UUID           `json:"approval_type_id" gorm:"type:uuid;not null"`
	Name              string              `json:"name" gorm:"not null"`
	Type              string              `json:"type" gorm:"not null" validate:"oneof=text textarea number date select file checkbox radio table amount"`
	Required          bool                `json:"required" gorm:"default:false"`
	Label             string              `json:"label" gorm:"not null"`
	Placeholder       string              `json:"placeholder"`
	FileType          string              `json:"file_type" gorm:"type:varchar(100)"`
	AmountType        string              `json:"amount_type" gorm:"type:varchar(100)"`
	TableData         datatypes.JSON      `json:"table_data" gorm:"type:jsonb"`
	MultiFile         bool                `json:"multi_file" gorm:"default:false"`
	Options           pq.StringArray      `json:"options" gorm:"type:text[]"`
	DisplayField      bool                `json:"display_field" gorm:"default:false"`
	DefaultFieldValue string              `json:"default_value" gorm:"type:varchar(100)"`
	DisableField      bool                `json:"disable_field" gorm:"default:false"`
	Validation        FieldValidationJSON `json:"validation" gorm:"type:jsonb"`
	Order             int                 `json:"order" gorm:"default:0"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`

	// Relationships
	ApprovalType *ApprovalType `json:"approval_type,omitempty" gorm:"foreignKey:ApprovalTypeID"`
}

// ApprovalLevel represents approval hierarchy levels
// Frontend usage: Used in ApprovalConfiguration for setting up approval workflows
type ApprovalLevel struct {
	ID             uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ApprovalTypeID uuid.UUID `json:"approval_type_id" gorm:"type:uuid;not null"`
	Name           string    `json:"name" gorm:"not null"`
	Level          int       `json:"level" gorm:"not null"`
	ApproverType   string    `json:"approver_type" gorm:"not null" validate:"oneof=role user department-manager multi-user"`
	ApproverValue  string    `json:"approver_value" gorm:"not null"`
	Required       bool      `json:"required" gorm:"default:true"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	// Relationships
	ApprovalType *ApprovalType `json:"approval_type,omitempty" gorm:"foreignKey:ApprovalTypeID"`
}

// ApprovalRequest represents a submitted approval request
// Frontend usage: Used in ApprovalManagement, ApprovalDetail, and ApprovalRequestForm components
type ApprovalRequest struct {
	ID               uuid.UUID               `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ApprovalTypeID   uuid.UUID               `json:"approval_type_id" gorm:"type:uuid;not null"`
	RequesterID      string                  `json:"requester_id" gorm:"type:varchar(50);not null"`
	RequestType      string                  `json:"request_type" validate:"oneof=user-created system-created"`
	Title            string                  `json:"title" gorm:"not null"`
	Description      string                  `json:"description"`
	Status           string                  `json:"status" gorm:"not null;default:'pending'" validate:"oneof=pending approved rejected in_progress"`
	Priority         string                  `json:"priority,omitempty" gorm:"not null;default:'medium'" validate:"oneof=low medium high urgent"`
	DueDate          *time.Time              `json:"due_date"`
	DueDays          int                     `json:"due_days"`
	Data             ApprovalRequestDataJSON `json:"data,omitempty" gorm:"type:jsonb"`
	CurrentLevel     int                     `json:"current_level" gorm:"default:1"`
	CreatedAt        time.Time               `json:"created_at"`
	UpdatedAt        time.Time               `json:"updated_at"`
	ApprovalTypes    string                  `json:"approval_types" gorm:"type:varchar(100)"`
	ApprovalRule     string                  `json:"approval_rule" gorm:"type:varchar(100)"`
	MinApprovalCount int                     `json:"min_approval_count" gorm:"default:1"`
	NodeID           string                  `json:"node_id" gorm:"type:varchar(50)"`
	ApprovedBy       pq.StringArray          `json:"approved_by" gorm:"type:text[]"`
	RejectedBy       pq.StringArray          `json:"rejected_by" gorm:"type:text[]"`

	// Relationships
	ApprovalType *ApprovalType         `json:"approval_type,omitempty" gorm:"foreignKey:ApprovalTypeID"`
	Requester    *User                 `json:"requester,omitempty" gorm:"foreignKey:RequesterID"`
	Approvers    []User                `json:"approvers" gorm:"many2many:approval_request_approvers;joinForeignKey:approval_request_id;joinReferences:user_id"`
	Actions      []ApprovalAction      `json:"actions" gorm:"foreignKey:ApprovalRequestID"`
	Files        []ApprovalRequestFile `json:"files" gorm:"foreignKey:ApprovalRequestID"`
}

// ApprovalAction represents actions taken on approval requests
// Frontend usage: Used in ApprovalDetail for showing approval history
type ApprovalAction struct {
	ID                uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ApprovalRequestID uuid.UUID `json:"approval_request_id" gorm:"type:uuid;not null"`
	UserID            string    `json:"user_id" gorm:"type:varchar(50);not null"`
	Action            string    `json:"action" gorm:"not null" validate:"oneof=approve reject request_changes comment did_not_respond"`
	Comment           *string   `json:"comment"`
	Level             int       `json:"level" gorm:"not null"`
	NodeID            string    `json:"node_id" gorm:"type:varchar(50)"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	// Relationships
	ApprovalRequest *ApprovalRequest `json:"approval_request,omitempty" gorm:"foreignKey:ApprovalRequestID"`
	User            *User            `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

// ApprovalRequestFile represents files attached to approval requests
// Frontend usage: Used in ApprovalRequestForm and ApprovalDetail for file uploads
type ApprovalRequestFile struct {
	ID                uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ApprovalRequestID uuid.UUID `json:"approval_request_id" gorm:"type:uuid;not null"`
	FileName          string    `json:"file_name" gorm:"not null"`
	OriginalName      string    `json:"original_name" gorm:"not null"`
	FilePath          string    `json:"file_path" gorm:"not null"`
	FileSize          int64     `json:"file_size" gorm:"not null"`
	MimeType          string    `json:"mime_type" gorm:"not null"`
	UploadedBy        string    `json:"uploaded_by" gorm:"type:varchar(50);not null"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	// Relationships
	ApprovalRequest *ApprovalRequest `json:"approval_request,omitempty" gorm:"foreignKey:ApprovalRequestID"`
	UploadedByUser  *User            `json:"uploaded_by_user,omitempty" gorm:"foreignKey:UploadedBy"`
}

// Custom JSON types
type FieldValidationJSON struct {
	Min       *int     `json:"min,omitempty"`
	Max       *int     `json:"max,omitempty"`
	MinLength *int     `json:"min_length,omitempty"`
	MaxLength *int     `json:"max_length,omitempty"`
	Pattern   *string  `json:"pattern,omitempty"`
	Required  *bool    `json:"required,omitempty"`
	FileTypes []string `json:"file_types,omitempty"`
	MaxSize   *int64   `json:"max_size,omitempty"`
}

type ApprovalRequestDataJSON map[string]interface{}

// Implement driver.Valuer and sql.Scanner for JSONB support
func (fv FieldValidationJSON) Value() (driver.Value, error) {
	return json.Marshal(fv)
}

func (fv *FieldValidationJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into FieldValidationJSON", value)
	}
	return json.Unmarshal(bytes, fv)
}

func (ard ApprovalRequestDataJSON) Value() (driver.Value, error) {
	if ard == nil {
		return nil, nil
	}
	return json.Marshal(ard)
}

func (ard *ApprovalRequestDataJSON) Scan(value interface{}) error {
	if value == nil {
		*ard = ApprovalRequestDataJSON{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into ApprovalRequestDataJSON", value)
	}
	return json.Unmarshal(bytes, ard)
}

// BeforeCreate hooks
func (at *ApprovalType) BeforeCreate(tx *gorm.DB) error {
	if at.ID == uuid.Nil {
		at.ID = uuid.New()
	}
	return nil
}

func (af *ApprovalField) BeforeCreate(tx *gorm.DB) error {
	if af.ID == uuid.Nil {
		af.ID = uuid.New()
	}
	return nil
}

func (al *ApprovalLevel) BeforeCreate(tx *gorm.DB) error {
	if al.ID == uuid.Nil {
		al.ID = uuid.New()
	}
	return nil
}

func (ar *ApprovalRequest) BeforeCreate(tx *gorm.DB) error {
	if ar.ID == uuid.Nil {
		ar.ID = uuid.New()
	}
	return nil
}

func (aa *ApprovalAction) BeforeCreate(tx *gorm.DB) error {
	if aa.ID == uuid.Nil {
		aa.ID = uuid.New()
	}
	return nil
}

func (arf *ApprovalRequestFile) BeforeCreate(tx *gorm.DB) error {
	if arf.ID == uuid.Nil {
		arf.ID = uuid.New()
	}
	return nil
}

// Helper methods
func (ar *ApprovalRequest) IsCompleted() bool {
	return ar.Status == "approved" || ar.Status == "rejected" || ar.Status == "cancelled"
}

func (r *ApprovalRequest) CanBeApprovedBy(userID string, db *gorm.DB) bool {
	// Check if the user is in the current level's approvers
	var count int64
	db.Model(&User{}).
		Joins("JOIN approval_request_approvers ON approval_request_approvers.user_id = users.id").
		Where("approval_request_approvers.approval_request_id = ? AND users.id = ?", r.ID, userID).
		Count(&count)

	return count > 0
}

func (ar *ApprovalRequest) GetCurrentApprovers(db *gorm.DB) []User {
	var approvers []User
	db.Table("users").
		Joins("JOIN approval_request_approvers ON users.id = approval_request_approvers.user_id").
		Where("approval_request_approvers.approval_request_id = ?", ar.ID).
		Find(&approvers)

	return approvers
}

func (r *ApprovalRequest) HasUserActed(userID string, db *gorm.DB) bool {
	var count int64
	db.Model(&ApprovalAction{}).
		Where("approval_request_id = ? AND user_id = ?", r.ID, userID).
		Count(&count)

	return count > 0
}
