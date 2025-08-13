package handlers

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"woflo/models"
)

// WorkflowTriggerManager manages automatic triggering of workflows based on their trigger nodes
type WorkflowTriggerManager struct {
	db               *gorm.DB
	logger           *slog.Logger
	executionHandler *ExecutionHandler
	webhookHandler   *WebhookHandler
	activeWorkflows  map[uuid.UUID]*WorkflowTriggerInfo
	mutex            sync.RWMutex
}

// WorkflowTriggerInfo holds information about an active workflow's triggers
type WorkflowTriggerInfo struct {
	WorkflowID       uuid.UUID
	WebhookTriggers  []WebhookTriggerInfo
	ScheduleTriggers []ScheduleTriggerInfo
}

// WebhookTriggerInfo holds webhook trigger information
type WebhookTriggerInfo struct {
	NodeID      uuid.UUID
	WebhookPath string
	WebhookData *models.WebhookNodeData
}

// ScheduleTriggerInfo holds scheduler trigger information
type ScheduleTriggerInfo struct {
	NodeID        uuid.UUID
	SchedulerData *models.SchedulerNodeData
}

// NewWorkflowTriggerManager creates a new workflow trigger manager
func NewWorkflowTriggerManager(db *gorm.DB, executionHandler *ExecutionHandler, webhookHandler *WebhookHandler) *WorkflowTriggerManager {
	return &WorkflowTriggerManager{
		db:               db,
		logger:           slog.Default().With("component", "workflow_trigger_manager"),
		executionHandler: executionHandler,
		webhookHandler:   webhookHandler,
		activeWorkflows:  make(map[uuid.UUID]*WorkflowTriggerInfo),
	}
}

// StartWorkflowTriggers activates triggers for a workflow when it becomes active
func (wtm *WorkflowTriggerManager) StartWorkflowTriggers(workflowID uuid.UUID) error {
	wtm.mutex.Lock()
	defer wtm.mutex.Unlock()

	wtm.logger.Info("Starting workflow triggers", "workflow_id", workflowID)

	// Get the workflow with its nodes
	var workflow models.Workflow
	if err := wtm.db.Preload("Nodes").First(&workflow, "id = ?", workflowID).Error; err != nil {
		wtm.logger.Error("Failed to load workflow", "workflow_id", workflowID, "error", err)
		return fmt.Errorf("failed to load workflow: %w", err)
	}

	// Check if workflow is active
	if workflow.Status != models.WorkflowStatusActive {
		wtm.logger.Warn("Workflow is not active", "workflow_id", workflowID, "status", workflow.Status)
		return fmt.Errorf("workflow is not active")
	}

	triggerInfo := &WorkflowTriggerInfo{
		WorkflowID: workflowID,
	}

	// Process each node to find triggers
	for _, node := range workflow.Nodes {
		switch node.Type {
		case "webhook":
			if err := wtm.setupWebhookTrigger(workflowID, &node, triggerInfo); err != nil {
				wtm.logger.Error("Failed to setup webhook trigger",
					"workflow_id", workflowID,
					"node_id", node.ID,
					"error", err)
				continue
			}

		case "scheduler", "schedule":
			if err := wtm.setupSchedulerTrigger(workflowID, &node, triggerInfo); err != nil {
				wtm.logger.Error("Failed to setup scheduler trigger",
					"workflow_id", workflowID,
					"node_id", node.ID,
					"error", err)
				continue
			}
		}
	}

	// Store the trigger info
	wtm.activeWorkflows[workflowID] = triggerInfo

	wtm.logger.Info("Workflow triggers started successfully",
		"workflow_id", workflowID,
		"webhook_triggers", len(triggerInfo.WebhookTriggers),
		"scheduler_triggers", len(triggerInfo.ScheduleTriggers))

	return nil
}

// StopWorkflowTriggers deactivates triggers for a workflow when it becomes inactive
func (wtm *WorkflowTriggerManager) StopWorkflowTriggers(workflowID uuid.UUID) error {
	wtm.mutex.Lock()
	defer wtm.mutex.Unlock()

	wtm.logger.Info("Stopping workflow triggers", "workflow_id", workflowID)

	triggerInfo, exists := wtm.activeWorkflows[workflowID]
	if !exists {
		wtm.logger.Warn("No active triggers found for workflow", "workflow_id", workflowID)
		return nil
	}

	// Stop scheduler triggers
	for _, scheduleTrigger := range triggerInfo.ScheduleTriggers {
		RemoveScheduler(scheduleTrigger.NodeID.String())
		wtm.logger.Debug("Removed scheduler trigger",
			"workflow_id", workflowID,
			"node_id", scheduleTrigger.NodeID)
	}

	// Webhook triggers are handled by the webhook handler automatically
	// when the workflow status changes, but we can log them here
	for _, webhookTrigger := range triggerInfo.WebhookTriggers {
		wtm.logger.Debug("Webhook trigger will be deactivated",
			"workflow_id", workflowID,
			"node_id", webhookTrigger.NodeID,
			"path", webhookTrigger.WebhookPath)
	}

	// Remove from active workflows
	delete(wtm.activeWorkflows, workflowID)

	wtm.logger.Info("Workflow triggers stopped successfully", "workflow_id", workflowID)
	return nil
}

