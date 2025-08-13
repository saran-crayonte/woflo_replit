# Organization API

This document describes the organization management endpoints for the Woflo API.

## Table of Contents
- [Departments](#departments)
- [Teams](#teams)
- [Positions](#positions)
- [Organization Settings](#organization-settings)
- [Organization Members](#organization-members)

## Departments

### Get Departments

**Endpoint:** `GET /api/organization/departments`

**Query Parameters:**
- `parent_id` (string, optional): Filter by parent department ID
- `include_children` (boolean, optional): Include child departments (default: false)
- `include_members` (boolean, optional): Include department members (default: false)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "dept-123",
      "name": "Engineering",
      "description": "Software Development Department",
      "code": "ENG",
      "parent_id": null,
      "manager_id": "user-123",
      "member_count": 25,
      "budget": 1000000,
      "cost_center": "CC-123",
      "location": "San Francisco",
      "is_active": true,
      "created_at": "2023-01-01T00:00:00Z",
      "updated_at": "2023-01-01T00:00:00Z"
    }
  ]
}
```

### Create Department

**Endpoint:** `POST /api/organization/departments`

**Request Body:**
```json
{
  "name": "Quality Assurance",
  "description": "Quality Assurance and Testing",
  "code": "QA",
  "parent_id": "dept-123",
  "manager_id": "user-456",
  "budget": 500000,
  "cost_center": "CC-124",
  "location": "Remote"
}
```

**Response (201 Created):**
```json
{
  "id": "dept-124",
  "name": "Quality Assurance",
  "description": "Quality Assurance and Testing",
  "code": "QA",
  "parent_id": "dept-123",
  "manager_id": "user-456",
  "budget": 500000,
  "cost_center": "CC-124",
  "location": "Remote",
  "is_active": true,
  "created_at": "2023-01-02T00:00:00Z",
  "updated_at": "2023-01-02T00:00:00Z"
}
```

### Get Department

**Endpoint:** `GET /api/organization/departments/:id`

**Response (200 OK):**
```json
{
  "id": "dept-124",
  "name": "Quality Assurance",
  "description": "Quality Assurance and Testing",
  "code": "QA",
  "parent": {
    "id": "dept-123",
    "name": "Engineering"
  },
  "manager": {
    "id": "user-456",
    "name": "Alice Smith",
    "email": "alice@example.com",
    "avatar_url": "https://example.com/avatars/456.jpg"
  },
  "budget": 500000,
  "cost_center": "CC-124",
  "location": "Remote",
  "member_count": 10,
  "is_active": true,
  "created_at": "2023-01-02T00:00:00Z",
  "updated_at": "2023-01-02T00:00:00Z"
}
```

## Teams

### Get Teams

**Endpoint:** `GET /api/organization/teams`

**Query Parameters:**
- `department_id` (string, optional): Filter by department ID
- `include_members` (boolean, optional): Include team members (default: false)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "team-123",
      "name": "Frontend Team",
      "description": "Frontend Development Team",
      "department_id": "dept-123",
      "manager_id": "user-123",
      "member_count": 5,
      "is_active": true,
      "created_at": "2023-01-01T00:00:00Z",
      "updated_at": "2023-01-01T00:00:00Z"
    }
  ]
}
```

### Create Team

**Endpoint:** `POST /api/organization/teams`

**Request Body:**
```json
{
  "name": "Backend Team",
  "description": "Backend Development Team",
  "department_id": "dept-123",
  "manager_id": "user-789",
  "members": ["user-456", "user-789"]
}
```

**Response (201 Created):**
```json
{
  "id": "team-124",
  "name": "Backend Team",
  "description": "Backend Development Team",
  "department_id": "dept-123",
  "manager_id": "user-789",
  "member_count": 2,
  "is_active": true,
  "created_at": "2023-01-02T00:00:00Z",
  "updated_at": "2023-01-02T00:00:00Z"
}
```

## Positions

### Get Positions

**Endpoint:** `GET /api/organization/positions`

**Query Parameters:**
- `department_id` (string, optional): Filter by department ID

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "pos-123",
      "title": "Senior Software Engineer",
      "code": "SSE",
      "department_id": "dept-123",
      "is_management": false,
      "job_description": "Responsible for developing and maintaining software applications...",
      "requirements": [
        "5+ years of experience in software development",
        "Proficiency in Go, JavaScript, and related technologies"
      ],
      "created_at": "2023-01-01T00:00:00Z",
      "updated_at": "2023-01-01T00:00:00Z"
    }
  ]
}
```

## Organization Settings

### Get Organization Settings

**Endpoint:** `GET /api/organization/settings`

**Response (200 OK):**
```json
{
  "id": "org-123",
  "name": "Acme Inc.",
  "domain": "acme.com",
  "industry": "Technology",
  "size": "201-500",
  "website": "https://acme.com",
  "logo_url": "https://acme.com/logo.png",
  "primary_color": "#3498db",
  "secondary_color": "#2ecc71",
  "timezone": "America/New_York",
  "date_format": "MM/DD/YYYY",
  "time_format": "12h",
  "week_start": "monday",
  "default_language": "en",
  "enabled_modules": ["hr", "projects", "documents"],
  "settings": {
    "require_2fa": true,
    "password_policy": {
      "min_length": 8,
      "require_uppercase": true,
      "require_lowercase": true,
      "require_numbers": true,
      "require_symbols": true
    },
    "session_timeout": 1440
  },
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

### Update Organization Settings

**Endpoint:** `PUT /api/organization/settings`

**Request Body:**
```json
{
  "name": "Acme Corp.",
  "website": "https://acme-corp.com",
  "primary_color": "#2c3e50",
  "timezone": "America/Los_Angeles",
  "settings": {
    "require_2fa": true,
    "password_policy": {
      "min_length": 10,
      "require_uppercase": true,
      "require_lowercase": true,
      "require_numbers": true,
      "require_symbols": true
    },
    "session_timeout": 720
  }
}
```

**Response (200 OK):**
```json
{
  "id": "org-123",
  "name": "Acme Corp.",
  "domain": "acme.com",
  "website": "https://acme-corp.com",
  "primary_color": "#2c3e50",
  "timezone": "America/Los_Angeles",
  "updated_at": "2023-01-02T10:30:00Z"
}
```

## Organization Members

### Get Members

**Endpoint:** `GET /api/organization/members`

**Query Parameters:**
- `department_id` (string, optional): Filter by department ID
- `team_id` (string, optional): Filter by team ID
- `position_id` (string, optional): Filter by position ID
- `status` (string, optional): Filter by status (active, inactive, pending)
- `search` (string, optional): Search by name or email
- `page` (number, optional): Page number (default: 1)
- `limit` (number, optional): Items per page (default: 20)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "user-123",
      "employee_id": "EMP001",
      "first_name": "John",
      "last_name": "Doe",
      "email": "john.doe@example.com",
      "avatar_url": "https://example.com/avatars/123.jpg",
      "department": {
        "id": "dept-123",
        "name": "Engineering"
      },
      "position": {
        "id": "pos-123",
        "title": "Senior Software Engineer"
      },
      "teams": [
        {
          "id": "team-123",
          "name": "Frontend Team"
        }
      ],
      "manager": {
        "id": "user-456",
        "name": "Alice Smith",
        "email": "alice@example.com"
      },
      "hire_date": "2022-01-15",
      "status": "active",
      "work_schedule": {
        "type": "full_time",
        "hours_per_week": 40
      },
      "contact": {
        "phone": "+1234567890",
        "mobile": "+1987654321",
        "address": "123 Main St, San Francisco, CA 94105"
      },
      "created_at": "2022-01-15T00:00:00Z",
      "updated_at": "2023-01-01T00:00:00Z"
    }
  ],
  "pagination": {
    "total": 1,
    "count": 1,
    "per_page": 20,
    "current_page": 1,
    "total_pages": 1
  }
}
```

### Invite Member

**Endpoint:** `POST /api/organization/members/invite`

**Request Body:**
```json
{
  "email": "new.user@example.com",
  "first_name": "New",
  "last_name": "User",
  "department_id": "dept-123",
  "position_id": "pos-123",
  "team_ids": ["team-123"],
  "role": "user",
  "send_invitation": true,
  "custom_message": "Welcome to our team!"
}
```

**Response (201 Created):**
```json
{
  "id": "user-789",
  "email": "new.user@example.com",
  "first_name": "New",
  "last_name": "User",
  "invitation_sent": true,
  "invitation_url": "https://app.woflo.com/accept-invite?token=invite_token_here"
}
```

## WebSocket Events

### Connection

Connect to: `wss://api.woflo.com/v1/ws`

