package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"woflo/models"
	"woflo/utils"
)

func collectReachableNodes(start uuid.UUID, outgoing map[uuid.UUID][]models.WorkflowConnection) map[uuid.UUID]bool {
	visited := make(map[uuid.UUID]bool)
	queue := []uuid.UUID{start}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true
		for _, conn := range outgoing[current] {
			queue = append(queue, conn.TargetNodeID)
		}
	}
	return visited
}

// run Workflow executes a workflow with proper transaction handling and error management
func runWorkflow(workflowID uuid.UUID, userID string, startNodeID uuid.UUID, input models.JSONB, h *ExecutionHandler, executionID *uuid.UUID) error {
	// Start a transaction with context for better control
	fmt.Println("startNodeID", startNodeID)
	tx := h.db.Begin()
	if tx.Error != nil {
		h.logger.Error("Failed to start transaction", "error", tx.Error)
		return fmt.Errorf("failed to start transaction: %w", tx.Error)
	}

	// Defer a function to handle transaction rollback in case of panic or error
	var err error
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			h.logger.Error("Panic in workflow execution",
				"workflowID", workflowID,
				"recover", r,
				"stack", string(debug.Stack()),
			)
		} else if err != nil {
			tx.Rollback()
		}
	}()

	// Get the workflow with its nodes and connections
	var workflow models.Workflow
	if err = tx.Preload("Nodes").Preload("Connections").First(&workflow, "id = ?", workflowID).Error; err != nil {
		h.logger.Error("Failed to load workflow",
			"workflowID", workflowID,
			"error", err,
		)
		return fmt.Errorf("failed to load workflow: %w", err)
	}

	// Get workflow execution count for naming
	var workflowExecutionCount int64
	if err = tx.Model(&models.WorkflowExecution{}).
		Where("workflow_id = ? AND is_test = false", workflowID).
		Count(&workflowExecutionCount).Error; err != nil {

		h.logger.Error("Failed to count workflow executions",
			"workflowID", workflowID,
			"error", err,
		)
		return fmt.Errorf("failed to count workflow executions: %w", err)
	}
	var execution *models.WorkflowExecution
	nodeExecutions := make(map[uuid.UUID]*models.NodeExecution)
	nodeOutputs := make(map[uuid.UUID]interface{})

	if executionID != nil {
		// ✅ Load the existing workflow execution
		var existingExec models.WorkflowExecution
		if err := tx.First(&existingExec, "id = ?", *executionID).Error; err != nil {
			h.logger.Error("Failed to find existing workflow execution",
				"executionID", executionID,
				"error", err,
			)
			return fmt.Errorf("workflow execution not found: %w", err)
		}

		// ✅ Update status to running
		existingExec.Status = "running"
		existingExec.UpdatedAt = time.Now()

		if err := tx.Save(&existingExec).Error; err != nil {
			return fmt.Errorf("failed to update workflow execution: %w", err)
		}

		// ✅ Ensure PausedNodeID is valid
		if existingExec.PausedNodeID == uuid.Nil {
			return fmt.Errorf("cannot resume — no paused node found")
		}
		startNodeID = existingExec.PausedNodeID

		// ✅ Keep pointer for later reference
		execution = &existingExec

		// ✅ Load all previous node executions into the cache
		var nes []models.NodeExecution
		if err := tx.Where("execution_id = ?", existingExec.ID).
			Find(&nes).Error; err != nil {
			return fmt.Errorf("failed to load node executions: %w", err)
		}
		for i := range nes {
			ne := &nes[i]
			nodeExecutions[uuid.MustParse(ne.NodeID)] = ne

			// Cache previous outputs too
			var outMap map[string]interface{}
			bytes, _ := json.Marshal(ne.Output)
			if err := json.Unmarshal(bytes, &outMap); err == nil {
				nodeOutputs[uuid.MustParse(ne.NodeID)] = outMap
			}

		}

	} else {
		// ✅ Original logic for creating new execution
		execution, err = createWorkflowExecution(tx, &workflow, userID, workflowExecutionCount+1, false)
		if err != nil {
			h.logger.Error("Failed to create workflow execution",
				"workflowID", workflowID,
				"error", err,
			)
			return fmt.Errorf("failed to create execution record: %w", err)
		}
	}

	// Find the trigger node
	startNode, err := findStartNode(workflow.Nodes, startNodeID)
	if err != nil {
		h.logger.Error("No trigger node found",
			"workflowID", workflowID,
		)
		execution.Status = "failed"
		execution.Error = "No trigger node found"
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.UpdatedAt = time.Now()
		tx.Save(execution)
		return fmt.Errorf("workflow validation failed: %w", err)
	}

	// Create connection maps for quick lookup
	outgoingConnections, incomingConnections := buildConnectionMaps(workflow.Connections)
	reachableNodes := collectReachableNodes(startNode.ID, outgoingConnections)

	// Initialize node tracking
	//executedNodes := make(map[uuid.UUID]bool)
	nodesToProcess := []uuid.UUID{startNode.ID}
	hasFailed := false
	hasPending := false
	//seq := nodeExecutions[startNode.ID].Sequence
	seq := 0
	nodeOutputs[startNode.ID] = input
	// Process nodes in BFS order
	for len(nodesToProcess) > 0 {
		currentNodeID := nodesToProcess[0]
		nodesToProcess = nodesToProcess[1:]

		// Skip if already executed
		//if executedNodes[currentNodeID] || hasFailed {
		//	continue
		//}
		if hasFailed {
			continue
		}

		// Find the node in the workflow
		currentNode, err := findNodeByID(workflow.Nodes, currentNodeID)
		if err != nil {
			h.logger.Error("Node not found in workflow",
				"nodeID", currentNodeID,
				"workflowID", workflowID,
				"error", err,
			)
			continue
		}

		// Check if all dependencies are met
		//canExecute, missingDeps := canExecuteNode(currentNodeID, incomingConnections, executedNodes, reachableNodes)
		canExecute, missingDeps := canExecuteNode(currentNodeID, incomingConnections, nil, reachableNodes)
		if !canExecute {
			// Add missing dependencies to the queue
			nodesToProcess = append(nodesToProcess, currentNodeID) // Re-add current node
			for _, depID := range missingDeps {
				if !contains(nodesToProcess, depID) {
					nodesToProcess = append(nodesToProcess, depID)
				}
			}
			continue
		}

		h.logger.Info("Executing node",
			"nodeID", currentNodeID,
			"type", currentNode.Type,
			"name", currentNode.Name,
		)
		seq++
		nodeExec := nodeExecutions[currentNodeID]
		if nodeExec == nil {
			// Create a new node execution entry for this node
			nodeExec, err = createNodeExecution(tx, execution.ID, currentNode, seq)
			if err != nil {
				return fmt.Errorf("failed to create node execution: %w", err)
			}
			nodeExecutions[currentNodeID] = nodeExec
		}
		if currentNode.ID == execution.PausedNodeID {
			updateNodeExecution(tx, nodeExec, "pending", "", input, nil)
		}
		//else {
		//	// Create and save node execution record
		//	nodeExec, err = createNodeExecution(tx, execution.ID, currentNode, seq)
		//	if err != nil {
		//		h.logger.Error("Failed to create node execution",
		//			"nodeID", currentNodeID,
		//			"error", err,
		//		)
		//		continue
		//	}
		//}

		//nodeExecutions[currentNodeID] = nodeExec

		// Prepare input data from connected nodes
		inputData, err := prepareNodeInputs(currentNodeID, incomingConnections, nodeOutputs)
		if err != nil {
			h.logger.Error("Failed to prepare node inputs",
				"nodeID", currentNodeID,
				"error", err,
			)
			updateNodeExecution(tx, nodeExec, "failed", err.Error(), nil, nil)
			continue
		}
		if inputData != nil {
			updateNodeExecution(tx, nodeExec, "running", "", inputData, nil)
			//updateNodeExecution(tx, nodeExecutions[currentNodeID], "pending", "", inputData, nil)
		} else {
			updateNodeExecution(tx, nodeExec, "running", "", input, nil)
		}

		// Execute the node with panic recovery
		output, nodeErr := func() (interface{}, error) {
			defer func() {
				if r := recover(); r != nil {
					h.logger.Error("Panic in node execution",
						"nodeID", currentNodeID,
						"recover", r,
						"stack", string(debug.Stack()),
					)
				}
			}()

			// Process node data with template evaluation if needed
			if currentNode.Data != nil && len(inputData) != 0 {
				// Convert node data to JSON string for template processing
				dataBytes, err := json.Marshal(currentNode.Data)
				if err != nil {
					return nil, fmt.Errorf("failed to marshal node data: %w", err)
				}

				inputDataBytes, err := json.Marshal(inputData)
				if err != nil {
					return nil, fmt.Errorf("failed to marshal input data: %w", err)
				}
				inputData = map[string]interface{}{}
				if err := json.Unmarshal(inputDataBytes, &inputData); err != nil {
					return nil, fmt.Errorf("failed to unmarshal input data: %w", err)
				}

				engine := GetConditionEngine()
				processed, err := engine.ProcessExpression(string(dataBytes), inputData)
				if err != nil {
					return nil, fmt.Errorf("failed to process node data expressions: %w", err)
				}

				var processedBytes []byte
				switch v := processed.(type) {
				case string:
					processedBytes = []byte(v)
				default:
					processedBytes, err = json.Marshal(v)
					if err != nil {
						return nil, fmt.Errorf("failed to marshal processed node data: %w", err)
					}
				}

				// Unmarshal the processed data back into the node
				if err := json.Unmarshal(processedBytes, &currentNode.Data); err != nil {
					return nil, fmt.Errorf("failed to unmarshal processed node data: %w", err)
				}
			}

			// Execute the node based on its type
			switch currentNode.Type {
			case "if":
				return h.executeIF(currentNode, tx, inputData)
			case "http", "httprequest":
				return h.executeHTTP(currentNode, tx)
			case "database", "db", "postgres", "mysql", "mssql":
				return h.executeDatabase(currentNode, tx)
			case "sendemail", "sendmail", "email", "mail", "smtp":
				return h.executeEmail(currentNode, tx, inputData)
			case "wait":
				return h.executeWait(currentNode, tx, inputData)
			case "transform":
				return h.executeTransform(currentNode, tx, inputData)
			case "convertfile":
				return h.executeConvertFile(currentNode, tx, inputData)
			case "approval":
				return h.executeApproval(currentNode, tx, inputData, userID)
			case "approver":
				// If resuming and we already have a node execution for this node
				fmt.Println("currentNodeID", currentNodeID, "executionPausedNodeID", execution.PausedNodeID)
				if executionID != nil && currentNode.ID == execution.PausedNodeID {
					return map[string]interface{}{"success": true, "result": input}, nil
				}
				return h.executeApprover(currentNode, tx, inputData)
			case "schedule", "scheduler":
				return map[string]interface{}{"success": true, "result": input}, nil
			case "webhook":
				return map[string]interface{}{"success": true, "result": input}, nil
			case "formsubmission", "form-submission":
				return map[string]interface{}{"success": true, "result": input}, nil
			default:
				return nil, fmt.Errorf("unsupported node type: %s", currentNode.Type)
			}
		}()

		// Handle node execution result
		if nodeErr != nil {
			h.logger.Error("Node execution failed, stopping workflow",
				"nodeID", currentNodeID,
				"error", nodeErr,
			)

			var outVal map[string]interface{}
			var ok bool
			if outVal, ok = output.(map[string]interface{}); !ok && len(outVal) == 0 {
				outVal = map[string]interface{}{"success": false, "result": nodeErr.Error()}
			}

			// Update node execution status
			if err := updateNodeExecution(tx, nodeExec, "failed", nodeErr.Error(), inputData, outVal); err != nil {
				h.logger.Error("Failed to update node execution status",
					"nodeID", currentNodeID,
					"error", err,
				)
			}

			// Mark workflow as failed
			hasFailed = true
			execution.Status = "failed"
			execution.Error = fmt.Sprintf("Node %s failed: %v", currentNode.Name, nodeErr)
			execution.CompletedAt = utils.TimePtr(time.Now())
			execution.UpdatedAt = time.Now()
			execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Milliseconds())

			if err := tx.Save(execution).Error; err != nil {
				h.logger.Error("Failed to update workflow execution status",
					"workflowID", workflowID,
					"error", err,
				)
			}

			// Don't process any more nodes
			break
		}

		// Convert output to map for storage and downstream nodes
		outputMap, ok := output.(map[string]interface{})
		if !ok {
			outputMap = map[string]interface{}{"output": output}
		}

		// Store the output for downstream nodes
		nodeOutputs[currentNodeID] = outputMap
		if currentNode.Type == "approver" {
			statusStr, _ := extractNestedWildcard(output, "result", "output", "status")
			app_ID, _ := extractNestedWildcard(output, "result", "output", "approval_request_id")
			//statusStr := Pick(output, "result", "output", "status")
			//app_ID := Pick(output, "result", "output", "approval_type_id")
			if statusStr.(string) == "pending" {
				execution.Status = "pending"
				execution.PausedNodeID = currentNodeID
				execution.ApprovalRequestID = app_ID.(string)
				updateNodeExecution(tx, nodeExec, "pending", "", inputData, outputMap)
				hasPending = true
				hasFailed = false
				break
			}
		}
		if err := updateNodeExecution(tx, nodeExec, "completed", "", inputData, outputMap); err != nil {
			h.logger.Error("Failed to update node execution output",
				"nodeID", currentNodeID,
				"error", err,
			)
			continue
		}

		// Mark node as executed
		//executedNodes[currentNodeID] = true
		if currentNode.Type == "approver" {
			if result, ok := output.(map[string]interface{}); ok {
				approved := false
				if decision, ok := extractNestedWildcard(result, "result", "output", "status"); ok {
					approved = decision.(string) == "approved"
				}
				for _, conn := range outgoingConnections[currentNode.ID] {
					isApprovePath := strings.HasSuffix(conn.SourceNodePort, "out1")
					isRejectPath := strings.HasSuffix(conn.SourceNodePort, "out2")

					if (approved && isApprovePath) || (!approved && isRejectPath) {
						if reachableNodes[conn.TargetNodeID] &&
							!contains(nodesToProcess, conn.TargetNodeID) {
							nodesToProcess = append(nodesToProcess, conn.TargetNodeID)
						}
					}
				}
			}
		} else if currentNode.Type == "if" {
			resultMap, ok := output.(map[string]interface{})
			if !ok {
				continue
			}

			outputPort := "2" // false path
			if resultMap != nil {
				innerMap, _ := extractNestedWildcard(resultMap, "result", "final_result")
				if finalResult, ok := innerMap.(bool); ok && finalResult {
					outputPort = "1" // true path
				}
			}

			for _, conn := range outgoingConnections[currentNode.ID] {
				isTruePath := strings.HasSuffix(conn.SourceNodePort, "out1")
				isFalsePath := strings.HasSuffix(conn.SourceNodePort, "out2")

				if (outputPort == "1" && isTruePath) || (outputPort == "2" && isFalsePath) {
					if reachableNodes[conn.TargetNodeID] &&
						//!executedNodes[conn.TargetNodeID] &&
						!contains(nodesToProcess, conn.TargetNodeID) {

						nodesToProcess = append(nodesToProcess, conn.TargetNodeID)
					}
				}
			}
		} else {
			// Non-if node logic remains the same
			for _, conn := range outgoingConnections[currentNode.ID] {
				if reachableNodes[conn.TargetNodeID] &&
					//!executedNodes[conn.TargetNodeID] &&
					!contains(nodesToProcess, conn.TargetNodeID) {

					nodesToProcess = append(nodesToProcess, conn.TargetNodeID)
				}
			}
		}
	}

	// Update workflow execution status if not already failed
	if hasPending {
		execution.Status = "pending"
		execution.UpdatedAt = time.Now()
		if err := tx.Save(execution).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to update workflow execution status: %w", err)
		}
	} else if !hasFailed {
		execution.Status = "completed"
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.UpdatedAt = time.Now()
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Milliseconds())
		if err := tx.Save(execution).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to update workflow execution status: %w", err)
		}
	} else {
		execution.Status = "failed"
		execution.CompletedAt = utils.TimePtr(time.Now())
		execution.UpdatedAt = time.Now()
		execution.Duration = utils.Int64Ptr(execution.CompletedAt.Sub(execution.StartedAt).Milliseconds())
		if err := tx.Save(execution).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to update workflow execution status: %w", err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// Helper function to create a workflow execution record
func createWorkflowExecution(tx *gorm.DB, workflow *models.Workflow, userID string, execNumber int64, isTest bool) (*models.WorkflowExecution, error) {
	nodesJSONB := models.JSONARRAY{}
	nodesBytes, err := json.Marshal(workflow.Nodes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal nodes: %w", err)
	}
	if err := json.Unmarshal(nodesBytes, &nodesJSONB); err != nil {
		return nil, fmt.Errorf("failed to unmarshal nodes to JSONB: %w", err)
	}

	connectionsJSONB := models.JSONARRAY{}
	connectionsBytes, err := json.Marshal(workflow.Connections)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal connections: %w", err)
	}
	if err := json.Unmarshal(connectionsBytes, &connectionsJSONB); err != nil {
		return nil, fmt.Errorf("failed to unmarshal connections to JSONB: %w", err)
	}

	execution := &models.WorkflowExecution{
		WorkflowID:  workflow.ID.String(),
		Name:        fmt.Sprintf("%s-%d", workflow.Name, execNumber),
		StartedBy:   userID,
		IsTest:      isTest,
		Status:      "running",
		StartedAt:   time.Now(),
		Nodes:       nodesJSONB,
		Connections: connectionsJSONB,
	}

	if err := tx.Create(execution).Error; err != nil {
		return nil, fmt.Errorf("failed to create execution record: %w", err)
	}

	return execution, nil
}