// setupWebhookTrigger sets up webhook trigger for a workflow
func (wtm *WorkflowTriggerManager) setupWebhookTrigger(workflowID uuid.UUID, node *models.WorkflowNode, triggerInfo *WorkflowTriggerInfo) error {
	// Parse webhook node data
	nodeDataJSON, err := json.Marshal(node.Data)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook node data: %w", err)
	}

	var webhookData models.WebhookNodeData
	if err := json.Unmarshal(nodeDataJSON, &webhookData); err != nil {
		return fmt.Errorf("failed to parse webhook node data: %w", err)
	}

	// Validate webhook data
	if err := webhookData.Validate(); err != nil {
		return fmt.Errorf("invalid webhook configuration: %w", err)
	}

	// Add to trigger info
	triggerInfo.WebhookTriggers = append(triggerInfo.WebhookTriggers, WebhookTriggerInfo{
		NodeID:      node.ID,
		WebhookPath: webhookData.Path,
		WebhookData: &webhookData,
	})

	wtm.logger.Debug("Setup webhook trigger",
		"workflow_id", workflowID,
		"node_id", node.ID,
		"path", webhookData.Path)

	return nil
}

// setupSchedulerTrigger sets up scheduler trigger for a workflow
func (wtm *WorkflowTriggerManager) setupSchedulerTrigger(workflowID uuid.UUID, node *models.WorkflowNode, triggerInfo *WorkflowTriggerInfo) error {
	// Parse scheduler node data
	nodeDataJSON, err := json.Marshal(node.Data)
	if err != nil {
		return fmt.Errorf("failed to marshal scheduler node data: %w", err)
	}

	var schedulerData models.SchedulerNodeData
	if err := json.Unmarshal(nodeDataJSON, &schedulerData); err != nil {
		return fmt.Errorf("failed to parse scheduler node data: %w", err)
	}

	// Validate scheduler data
	if err := schedulerData.Validate(); err != nil {
		return fmt.Errorf("invalid scheduler configuration: %w", err)
	}

	// Schedule the job using the existing scheduler
	//if err := ScheduleJob(node.ID.String(), &schedulerData, false); err != nil {
	//	return fmt.Errorf("failed to schedule job: %w", err)
	//}

	// Add to trigger info
	triggerInfo.ScheduleTriggers = append(triggerInfo.ScheduleTriggers, ScheduleTriggerInfo{
		NodeID:        node.ID,
		SchedulerData: &schedulerData,
	})

	wtm.logger.Debug("Setup scheduler trigger",
		"workflow_id", workflowID,
		"node_id", node.ID,
		"scheduler_type", schedulerData.SchedulerType)

	return nil
}

// TriggerWorkflowFromWebhook triggers a workflow execution from a webhook call
func (wtm *ExecutionHandler) TriggerWorkflowFromWebhook(workflowID uuid.UUID, nodeID uuid.UUID, webhookData interface{}, user string) error {
	wtm.logger.Info("Triggering workflow from webhook",
		"workflow_id", workflowID,
		"node_id", nodeID)

	// Prepare input data for the workflow execution
	//input := models.JSONB{
	//	"trigger_type": "webhook",
	//	"trigger_node": nodeID.String(),
	//	"webhook_data": webhookData,
	//	"triggered_at": time.Now().Format(time.RFC3339),
	//}
	// interface{} to models.JSONB
	inputJSON, err := json.Marshal(webhookData)
	if err != nil {
		return fmt.Errorf("failed to marshal input data: %w", err)
	}

	var inputJSONB models.JSONB
	if err := json.Unmarshal(inputJSON, &inputJSONB); err != nil {
		return fmt.Errorf("failed to unmarshal input data: %w", err)
	}

	//h := NewExecutionHandler(slog.Default())

	// Execute the workflow starting from the webhook node
	if err := runWorkflow(workflowID, user, nodeID, inputJSONB, wtm, nil); err != nil {
		wtm.logger.Error("Failed to execute workflow from webhook",
			"workflow_id", workflowID,
			"node_id", nodeID,
			"error", err)
		return fmt.Errorf("failed to execute workflow: %w", err)
	}

	wtm.logger.Info("Workflow triggered successfully from webhook",
		"workflow_id", workflowID,
		"node_id", nodeID)

	return nil
}