**Authentication:**
Include the JWT token in the query string:
`wss://api.woflo.com/v1/ws?token=your_jwt_token`

### Events

#### organization.member.added
Sent when a new member is added to the organization.

**Payload:**
```json
{
  "event": "organization.member.added",
  "data": {
    "id": "user-789",
    "email": "new.user@example.com",
    "first_name": "New",
    "last_name": "User",
    "department_id": "dept-123",
    "position_id": "pos-123",
    "added_by": "user-123",
    "added_at": "2023-01-02T10:30:00Z"
  }
}
```

#### organization.structure.updated
Sent when the organization structure is updated (departments, teams, etc.).

**Payload:**
```json
{
  "event": "organization.structure.updated",
  "data": {
    "type": "department",
    "action": "updated",
    "id": "dept-123",
    "name": "Engineering Department",
    "updated_by": "user-123",
    "updated_at": "2023-01-02T10:30:00Z"
  }
}
```

## Best Practices

1. **Hierarchy Management**: When working with departments and teams, always consider the hierarchical structure. Changes to parent departments may affect child departments.

2. **Data Validation**: Validate all input data, especially when creating or updating organization structures.

3. **Pagination**: Use pagination for member listings to improve performance with large organizations.

4. **Caching**: Cache organization structure data when possible to reduce database load.

5. **Permissions**: Implement proper permission checks for all organization management actions.

6. **Audit Logs**: Maintain audit logs for all organization structure changes.

7. **Bulk Operations**: For large organizations, consider implementing bulk operations for common tasks like member imports or department restructures.