// Helper function to find the trigger node in a workflow
func findStartNode(nodes []models.WorkflowNode, startingNodeID uuid.UUID) (*models.WorkflowNode, error) {
	for i := range nodes {
		if nodes[i].ID == startingNodeID {
			return &nodes[i], nil
		}
	}
	return nil, fmt.Errorf("node not found in workflow")
}

// Helper function to build connection maps for quick lookup
func buildConnectionMaps(connections []models.WorkflowConnection) (map[uuid.UUID][]models.WorkflowConnection, map[uuid.UUID][]models.WorkflowConnection) {
	outgoing := make(map[uuid.UUID][]models.WorkflowConnection)
	incoming := make(map[uuid.UUID][]models.WorkflowConnection)

	for _, conn := range connections {
		outgoing[conn.SourceNodeID] = append(outgoing[conn.SourceNodeID], conn)
		incoming[conn.TargetNodeID] = append(incoming[conn.TargetNodeID], conn)
	}

	return outgoing, incoming
}

// Helper function to create a node execution record
func createNodeExecution(tx *gorm.DB, executionID uuid.UUID, node *models.WorkflowNode, seq int) (*models.NodeExecution, error) {
	nodeExec := &models.NodeExecution{
		ID:          uuid.New(),
		ExecutionID: executionID,
		WorkflowID:  node.WorkflowID.String(),
		NodeID:      node.ID.String(),
		NodeName:    node.Name,
		NodeType:    node.Type,
		Sequence:    seq,
		Status:      utils.StringPtr("running"),
		StartedAt:   time.Now(),
	}
	if seq == 0 {
		nodeExec.IsTest = true
	}

	if err := tx.Create(nodeExec).Error; err != nil {
		return nil, fmt.Errorf("failed to create node execution: %w", err)
	}

	return nodeExec, nil
}

