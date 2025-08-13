// models/execution_v2.go
package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkflowExecution represents an execution of a workflow
type WorkflowExecution struct {
	ID                uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkflowID        string         `gorm:"size:255;not null;index" json:"workflow_id"`
	Name              string         `gorm:"size:255" json:"name"`
	IsTest            bool           `gorm:"default:false" json:"is_test"`
	Status            string         `gorm:"size:50" json:"status"`
	Input             JSONB          `gorm:"type:jsonb" json:"input,omitempty"`
	Output            JSONB          `gorm:"type:jsonb" json:"output,omitempty"`
	Nodes             JSONARRAY      `gorm:"type:jsonb;default:'[]'" json:"nodes"` // Stores nodes as JSONB
	Connections       JSONARRAY      `gorm:"type:jsonb;default:'[]'" json:"connections"`
	StartedBy         string         `gorm:"size:50" json:"started_by"`
	StartedAt         time.Time      `json:"started_at"`
	CompletedAt       *time.Time     `json:"completed_at,omitempty"`
	Duration          *int64         `json:"duration"`
	Error             string         `gorm:"type:text" json:"error,omitempty"`
	CreatedAt         time.Time      `json:"created_at" gorm:"not null;default:now()"`
	UpdatedAt         time.Time      `json:"updated_at" gorm:"not null;default:now()"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
	PausedNodeID      uuid.UUID      `gorm:"size:255" json:"paused_node_id"`
	ApprovalRequestID string         `gorm:"size:255" json:"approval_request_id"`

	// WorkflowExecution has many WorkflowExecutionNodes
	NodeExecutions []NodeExecution `json:"nodes_executions,omitempty" gorm:"foreignKey:ExecutionID"`
}

// NodeExecutionV2 represents an execution of a node within a workflow
type NodeExecution struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkflowID  string         `gorm:"size:255;not null;index" json:"workflow_id"`
	ExecutionID uuid.UUID      `gorm:"type:uuid;not null;index" json:"execution_id"`
	NodeID      string         `gorm:"size:255;not null;index" json:"node_id"`
	NodeName    string         `gorm:"size:255;not null" json:"node_name"`
	NodeType    string         `gorm:"size:100;not null" json:"node_type"`
	Sequence    int            `gorm:"not null" json:"sequence"`
	IsTest      bool           `gorm:"default:false" json:"is_test"`
	Status      *string        `gorm:"size:50" json:"status"`
	Input       JSONB          `gorm:"type:jsonb" json:"input,omitempty"`
	Output      JSONB          `gorm:"type:jsonb" json:"output,omitempty"`
	Error       string         `gorm:"type:text" json:"error,omitempty"`
	StartedAt   time.Time      `json:"started_at"`
	CompletedAt time.Time      `json:"completed_at,omitempty"`
	Duration    *int64         `json:"duration_ms,omitempty"`
	CreatedAt   time.Time      `json:"created_at" gorm:"not null;default:now()"`
	UpdatedAt   time.Time      `json:"updated_at" gorm:"not null;default:now()"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`

	// NodeExecutionV2 has many WorkflowExecutionNodes
	WorkflowExecution *WorkflowExecution `json:"workflow_execution,omitempty" gorm:"foreignKey:ExecutionID"`
}

// TableName specifies the table name for NodeExecutionV2
func (NodeExecution) TableName() string {
	return "node_executions"
}

// TableName specifies the table name for WorkflowExecution
func (WorkflowExecution) TableName() string {
	return "workflow_executions"
}

type JSONB map[string]interface{}
type JSONARRAY []interface{}

// Value implements the driver.Valuer interface
func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface
func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("failed to unmarshal JSONB value: %v", value)
	}

	result := make(JSONB)
	if err := json.Unmarshal(bytes, &result); err != nil {
		return err
	}
	*j = result
	return nil
}

func (j JSONARRAY) Value() (driver.Value, error) {
	return json.Marshal(j)
}

func (j *JSONARRAY) Scan(value interface{}) error {
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("Failed to unmarshal JSONARRAY value: %v", value)
	}
	return json.Unmarshal(bytes, j)
}

func JSONARRAYConvertor(data interface{}) (JSONARRAY, error) {
	var dataJSONB JSONARRAY
	if data != nil {
		// Marshal input to JSON then unmarshal to map
		b, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal input: %w", err)
		}
		var m []interface{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("failed to unmarshal input to map: %w", err)
		}
		dataJSONB = m
	}
	return dataJSONB, nil
}

func JSONBConvertor(data interface{}) (JSONB, error) {
	var dataJSONB JSONB
	if data != nil {
		// Marshal input to JSON then unmarshal to map
		b, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal input: %w", err)
		}
		var m map[string]interface{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("failed to unmarshal input to map: %w", err)
		}
		dataJSONB = m
	}
	return dataJSONB, nil
}