// TriggerWorkflowFromScheduler triggers a workflow execution from a scheduler
func (wtm *ExecutionHandler) TriggerWorkflowFromScheduler(nodeID string) error {
	//wtm.logger.Info("Triggering workflow from scheduler",
	//	"workflow_id", workflowID,
	//	"node_id", nodeID)

	uuidNodeID, err := uuid.Parse(nodeID)
	if err != nil {
		return fmt.Errorf("failed to parse node ID: %w", err)
	}
	var node models.WorkflowNode
	if err := wtm.db.Preload("Workflow").First(&node, "id = ?", uuidNodeID).Error; err != nil {
		return fmt.Errorf("failed to find node: %w", err)
	}

	// Prepare input data for the workflow execution
	input := models.JSONB{
		"output": models.JSONB{
			"trigger_type": "scheduler",
			"trigger_node": nodeID,
			"triggered_at": time.Now().Format(time.RFC3339),
			"timestamp":    time.Now().Format(time.RFC3339),
			"day_of_week":  time.Now().Weekday().String(),
			"hour":         time.Now().Hour(),
			"day":          time.Now().Day(),
			"month":        time.Now().Month(),
			"year":         time.Now().Year(),
			"day_of_year":  time.Now().YearDay(),
			"status":       "completed",
		},
	}

	// Execute the workflow starting from the scheduler node
	//h := NewExecutionHandler(slog.Default())

	// Execute the workflow starting from the webhook node
	if err := runWorkflow(node.WorkflowID, node.Workflow.UpdatedBy, uuidNodeID, input, wtm, nil); err != nil {
		return fmt.Errorf("failed to execute workflow: %v", err)
	}

	//wtm.logger.Info("Workflow triggered successfully from scheduler",
	//	"workflow_id", workflowID,
	//	"node_id", nodeID)

	return nil
}

func (wtm *ExecutionHandler) TriggerWorkflowFromFormSubmission(workflowID uuid.UUID, approvalRequest *models.ApprovalRequest) error {

	// Prepare input data for the workflow execution
	input := models.JSONB{
		"output": models.JSONB{
			"approval_request_id": approvalRequest.ID.String(),
			"requester_id":        approvalRequest.RequesterID,
			"requester_name":      approvalRequest.Requester.Name,
			"data":                approvalRequest.Data,
			"status":              "completed",
		},
	}
	var node models.WorkflowNode
	wtm.db.Preload("Workflow").First(&node, "workflow_id = ? AND type = 'formsubmission'", workflowID)
	fmt.Println(node.ID)

	nodeId, _ := uuid.Parse(node.ID.String())
	// Execute the workflow starting from the form submission node
	if err := runWorkflow(workflowID, node.Workflow.UpdatedBy, nodeId, input, wtm, nil); err != nil {
		wtm.logger.Error("Failed to execute workflow from form submission",
			"workflow_id", workflowID,
			"node_id", nodeId,
			"error", err)
		return fmt.Errorf("failed to execute workflow: %v", err)
	}

	wtm.logger.Info("Workflow triggered successfully from form submission",
		"workflow_id", workflowID,
		"node_id", nodeId)
	return nil
}

// GetActiveWorkflows returns a list of currently active workflow IDs
func (wtm *WorkflowTriggerManager) GetActiveWorkflows() []uuid.UUID {
	wtm.mutex.RLock()
	defer wtm.mutex.RUnlock()

	workflowIDs := make([]uuid.UUID, 0, len(wtm.activeWorkflows))
	for workflowID := range wtm.activeWorkflows {
		workflowIDs = append(workflowIDs, workflowID)
	}

	return workflowIDs
}

// GetWorkflowTriggerInfo returns trigger information for a specific workflow
func (wtm *WorkflowTriggerManager) GetWorkflowTriggerInfo(workflowID uuid.UUID) (*WorkflowTriggerInfo, bool) {
	wtm.mutex.RLock()
	defer wtm.mutex.RUnlock()

	triggerInfo, exists := wtm.activeWorkflows[workflowID]
	return triggerInfo, exists
}

// InitializeActiveWorkflows loads and activates triggers for all currently active workflows
func (wtm *WorkflowTriggerManager) InitializeActiveWorkflows() error {
	wtm.logger.Info("Initializing triggers for active workflows")

	// Get all active workflows
	var workflows []models.Workflow
	if err := wtm.db.Where("status = ?", models.WorkflowStatusActive).Find(&workflows).Error; err != nil {
		wtm.logger.Error("Failed to load active workflows", "error", err)
		return fmt.Errorf("failed to load active workflows: %w", err)
	}

	successCount := 0
	errorCount := 0

	// Start triggers for each active workflow
	for _, workflow := range workflows {
		if err := wtm.StartWorkflowTriggers(workflow.ID); err != nil {
			wtm.logger.Error("Failed to start triggers for workflow",
				"workflow_id", workflow.ID,
				"workflow_name", workflow.Name,
				"error", err)
			errorCount++
		} else {
			successCount++
		}
	}

	wtm.logger.Info("Completed workflow trigger initialization",
		"total_workflows", len(workflows),
		"successful", successCount,
		"errors", errorCount)

	return nil
}