// Helper function to update node execution status and output
func updateNodeExecution(tx *gorm.DB, nodeExec *models.NodeExecution, status, errorMsg string, input interface{}, output interface{}) error {
	nodeExec.Status = utils.StringPtr(status)
	nodeExec.CompletedAt = time.Now()

	if errorMsg != "" {
		nodeExec.Error = errorMsg
	}

	if output != nil {
		output = utils.NormalizeMapTypes(output)
		switch v := output.(type) {
		case map[string]interface{}:
			nodeExec.Output = v
		case []byte:
			var jsonb models.JSONB
			if err := json.Unmarshal(v, &jsonb); err != nil {
				return fmt.Errorf("failed to unmarshal output bytes: %w", err)
			}
			nodeExec.Output = jsonb
		default:
			outputBytes, err := json.Marshal(output)
			if err != nil {
				return fmt.Errorf("failed to marshal node output: %w", err)
			}
			var jsonb models.JSONB
			if err := json.Unmarshal(outputBytes, &jsonb); err != nil {
				return fmt.Errorf("failed to unmarshal node output: %w", err)
			}
			nodeExec.Output = jsonb
		}
	}
	if input != nil {
		input = utils.NormalizeMapTypes(input)
		switch v := input.(type) {
		case map[string]interface{}:
			nodeExec.Input = v
		case []byte:
			var jsonb models.JSONB
			if err := json.Unmarshal(v, &jsonb); err != nil {
				return fmt.Errorf("failed to unmarshal input bytes: %w", err)
			}
			nodeExec.Input = jsonb
		default:
			inputBytes, err := json.Marshal(input)
			if err != nil {
				return fmt.Errorf("failed to marshal node input: %w", err)
			}
			var jsonb models.JSONB
			if err := json.Unmarshal(inputBytes, &jsonb); err != nil {
				return fmt.Errorf("failed to unmarshal node input: %w", err)
			}
			nodeExec.Input = jsonb
		}
	}
	nodeExec.Duration = utils.Int64Ptr(nodeExec.CompletedAt.Sub(nodeExec.StartedAt).Milliseconds())

	if err := tx.Save(nodeExec).Error; err != nil {
		return fmt.Errorf("failed to update node execution: %w", err)
	}

	return nil
}

