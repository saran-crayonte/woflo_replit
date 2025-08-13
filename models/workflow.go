package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Workflow represents a workflow definition
// Frontend usage: Used in WorkflowManagement and WorkflowCanvas components
// WorkflowStatus represents the possible statuses of a workflow
type WorkflowStatus string

const (
	WorkflowStatusNew      WorkflowStatus = "new"
	WorkflowStatusDraft    WorkflowStatus = "draft"
	WorkflowStatusActive   WorkflowStatus = "active"
	WorkflowStatusInactive WorkflowStatus = "inactive"
	WorkflowStatusRunning  WorkflowStatus = "running"
	WorkflowStatusError    WorkflowStatus = "error"
	WorkflowStatusDeleted  WorkflowStatus = "deleted"
)

type Workflow struct {
	ID             uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name           string         `json:"name" gorm:"not null" validate:"required,min=1,max=200"`
	Description    *string        `json:"description"`
	Type           string         `json:"type" gorm:"type:varchar(50)"`
	Status         WorkflowStatus `json:"status" gorm:"type:varchar(20);default:'new'"`
	Favorite       bool           `json:"favorite" gorm:"default:false"`
	Tags           string         `json:"tags" gorm:"type:varchar(500);default:''"`
	Version        int            `json:"version" gorm:"default:1"`
	ApprovalTypeID *uuid.UUID     `json:"approval_type_id" gorm:"type:uuid;index"`
	CreatedBy      string         `json:"created_by" gorm:"type:varchar(50);not null"`
	UpdatedBy      string         `json:"updated_by" gorm:"type:varchar(50);not null"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`

	// Relationships
	Creator      *User                `json:"creator,omitempty" gorm:"foreignKey:CreatedBy"`
	Updater      *User                `json:"updater,omitempty" gorm:"foreignKey:UpdatedBy"`
	ApprovalType *ApprovalType        `json:"approval_type,omitempty" gorm:"foreignKey:ApprovalTypeID;references:ID"`
	Nodes        []WorkflowNode       `json:"nodes,omitempty" gorm:"foreignKey:WorkflowID"`
	Connections  []WorkflowConnection `json:"connections,omitempty" gorm:"foreignKey:WorkflowID"`
	//Executions   []WorkflowExecution  `json:"executions,omitempty" gorm:"foreignKey:WorkflowID"`

	// Computed fields (not stored in database)
	NodesCount int `json:"nodes_count" gorm:"-"`
}

// PortData represents a single port in a workflow node
// Ports represents either a single port or an array of ports
type Ports []PortData

// UnmarshalJSON handles both single port and array of ports
func (p *Ports) UnmarshalJSON(data []byte) error {
	// Try to unmarshal as array first
	var ports []PortData
	if err := json.Unmarshal(data, &ports); err == nil {
		*p = ports
		return nil
	}

	// If that fails, try to unmarshal as single port
	var port PortData
	if err := json.Unmarshal(data, &port); err != nil {
		return err
	}
	*p = []PortData{port}
	return nil
}

// Value implements the driver.Valuer interface
func (p Ports) Value() (driver.Value, error) {
	return json.Marshal(p)
}

