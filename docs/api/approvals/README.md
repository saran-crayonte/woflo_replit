# Approvals API

This document describes the approval workflow endpoints for the Woflo API.

## Table of Contents
- [Approval Types](#approval-types)
- [Approval Requests](#approval-requests)
- [Approval Actions](#approval-actions)
- [Approval Comments](#approval-comments)
- [Approval Statistics](#approval-statistics)

## Approval Types

### Get Approval Types

**Endpoint:** `GET /api/approvals/types`

**Query Parameters:**
- `is_active` (boolean, optional): Filter by active status
- `limit` (number, optional): Number of items per page (default: 10)
- `page` (number, optional): Page number (default: 1)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "type-123",
      "name": "Document Approval",
      "description": "Approval workflow for documents",
      "icon": "file-text",
      "color": "#3498db",
      "is_active": true,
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

### Create Approval Type

**Endpoint:** `POST /api/approvals/types`

**Request Body:**
```json
{
  "name": "Expense Approval",
  "description": "Approval workflow for expense reports",
  "icon": "dollar-sign",
  "color": "#2ecc71",
  "is_active": true
}
```

**Response (201 Created):**
```json
{
  "id": "type-124",
  "name": "Expense Approval",
  "description": "Approval workflow for expense reports",
  "icon": "dollar-sign",
  "color": "#2ecc71",
  "is_active": true,
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Approval Requests

### Create Approval Request

**Endpoint:** `POST /api/approvals/requests`

**Request Body:**
```json
{
  "approval_type_id": "type-123",
  "title": "New Feature Implementation",
  "description": "Requesting approval for new feature implementation",
  "priority": "high",
  "due_date": "2023-02-01T00:00:00Z",
  "data": {
    "feature_name": "Dark Mode",
    "estimated_hours": 40,
    "impact": "high"
  },
  "assignee_ids": ["user-123", "user-456"]
}
```

**Response (201 Created):**
```json
{
  "id": "req-123",
  "title": "New Feature Implementation",
  "status": "pending",
  "priority": "high",
  "requester_id": "user-789",
  "assignee_ids": ["user-123", "user-456"],
  "created_at": "2023-01-01T00:00:00Z"
}
```

### Get Approval Request

**Endpoint:** `GET /api/approvals/requests/:id`

**Response (200 OK):**
```json
{
  "id": "req-123",
  "title": "New Feature Implementation",
  "description": "Requesting approval for new feature implementation",
  "status": "pending",
  "priority": "high",
  "requester": {
    "id": "user-789",
    "name": "John Requester",
    "email": "john@example.com",
    "avatar_url": "https://example.com/avatars/789.jpg"
  },
  "assignees": [
    {
      "id": "user-123",
      "name": "Alice Approver",
      "email": "alice@example.com",
      "avatar_url": "https://example.com/avatars/123.jpg"
    }
  ],
  "approval_type": {
    "id": "type-123",
    "name": "Feature Implementation",
    "icon": "code"
  },
  "data": {
    "feature_name": "Dark Mode",
    "estimated_hours": 40,
    "impact": "high"
  },
  "due_date": "2023-02-01T00:00:00Z",
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Approval Actions

### Approve Request

**Endpoint:** `POST /api/approvals/requests/:id/approve`

**Request Body:**
```json
{
  "comment": "This looks good to me!"
}
```

**Response (200 OK):**
```json
{
  "id": "action-123",
  "request_id": "req-123",
  "action": "approved",
  "comment": "This looks good to me!",
  "user": {
    "id": "user-123",
    "name": "Alice Approver",
    "email": "alice@example.com",
    "avatar_url": "https://example.com/avatars/123.jpg"
  },
  "created_at": "2023-01-02T10:30:00Z"
}
```

### Reject Request

**Endpoint:** `POST /api/approvals/requests/:id/reject`

**Request Body:**
```json
{
  "comment": "Needs more details about the implementation"
}
```

**Response (200 OK):**
```json
{
  "id": "action-124",
  "request_id": "req-123",
  "action": "rejected",
  "comment": "Needs more details about the implementation",
  "user": {
    "id": "user-123",
    "name": "Alice Approver",
    "email": "alice@example.com",
    "avatar_url": "https://example.com/avatars/123.jpg"
  },
  "created_at": "2023-01-02T10:35:00Z"
}
```

## Approval Comments

### Add Comment

**Endpoint:** `POST /api/approvals/requests/:id/comment`

**Request Body:**
```json
{
  "comment": "I'll review this by EOD"
}
```

**Response (201 Created):**
```json
{
  "id": "comment-123",
  "request_id": "req-123",
  "comment": "I'll review this by EOD",
  "user": {
    "id": "user-123",
    "name": "Alice Approver",
    "email": "alice@example.com",
    "avatar_url": "https://example.com/avatars/123.jpg"
  },
  "created_at": "2023-01-02T10:20:00Z",
  "updated_at": "2023-01-02T10:20:00Z"
}
```

### Get Comments

**Endpoint:** `GET /api/approvals/requests/:id/comments`

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "comment-123",
      "request_id": "req-123",
      "comment": "I'll review this by EOD",
      "user": {
        "id": "user-123",
        "name": "Alice Approver",
        "email": "alice@example.com",
        "avatar_url": "https://example.com/avatars/123.jpg"
      },
      "created_at": "2023-01-02T10:20:00Z",
      "updated_at": "2023-01-02T10:20:00Z"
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

## Approval Statistics

### Get Approval Stats

**Endpoint:** `GET /api/approvals/stats`

**Query Parameters:**
- `start_date` (string, optional): Start date in YYYY-MM-DD format
- `end_date` (string, optional): End date in YYYY-MM-DD format
- `approval_type_id` (string, optional): Filter by approval type ID

**Response (200 OK):**
```json
{
  "total_requests": 100,
  "pending": 25,
  "approved": 60,
  "rejected": 10,
  "cancelled": 5,
  "avg_approval_time_hours": 12.5,
  "by_status": [
    { "status": "pending", "count": 25, "percentage": 25 },
    { "status": "approved", "count": 60, "percentage": 60 },
    { "status": "rejected", "count": 10, "percentage": 10 },
    { "status": "cancelled", "count": 5, "percentage": 5 }
  ],
  "by_priority": [
    { "priority": "low", "count": 20, "percentage": 20 },
    { "priority": "medium", "count": 50, "percentage": 50 },
    { "priority": "high", "count": 25, "percentage": 25 },
    { "priority": "urgent", "count": 5, "percentage": 5 }
  ]
}
```

### Get My Approvals

**Endpoint:** `GET /api/approvals/my-approvals`

**Query Parameters:**
- `status` (string, optional): Filter by status (pending, approved, rejected, cancelled, in_progress)
- `page` (number, optional): Page number (default: 1)
- `limit` (number, optional): Items per page (default: 10)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "req-123",
      "title": "New Feature Implementation",
      "status": "pending",
      "priority": "high",
      "requester": {
        "id": "user-789",
        "name": "John Requester",
        "email": "john@example.com",
        "avatar_url": "https://example.com/avatars/789.jpg"
      },
      "approval_type": {
        "id": "type-123",
        "name": "Feature Implementation",
        "icon": "code"
      },
      "due_date": "2023-02-01T00:00:00Z",
      "created_at": "2023-01-01T00:00:00Z"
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

## WebSocket Events

### Connection

Connect to: `wss://api.woflo.com/v1/ws`

**Authentication:**
Include the JWT token in the query string:
`wss://api.woflo.com/v1/ws?token=your_jwt_token`

### Events

#### approval.created
Sent when a new approval request is created that the user has access to.

**Payload:**
```json
{
  "event": "approval.created",
  "data": {
    "id": "req-123",
    "title": "New Feature Implementation",
    "status": "pending",
    "requester_id": "user-789",
    "approval_type_id": "type-123",
    "created_at": "2023-01-01T00:00:00Z"
  }
}
```

#### approval.updated
Sent when an approval request is updated.

**Payload:**
```json
{
  "event": "approval.updated",
  "data": {
    "id": "req-123",
    "status": "approved",
    "updated_at": "2023-01-02T10:30:00Z"
  }
}
```

#### comment.added
Sent when a new comment is added to an approval request.

**Payload:**
```json
{
  "event": "comment.added",
  "data": {
    "id": "comment-123",
    "request_id": "req-123",
    "user_id": "user-123",
    "comment": "I'll review this by EOD",
    "created_at": "2023-01-02T10:20:00Z"
  }
}
```

## Best Practices

1. **Error Handling**: Always check the response status code and handle errors appropriately.
2. **Pagination**: For endpoints that return lists, implement pagination to handle large datasets.
3. **WebSockets**: Use WebSockets for real-time updates to provide a better user experience.
4. **Rate Limiting**: Be mindful of the rate limits and implement appropriate backoff strategies.
5. **Data Validation**: Always validate user input on the client side before sending requests.
6. **Loading States**: Show loading states during API calls to improve user experience.
7. **Caching**: Cache responses when appropriate to reduce server load and improve performance.