// Helper function to find a node by ID
func findNodeByID(nodes []models.WorkflowNode, id uuid.UUID) (*models.WorkflowNode, error) {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i], nil
		}
	}
	return nil, fmt.Errorf("node not found: %s", id)
}

// Helper function to check if a node can be executed
func canExecuteNode(nodeID uuid.UUID, incoming map[uuid.UUID][]models.WorkflowConnection, executed map[uuid.UUID]bool, reachable map[uuid.UUID]bool) (bool, []uuid.UUID) {
	var missing []uuid.UUID
	for _, conn := range incoming[nodeID] {
		if !reachable[conn.SourceNodeID] {
			continue // only check reachable nodes
		}
		//if !executed[conn.SourceNodeID] {
		//	missing = append(missing, conn.SourceNodeID)
		//}
	}
	return len(missing) == 0, missing
}

// Helper function to prepare node inputs from connected nodes
func prepareNodeInputs(nodeID uuid.UUID, incomingConnections map[uuid.UUID][]models.WorkflowConnection, nodeOutputs map[uuid.UUID]interface{}) (map[string]interface{}, error) {
	inputData := make(map[string]interface{})

	// If no incoming connections, return empty input
	if incomingConnections == nil {
		return inputData, nil
	}

	// Get connections for this node
	conns, ok := incomingConnections[nodeID]
	if !ok {
		// No incoming connections, return empty input
		return inputData, nil
	}

	for _, conn := range conns {
		if output, exists := nodeOutputs[conn.SourceNodeID]; exists && output != nil {
			output = utils.NormalizeMapTypes(output)
			switch v := output.(type) {
			case map[string]interface{}:
				// If the output is a map, merge its fields
				for k, v := range v {
					inputData[k] = v
				}
			default:
				// Use source node ID as key for non-map outputs
				inputData[conn.SourceNodeID.String()] = output
			}
		}
	}

	return inputData, nil
}