// Scan implements the sql.Scanner interface
func (p *Ports) Scan(value interface{}) error {
	if value == nil {
		*p = Ports{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("failed to scan Ports value: %v", value)
	}
	return json.Unmarshal(b, p)
}

type PortData struct {
	ID   string `json:"id" gorm:"type:varchar(100);not null"`
	Name string `json:"name" gorm:"type:varchar(100);not null"`
	NodePositionJSON
}

// WorkflowNode represents a node in a workflow
// Frontend usage: Used in WorkflowCanvas and NodePalette components
type WorkflowNode struct {
	ID          uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	WorkflowID  uuid.UUID `json:"workflow_id" gorm:"type:uuid;not null"`
	Type        string    `json:"type" gorm:"not null"`
	Name        string    `json:"name" gorm:"not null"`
	Category    string    `json:"category" gorm:"not null"`
	X           float64   `json:"x" gorm:"not null"`
	Y           float64   `json:"y" gorm:"not null"`
	Width       float64   `json:"width" gorm:"not null"`
	Height      float64   `json:"height" gorm:"not null"`
	Data        JSONB     `json:"data" gorm:"type:jsonb"`
	InputPorts  Ports     `json:"input_ports" gorm:"type:jsonb"`
	OutputPorts Ports     `json:"output_ports" gorm:"type:jsonb"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// Relationships
	Workflow          *Workflow            `json:"workflow,omitempty" gorm:"foreignKey:WorkflowID"`
	SourceConnections []WorkflowConnection `json:"source_connections,omitempty" gorm:"foreignKey:SourceNodeID"`
	TargetConnections []WorkflowConnection `json:"target_connections,omitempty" gorm:"foreignKey:TargetNodeID"`
	//Executions        []NodeExecution      `json:"executions,omitempty" gorm:"foreignKey:NodeID"`
}

// WorkflowConnection represents a connection between workflow nodes
// Frontend usage: Used in WorkflowCanvas for node connections
type WorkflowConnection struct {
	ID             uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	WorkflowID     uuid.UUID `json:"workflow_id" gorm:"type:uuid;not null"`
	Name           string    `json:"name" gorm:"type:varchar(200)"`
	SourceNodeID   uuid.UUID `json:"source_node_id" gorm:"type:uuid;not null"`
	SourceNodePort string    `json:"source_node_port" gorm:"type:varchar(100);not null"`
	TargetNodeID   uuid.UUID `json:"target_node_id" gorm:"type:uuid;not null"`
	TargetNodePort string    `json:"target_node_port" gorm:"type:varchar(100);not null"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	// Relationships
	Workflow   *Workflow     `json:"workflow,omitempty" gorm:"foreignKey:WorkflowID"`
	SourceNode *WorkflowNode `json:"source_node,omitempty" gorm:"foreignKey:SourceNodeID"`
	TargetNode *WorkflowNode `json:"target_node,omitempty" gorm:"foreignKey:TargetNodeID"`
}

// WorkflowExecution represents an execution instance of a workflow
// Frontend usage: Used in WorkflowHistory component
//type WorkflowExecution struct {
//	ID          uuid.UUID           `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
//	WorkflowID  uuid.UUID           `json:"workflow_id" gorm:"type:uuid;not null"`
//	Status      string              `json:"status" gorm:"not null" validate:"oneof=pending running success failed stopped"`
//	StartedBy   *string             `json:"started_by" gorm:"type:varchar(50);default:null"`
//	StartedAt   time.Time           `json:"started_at"`
//	CompletedAt *time.Time          `json:"completed_at"`
//	Duration    *int64              `json:"duration"` // Duration in milliseconds
//	Input       ExecutionInputJSON  `json:"input" gorm:"type:jsonb"`
//	Output      ExecutionOutputJSON `json:"output" gorm:"type:jsonb"`
//	Error       *string             `json:"error"`
//	CreatedAt   time.Time           `json:"created_at"`
//	UpdatedAt   time.Time           `json:"updated_at"`
//
//	// Relationships
//	Workflow       *Workflow       `json:"workflow,omitempty" gorm:"foreignKey:WorkflowID"`
//	StartedByUser  *User           `json:"started_by_user,omitempty" gorm:"foreignKey:StartedBy"`
//	NodeExecutions []NodeExecution `json:"node_executions,omitempty" gorm:"foreignKey:WorkflowExecutionID"`
//}

// NodeExecution represents the execution of a specific node
// Frontend usage: Used in WorkflowHistory and execution monitoring
//type NodeExecution struct {
//	ID                  uuid.UUID         `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
//	WorkflowExecutionID uuid.UUID         `json:"workflow_execution_id" gorm:"type:uuid;not null"`
//	NodeID              uuid.UUID         `json:"node_id" gorm:"type:uuid;not null"`
//	Status              string            `json:"status" gorm:"not null" validate:"oneof=pending running success failed skipped"`
//	StartedAt           time.Time         `json:"started_at"`
//	CompletedAt         time.Time         `json:"completed_at"`
//	Duration            *int64            `json:"duration"` // Duration in milliseconds
//	Input               NodeExecutionJSON `json:"input" gorm:"type:jsonb"`
//	Output              NodeExecutionJSON `json:"output" gorm:"type:jsonb"`
//	Error               *string           `json:"error"`
//	RetryCount          int               `json:"retry_count" gorm:"default:0"`
//	CreatedAt           time.Time         `json:"created_at"`
//	UpdatedAt           time.Time         `json:"updated_at"`
//
//	// Relationships
//	WorkflowExecution *WorkflowExecution `json:"workflow_execution,omitempty" gorm:"foreignKey:WorkflowExecutionID"`
//	Node              *WorkflowNode      `json:"node,omitempty" gorm:"foreignKey:NodeID"`
//}

// NodePositionJSON represents the position of a node in the workflow canvas
type NodePositionJSON struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

//type JSONB map[string]interface{}

type ExecutionInputJSON map[string]interface{}

type ExecutionOutputJSON map[string]interface{}

type NodeExecutionJSON map[string]interface{}

// Implement driver.Valuer and sql.Scanner for JSONB support
func (np NodePositionJSON) Value() (driver.Value, error) {
	return json.Marshal(np)
}

func (np *NodePositionJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into NodePositionJSON", value)
	}
	return json.Unmarshal(bytes, np)
}

