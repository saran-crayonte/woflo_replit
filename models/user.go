package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lib/pq"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User represents a user in the system
// Frontend usage: Used in OrganizationalStructure component and authentication
// UserType defines the type of user in the system
type UserType string

const (
	UserTypeAdmin     UserType = "admin"
	UserTypeDeveloper UserType = "developer"
	UserTypeNormal    UserType = "normal"
)

// User represents a user in the system
// Frontend usage: Used in OrganizationalStructure component and authentication
type User struct {
	ID           string         `json:"id" gorm:"type:varchar(50);primaryKey"`
	Name         string         `json:"name" gorm:"not null" validate:"required,min=2,max=100"`
	Email        string         `json:"email" gorm:"uniqueIndex;not null" validate:"required,email"`
	UserType     UserType       `json:"user_type" gorm:"type:varchar(20)" validate:"oneof=admin developer normal"`
	Password     string         `json:"-" gorm:"not null"`
	EmployeeID   *string        `json:"employee_id" gorm:"uniqueIndex"`
	DepartmentID *string        `json:"department_id" gorm:"type:varchar(50)"`
	RoleIDs      pq.StringArray `json:"role_ids" gorm:"type:text[]"`
	ManagerID    *string        `json:"manager_id" gorm:"type:varchar(50);constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	Status       string         `json:"status" gorm:"default:'active'" validate:"oneof=active inactive pending"`
	Avatar       *string        `json:"avatar"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`

	// Relationships
	Department *Department `json:"department,omitempty" gorm:"foreignKey:DepartmentID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	//Manager       *User       `json:"manager,omitempty" gorm:"foreignKey:ManagerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
	DirectReports []User `json:"direct_reports" gorm:"foreignKey:ManagerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`

	// Workflow relationships
	CreatedWorkflows []Workflow `json:"created_workflows,omitempty" gorm:"foreignKey:CreatedBy"`
	UpdatedWorkflows []Workflow `json:"updated_workflows,omitempty" gorm:"foreignKey:UpdatedBy"`

	// Approval relationships
	ApprovalRequests  []ApprovalRequest `json:"approval_requests,omitempty" gorm:"foreignKey:RequesterID"`
	AssignedApprovals []ApprovalRequest `json:"assigned_approvals,omitempty" gorm:"many2many:approval_request_approvers"`
	ApprovalActions   []ApprovalAction  `json:"approval_actions,omitempty" gorm:"foreignKey:UserID"`

	// Audit relationships
	//AuditLogs    []AuditLog    `json:"audit_logs,omitempty" gorm:"foreignKey:UserID"`
	UserSessions []UserSession `json:"user_sessions,omitempty" gorm:"foreignKey:UserID"`
}

// Department represents organizational departments
// Frontend usage: Used in OrganizationalStructure component for department hierarchy
type Department struct {
	ID          string         `json:"id" gorm:"type:varchar(50);primaryKey"`
	Name        string         `json:"name" gorm:"not null" validate:"required,min=2,max=100"`
	Description string         `json:"description"`
	ParentID    *string        `json:"parent_id" gorm:"type:varchar(50)"`
	ManagersID  pq.StringArray `json:"managers_id" gorm:"type:text[]"`
	Level       int            `json:"level" gorm:"not null"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	UserCount   int            `json:"user_count" gorm:"-"`

	// Relationships
	Parent   *Department   `json:"parent,omitempty" gorm:"foreignKey:ParentID"`
	Children []*Department `json:"children,omitempty" gorm:"foreignKey:ParentID"`
	//Manager  *User         `json:"manager,omitempty" gorm:"foreignKey:ManagerID;references:ID"`
	Users []User `json:"users,omitempty" gorm:"foreignKey:DepartmentID"`
	Roles []Role `json:"roles,omitempty" gorm:"foreignKey:DepartmentID"`
}

// Role represents user roles with permissions and approval capabilities
// Frontend usage: Used in OrganizationalStructure component and approval workflows
type Role struct {
	ID             string              `json:"id" gorm:"type:varchar(50);primaryKey"`
	Name           string              `json:"name" gorm:"not null" validate:"required,min=2,max=100"`
	Description    string              `json:"description"`
	DepartmentID   *string             `json:"department_id" gorm:"type:varchar(50)"`
	Level          int                 `json:"level" gorm:"not null"`
	Permissions    pq.StringArray      `json:"permissions" gorm:"type:text[]"`
	CanApprove     bool                `json:"can_approve" gorm:"default:false"`
	ApprovalLimits *ApprovalLimitsJSON `json:"approval_limits" gorm:"type:jsonb"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
	UserCount      int                 `json:"user_count" gorm:"-"`

	// Relationships
	Department *Department `json:"department,omitempty" gorm:"foreignKey:DepartmentID"`
	Users      []User      `json:"users" gorm:"many2many:user_roles;"`
}

// ApprovalLimitsJSON represents approval limits for roles
type ApprovalLimitsJSON struct {
	MaxAmount  *float64 `json:"max_amount,omitempty"`
	Currency   *string  `json:"currency,omitempty"`
	Categories []string `json:"categories,omitempty"`
}

// Scan implements the sql.Scanner interface
func (a *ApprovalLimitsJSON) Scan(value interface{}) error {
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("failed to scan ApprovalLimitsJSON: expected []byte, got %T", value)
	}
	return json.Unmarshal(bytes, a)
}

// Value implements the driver.Valuer interface
func (a ApprovalLimitsJSON) Value() (driver.Value, error) {
	return json.Marshal(a)
}

// BeforeCreate sets the ID before creating if not set
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.New().String()
	}
	return nil
}

func (d *Department) BeforeCreate(tx *gorm.DB) error {
	if d.ID == "" {
		d.ID = uuid.New().String()
	}
	return nil
}

func (r *Role) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	return nil
}

// GetDirectReportsCount returns the number of direct reports for a user
func (u *User) GetDirectReportsCount(db *gorm.DB) int64 {
	var count int64
	db.Model(&User{}).Where("manager_id = ?", u.ID).Count(&count)
	return count
}

// IsManager checks if the user is a manager
func (u *User) IsManager(db *gorm.DB) bool {
	return u.GetDirectReportsCount(db) > 0
}

// HasAdminAccess checks if the user has admin or developer access
func (u *User) HasAdminAccess() bool {
	return u.UserType == UserTypeAdmin || u.UserType == UserTypeDeveloper
}

// CanApproveAmount checks if the user can approve a specific amount
//func (u *User) CanApproveAmount(db *gorm.DB, amount float64, currency string) bool {
//	if u.Role == nil {
//		db.Preload("Role").First(u, "id = ?", u.ID)
//	}
//
//	if u.Role == nil || !u.Role.CanApprove || u.Role.ApprovalLimits == nil {
//		return false
//	}
//
//	limits := u.Role.ApprovalLimits
//
//	// Check if there's a max amount and currency matches
//	if limits.MaxAmount != nil && limits.Currency != nil && *limits.Currency == currency {
//		return amount <= *limits.MaxAmount
//	}
//
//	// If no specific limits, check if role has approval capability
//	return u.Role.CanApprove
//}