// Helper function to check if a slice contains an item
func contains(slice []uuid.UUID, item uuid.UUID) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func (h *ExecutionHandler) executeIF(node *models.WorkflowNode, tx *gorm.DB, inputs map[string]interface{}) (interface{}, error) {
	h.logger.Info("Executing IF node", "nodeID", node.ID)
	var ifData models.ConditionalNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &ifData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}
	result, success, msg := h.executeConditionalNode(&ifData, inputs)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeHTTP(node *models.WorkflowNode, tx *gorm.DB) (interface{}, error) {
	h.logger.Info("Executing HTTP node", "nodeID", node.ID)

	var httpData models.HTTPNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &httpData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}

	result, success, msg := h.executeHTTPNode(&httpData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeDatabase(node *models.WorkflowNode, tx *gorm.DB) (interface{}, error) {
	h.logger.Info("Executing database node", "nodeID", node.ID)

	var databaseData models.DatabaseNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &databaseData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}

	result, success, msg := h.executeDatabaseNode(&databaseData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeEmail(node *models.WorkflowNode, tx *gorm.DB, inputs map[string]interface{}) (interface{}, error) {
	h.logger.Info("Executing email node", "nodeID", node.ID)

	var emailData models.EmailNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &emailData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}

	result, success, msg := h.executeEmailNode(&emailData, inputs)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeTransform(node *models.WorkflowNode, tx *gorm.DB, inputData map[string]interface{}) (interface{}, error) {
	h.logger.Info("Executing transform node", "nodeID", node.ID)

	var transformData models.TransformNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &transformData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}
	result, success, msg := h.executeTransformNode(&transformData, inputData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeConvertFile(node *models.WorkflowNode, tx *gorm.DB, inputData map[string]interface{}) (interface{}, error) {
	h.logger.Info("Executing convert file node", "nodeID", node.ID)

	var convertFileData models.ConvertToFileNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &convertFileData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}
	result, success, msg := h.executeConvertToFileNode(&convertFileData, inputData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeWait(node *models.WorkflowNode, tx *gorm.DB, inputData map[string]interface{}) (interface{}, error) {
	h.logger.Info("Executing wait node", "nodeID", node.ID)

	var waitData models.WaitNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &waitData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}
	result, success, msg := h.executeWaitNode(&waitData, inputData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeSchedule(node *models.WorkflowNode, tx *gorm.DB) (interface{}, error) {
	h.logger.Info("Executing schedule node", "nodeID", node.ID)

	// Parse the scheduler node data
	var schedulerData models.SchedulerNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}

	if err := json.Unmarshal(dataBytes, &schedulerData); err != nil {
		h.logger.Error("Failed to parse scheduler node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to parse scheduler node data: %v", err)
	}

	// Execute the scheduler node
	result, success, msg := h.executeSchedulerNode(node.ID.String(), &schedulerData, false)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeWebhook(node *models.WorkflowNode, tx *gorm.DB) (interface{}, error) {
	h.logger.Info("Executing webhook node", "nodeID", node.ID)

	// Parse the webhook node data
	var webhookData models.WebhookNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}

	if err := json.Unmarshal(dataBytes, &webhookData); err != nil {
		h.logger.Error("Failed to parse webhook node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to parse webhook node data: %v", err)
	}

	// Execute the webhook node
	result, success, msg := h.executeWebhookNode(&webhookData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeApproval(node *models.WorkflowNode, tx *gorm.DB, inputData map[string]interface{}, userID string) (interface{}, error) {
	h.logger.Info("Executing approval node", "nodeID", node.ID)

	// Parse the scheduler node data
	var approvalData models.ApprovalNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &approvalData); err != nil {
		h.logger.Error("Failed to parse approval node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to parse approval node data: %v", err)
	}
	// Execute the scheduler node
	result, success, msg := h.executeApprovalNode(&approvalData, inputData)
	if success {
		resultMap := map[string]interface{}{"success": success, "result": result}
		go func() {
			var approvalBody map[string]interface{}
			approval, _ := extractNestedWildcard(resultMap, "result", "output")
			approvalBody = approval.(map[string]interface{})
			appID, _ := approvalBody["approval_type_id"].(string)
			var approvalType models.ApprovalType
			h.db.Where("id = ?", appID).First(&approvalType)
			req := CreateApprovalRequestRequest{
				ApprovalTypeID: uuid.MustParse(appID),
				RequesterID:    userID,
				Title:          approvalType.Name,
				Description:    approvalType.Description,
				Data:           approvalBody["data"].(map[string]interface{}),
			}
			CreateApprovalRequest(false, false, h.db, req)
		}()
		return resultMap, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func (h *ExecutionHandler) executeApprover(node *models.WorkflowNode, tx *gorm.DB, inputData map[string]interface{}) (interface{}, error) {
	h.logger.Info("Executing approver node", "nodeID", node.ID)
	var approverData models.ApproverNodeData
	dataBytes, err := json.Marshal(node.Data)
	if err != nil {
		h.logger.Error("Failed to marshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to marshal node data: %v", err)
	}
	if err := json.Unmarshal(dataBytes, &approverData); err != nil {
		h.logger.Error("Failed to unmarshal node data", "nodeID", node.ID, "error", err)
		return nil, fmt.Errorf("failed to unmarshal node data: %v", err)
	}
	//result, success, msg := h.executeApproverNode(&approverData, inputData)
	result, success, msg := h.executeApproverNode(node.ID.String(), &approverData, inputData)
	if success {
		return map[string]interface{}{"success": success, "result": result}, nil
	}
	return map[string]interface{}{"success": success, "result": result}, errors.New(msg)
}

func Pick(data interface{}, keys ...string) interface{} {
	current := data

	for _, key := range keys {
		switch val := current.(type) {
		case map[string]interface{}:
			// If key exists, move to the next level
			if v, ok := val[key]; ok {
				current = v
			} else {
				return nil
			}
		case []interface{}:
			// Try to convert key to index
			idx, err := strconv.Atoi(key)
			if err != nil || idx < 0 || idx >= len(val) {
				return nil
			}
			current = val[idx]
		default:
			// Not traversable
			return nil
		}
	}
	return current
}