//func (nd JSONB) Value() (driver.Value, error) {
//	if nd == nil {
//		return nil, nil
//	}
//	return json.Marshal(nd)
//}

//func (nd *JSONB) Scan(value interface{}) error {
//	if value == nil {
//		return nil
//	}
//	bytes, ok := value.([]byte)
//	if !ok {
//		return fmt.Errorf("cannot scan %T into JSONB", value)
//	}
//	return json.Unmarshal(bytes, nd)
//}

func (ei ExecutionInputJSON) Value() (driver.Value, error) {
	if ei == nil {
		return nil, nil
	}
	return json.Marshal(ei)
}

func (ei *ExecutionInputJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into ExecutionInputJSON", value)
	}
	return json.Unmarshal(bytes, ei)
}

func (eo ExecutionOutputJSON) Value() (driver.Value, error) {
	if eo == nil {
		return nil, nil
	}
	return json.Marshal(eo)
}

func (eo *ExecutionOutputJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into ExecutionOutputJSON", value)
	}
	return json.Unmarshal(bytes, eo)
}

func (ne NodeExecutionJSON) Value() (driver.Value, error) {
	if ne == nil {
		return nil, nil
	}
	return json.Marshal(ne)
}

func (ne *NodeExecutionJSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into NodeExecutionJSON", value)
	}
	return json.Unmarshal(bytes, ne)
}

// BeforeCreate hooks
func (w *Workflow) BeforeCreate(tx *gorm.DB) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	return nil
}

func (wn *WorkflowNode) BeforeCreate(tx *gorm.DB) error {
	if wn.ID == uuid.Nil {
		wn.ID = uuid.New()
	}
	return nil
}

func (wc *WorkflowConnection) BeforeCreate(tx *gorm.DB) error {
	if wc.ID == uuid.Nil {
		wc.ID = uuid.New()
	}
	return nil
}

//	func (we *WorkflowExecution) BeforeCreate(tx *gorm.DB) error {
//		if we.ID == uuid.Nil {
//			we.ID = uuid.New()
//		}
//		return nil
//	}
//
//	func (ne *NodeExecution) BeforeCreate(tx *gorm.DB) error {
//		if ne.ID == uuid.Nil {
//			ne.ID = uuid.New()
//		}
//		return nil
//	}
//
// Helper methods
func (we *WorkflowExecution) CalculateDuration() {
	if we.StartedAt.IsZero() || we.CompletedAt == nil {
		return
	}
	duration := we.CompletedAt.Sub(we.StartedAt).Milliseconds()
	we.Duration = &duration
}

func (ne *NodeExecution) CalculateDuration() {
	if ne.StartedAt.IsZero() || ne.CompletedAt.IsZero() {
		return
	}
	duration := ne.CompletedAt.Sub(ne.StartedAt).Milliseconds()
	ne.Duration = &duration
}

// IsCompleted checks if the execution is in a completed state
//func (we *WorkflowExecution) IsCompleted() bool {
//	return we.Status == "success" || we.Status == "failed" || we.Status == "stopped"
//}

//func (ne *NodeExecution) IsCompleted() bool {
//	return ne.Status == "success" || ne.Status == "failed" || ne.Status == "skipped"
//}
