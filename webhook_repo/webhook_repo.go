package webhook_repo

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
	"woflo/models"
)

type WebhookRepo struct {
	db *gorm.DB
}

func NewWebhookRepo(db *gorm.DB) *WebhookRepo {
	return &WebhookRepo{db: db}
}

// CreateOrUpdateWebhook creates a new webhook or updates an existing one
func (r *WebhookRepo) CreateOrUpdateWebhook(nodeID, workflowID uuid.UUID, data *models.WebhookNodeData) error {
	// First, try to find an existing webhook
	var existingWebhook models.Webhook
	err := r.db.Where("node_id = ? AND workflow_id = ?", nodeID, workflowID).First(&existingWebhook).Error

	webhook := &models.Webhook{
		NodeID:       nodeID,
		WorkflowID:   workflowID,
		URL:          data.URL,
		Path:         data.Path,
		Method:       data.Method,
		AuthType:     data.AuthType,
		CredentialID: data.CredentialID,
	}

	if err == nil {
		// Webhook exists, update it
		return r.db.Model(&existingWebhook).Updates(webhook).Error
	} else if err == gorm.ErrRecordNotFound {
		// Webhook doesn't exist, create new
		return r.db.Create(webhook).Error
	}

	// Return any other error
	return err
}

// GetWebhookByNodeID retrieves a webhook by node ID
func (r *WebhookRepo) GetWebhookByNodeID(nodeID uuid.UUID) (*models.Webhook, error) {
	var webhook models.Webhook
	err := r.db.Where("node_id = ?", nodeID).First(&webhook).Error
	if err != nil {
		return nil, err
	}
	return &webhook, nil
}

// DeleteWebhook deletes a webhook by node ID
func (r *WebhookRepo) DeleteWebhook(nodeID, workflowID uuid.UUID) error {
	return r.db.Where("node_id = ? AND workflow_id = ?", nodeID, workflowID).Delete(&models.Webhook{}).Error
}

// GetWebhookByPath retrieves a webhook by its path
func (r *WebhookRepo) GetWebhookByPath(path string) (*models.Webhook, error) {
	var webhook models.Webhook
	err := r.db.Where("path = ?", path).First(&webhook).Error
	if err != nil {
		return nil, err
	}
	return &webhook, nil
}
