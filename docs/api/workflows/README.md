# Workflows API

This document describes the workflow management endpoints for the Woflo API.

## Table of Contents
- [Get Workflows](#get-workflows)
- [Get Workflow](#get-workflow)
- [Create Workflow](#create-workflow)
- [Update Workflow](#update-workflow)
- [Delete Workflow](#delete-workflow)
- [Execute Workflow](#execute-workflow)
- [Workflow Instances](#workflow-instances)
- [Workflow Actions](#workflow-actions)
- [Workflow Webhooks](#workflow-webhooks)

## Get Workflows

Retrieve a list of workflows with optional filtering and pagination.

**Endpoint:** `GET /api/workflows`

**Query Parameters:**
- `status` (string, optional): Filter by status (draft, active, archived)
- `search` (string, optional): Search by workflow name or description
- `sort` (string, optional): Sort field (name, created_at, updated_at)
- `order` (string, optional): Sort order (asc, desc)
- `page` (number, optional): Page number (default: 1)
- `limit` (number, optional): Items per page (default: 10)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "wf-123",
      "name": "Document Approval",
      "description": "Standard document approval workflow",
      "version": 1,
      "status": "active",
      "icon": "file-text",
      "color": "#3498db",
      "created_by": "user-123",
      "updated_by": "user-123",
      "created_at": "2023-01-01T00:00:00Z",
      "updated_at": "2023-01-01T00:00:00Z"
    }
  ],
  "pagination": {
    "total": 1,
    "count": 1,
    "per_page": 10,
    "current_page": 1,
    "total_pages": 1
  }
}
```

## Get Workflow

Retrieve a single workflow by ID.

**Endpoint:** `GET /api/workflows/:id`

**Response (200 OK):**
```json
{
  "id": "wf-123",
  "name": "Document Approval",
  "description": "Standard document approval workflow",
  "version": 1,
  "status": "active",
  "icon": "file-text",
  "color": "#3498db",
  "definition": {
    "nodes": [
      {
        "id": "start",
        "type": "start",
        "name": "Start",
        "position": { "x": 100, "y": 100 }
      },
      {
        "id": "approval",
        "type": "approval",
        "name": "Manager Approval",
        "position": { "x": 300, "y": 100 },
        "data": {
          "approvers": ["role:manager"],
          "required_approvals": 1
        }
      },
      {
        "id": "end",
        "type": "end",
        "name": "End",
        "position": { "x": 500, "y": 100 }
      }
    ],
    "connections": [
      {
        "id": "conn1",
        "source": "start",
        "target": "approval",
        "label": "Submit for Approval"
      },
      {
        "id": "conn2",
        "source": "approval",
        "target": "end",
        "label": "Approved"
      }
    ]
  },
  "variables": [
    {
      "name": "document_id",
      "type": "string",
      "required": true,
      "description": "ID of the document to be approved"
    }
  ],
  "permissions": {
    "view": ["role:admin", "role:manager"],
    "edit": ["role:admin"],
    "execute": ["role:user"]
  },
  "created_by": "user-123",
  "updated_by": "user-123",
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Create Workflow

Create a new workflow.

**Endpoint:** `POST /api/workflows`

**Request Body:**
```json
{
  "name": "Expense Approval",
  "description": "Workflow for approving expense reports",
  "icon": "dollar-sign",
  "color": "#2ecc71",
  "definition": {
    "nodes": [
      {
        "id": "start",
        "type": "start",
        "name": "Start",
        "position": { "x": 100, "y": 100 }
      },
      {
        "id": "approval",
        "type": "approval",
        "name": "Manager Approval",
        "position": { "x": 300, "y": 100 },
        "data": {
          "approvers": ["role:manager"],
          "required_approvals": 1
        }
      },
      {
        "id": "end",
        "type": "end",
        "name": "End",
        "position": { "x": 500, "y": 100 }
      }
    ],
    "connections": [
      {
        "id": "conn1",
        "source": "start",
        "target": "approval",
        "label": "Submit for Approval"
      },
      {
        "id": "conn2",
        "source": "approval",
        "target": "end",
        "label": "Approved"
      }
    ]
  },
  "variables": [
    {
      "name": "amount",
      "type": "number",
      "required": true,
      "description": "Expense amount"
    }
  ],
  "permissions": {
    "view": ["role:admin", "role:manager"],
    "edit": ["role:admin"],
    "execute": ["role:user"]
  }
}
```

**Response (201 Created):**
```json
{
  "id": "wf-124",
  "name": "Expense Approval",
  "description": "Workflow for approving expense reports",
  "version": 1,
  "status": "draft",
  "icon": "dollar-sign",
  "color": "#2ecc71",
  "created_by": "user-123",
  "updated_by": "user-123",
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Update Workflow

Update an existing workflow.

**Endpoint:** `PUT /api/workflows/:id`

**Request Body:**
```json
{
  "name": "Expense Approval v2",
  "description": "Updated workflow for approving expense reports",
  "status": "active",
  "definition": {
    "nodes": [
      {
        "id": "start",
        "type": "start",
        "name": "Start",
        "position": { "x": 100, "y": 100 }
      },
      {
        "id": "approval",
        "type": "approval",
        "name": "Finance Approval",
        "position": { "x": 300, "y": 100 },
        "data": {
          "approvers": ["department:finance"],
          "required_approvals": 1
        }
      },
      {
        "id": "end",
        "type": "end",
        "name": "End",
        "position": { "x": 500, "y": 100 }
      }
    ],
    "connections": [
      {
        "id": "conn1",
        "source": "start",
        "target": "approval",
        "label": "Submit for Approval"
      },
      {
        "id": "conn2",
        "source": "approval",
        "target": "end",
        "label": "Approved"
      }
    ]
  },
  "version": 2
}
```

**Response (200 OK):**
```json
{
  "id": "wf-124",
  "name": "Expense Approval v2",
  "description": "Updated workflow for approving expense reports",
  "version": 2,
  "status": "active",
  "icon": "dollar-sign",
  "color": "#2ecc71",
  "updated_by": "user-123",
  "updated_at": "2023-01-02T10:30:00Z"
}
```

## Delete Workflow

Delete a workflow by ID.

**Endpoint:** `DELETE /api/workflows/:id`

**Response (204 No Content):**
```
```

## Execute Workflow

Execute a workflow with the provided input data.

**Endpoint:** `POST /api/workflows/:id/execute`

**Request Body:**
```json
{
  "input": {
    "document_id": "doc-123",
    "amount": 1000,
    "description": "Team lunch"
  },
  "metadata": {
    "source": "web",
    "initiator_ip": "192.168.1.1"
  }
}
```

**Response (202 Accepted):**
```json
{
  "execution_id": "exec-123",
  "workflow_id": "wf-124",
  "status": "pending",
  "created_at": "2023-01-01T00:00:00Z"
}
```

## Workflow Instances

### Get Workflow Instances

**Endpoint:** `GET /api/workflows/instances`

**Query Parameters:**
- `workflow_id` (string, optional): Filter by workflow ID
- `status` (string, optional): Filter by status (pending, running, completed, failed, cancelled)
- `start_date` (string, optional): Filter by start date (ISO 8601 format)
- `end_date` (string, optional): Filter by end date (ISO 8601 format)
- `page` (number, optional): Page number (default: 1)
- `limit` (number, optional): Items per page (default: 10)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "exec-123",
      "workflow_id": "wf-124",
      "workflow_name": "Expense Approval",
      "status": "completed",
      "created_by": "user-123",
      "started_at": "2023-01-01T10:00:00Z",
      "completed_at": "2023-01-01T10:30:00Z",
      "duration_seconds": 1800
    }
  ],
  "pagination": {
    "total": 1,
    "count": 1,
    "per_page": 10,
    "current_page": 1,
    "total_pages": 1
  }
}
```

### Get Workflow Instance

**Endpoint:** `GET /api/workflows/instances/:id`

**Response (200 OK):**
```json
{
  "id": "exec-123",
  "workflow_id": "wf-124",
  "workflow_name": "Expense Approval",
  "status": "completed",
  "input": {
    "document_id": "doc-123",
    "amount": 1000,
    "description": "Team lunch"
  },
  "output": {
    "approved": true,
    "approved_by": "user-456",
    "approved_at": "2023-01-01T10:30:00Z"
  },
  "error": null,
  "execution_logs": [
    {
      "timestamp": "2023-01-01T10:00:00Z",
      "level": "info",
      "message": "Workflow execution started",
      "data": {}
    },
    {
      "timestamp": "2023-01-01T10:15:00Z",
      "level": "info",
      "message": "Approval requested from finance department",
      "data": {
        "approvers": ["user-456"]
      }
    },
    {
      "timestamp": "2023-01-01T10:30:00Z",
      "level": "info",
      "message": "Approval granted by user-456",
      "data": {
        "comment": "Approved as per policy"
      }
    },
    {
      "timestamp": "2023-01-01T10:30:00Z",
      "level": "info",
      "message": "Workflow completed successfully",
      "data": {}
    }
  ],
  "created_by": "user-123",
  "started_at": "2023-01-01T10:00:00Z",
  "completed_at": "2023-01-01T10:30:00Z",
  "duration_seconds": 1800,
  "created_at": "2023-01-01T10:00:00Z",
  "updated_at": "2023-01-01T10:30:00Z"
}
```

## Workflow Actions

### Get Available Actions

**Endpoint:** `GET /api/workflows/actions`

**Response (200 OK):**
```json
{
  "actions": [
    {
      "id": "send_email",
      "name": "Send Email",
      "description": "Send an email notification",
      "icon": "mail",
      "schema": {
        "type": "object",
        "required": ["to", "subject", "body"],
        "properties": {
          "to": {
            "type": "string",
            "title": "Recipient Email",
            "format": "email"
          },
          "subject": {
            "type": "string",
            "title": "Email Subject"
          },
          "body": {
            "type": "string",
            "title": "Email Body",
            "format": "textarea"
          }
        }
      }
    },
    {
      "id": "create_jira_ticket",
      "name": "Create Jira Ticket",
      "description": "Create a new Jira ticket",
      "icon": "external-link",
      "schema": {
        "type": "object",
        "required": ["project", "summary", "description"],
        "properties": {
          "project": {
            "type": "string",
            "title": "Project Key"
          },
          "summary": {
            "type": "string",
            "title": "Summary"
          },
          "description": {
            "type": "string",
            "title": "Description",
            "format": "markdown"
          },
          "issue_type": {
            "type": "string",
            "title": "Issue Type",
            "default": "Task",
            "enum": ["Task", "Bug", "Story", "Epic"]
          }
        }
      }
    }
  ]
}
```

## Workflow Webhooks

### Create Webhook

**Endpoint:** `POST /api/workflows/:id/webhooks`

**Request Body:**
```json
{
  "name": "Stripe Payment Success",
  "event": "payment.succeeded",
  "url": "https://api.woflo.com/webhooks/stripe/payment-success",
  "secret": "whsec_...",
  "enabled": true,
  "headers": {
    "X-Custom-Header": "custom-value"
  },
  "payload_template": "{ \"amount\": {{payload.amount}}, \"customer\": {{payload.customer}} }"
}
```

**Response (201 Created):**
```json
{
  "id": "wh_123",
  "name": "Stripe Payment Success",
  "event": "payment.succeeded",
  "url": "https://api.woflo.com/webhooks/stripe/payment-success",
  "enabled": true,
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

### List Webhooks

**Endpoint:** `GET /api/workflows/:id/webhooks`

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "wh_123",
      "name": "Stripe Payment Success",
      "event": "payment.succeeded",
      "url": "https://api.woflo.com/webhooks/stripe/payment-success",
      "enabled": true,
      "created_at": "2023-01-01T00:00:00Z",
      "updated_at": "2023-01-01T00:00:00Z"
    }
  ]
}
```

## WebSocket Events

### Connection

Connect to: `wss://api.woflo.com/v1/ws`

**Authentication:**
Include the JWT token in the query string:
`wss://api.woflo.com/v1/ws?token=your_jwt_token`

### Events

#### workflow.instance.created
Sent when a new workflow instance is created.

**Payload:**
```json
{
  "event": "workflow.instance.created",
  "data": {
    "id": "exec-123",
    "workflow_id": "wf-124",
    "workflow_name": "Expense Approval",
    "status": "pending",
    "created_by": "user-123",
    "created_at": "2023-01-01T10:00:00Z"
  }
}
```

#### workflow.instance.updated
Sent when a workflow instance is updated.

**Payload:**
```json
{
  "event": "workflow.instance.updated",
  "data": {
    "id": "exec-123",
    "status": "completed",
    "updated_at": "2023-01-01T10:30:00Z"
  }
}
```

#### workflow.action.required
Sent when an action requires user input.

**Payload:**
```json
{
  "event": "workflow.action.required",
  "data": {
    "id": "action-123",
    "workflow_instance_id": "exec-123",
    "action_type": "approval",
    "assigned_to": ["user-456"],
    "due_at": "2023-01-08T10:00:00Z",
    "metadata": {
      "message": "Please review and approve this expense"
    },
    "created_at": "2023-01-01T10:00:00Z"
  }
}
```
