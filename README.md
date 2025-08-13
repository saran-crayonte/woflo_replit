# Workflow Automation Platform - Backend

A comprehensive Go backend API for the workflow automation platform using Fiber web framework and PostgreSQL database.

## 🚀 Features

- **Authentication & Authorization**: JWT-based auth with role-based permissions
- **Workflow Management**: Complete CRUD operations for workflows, nodes, and connections
- **Approval System**: Flexible approval workflows with multiple levels
- **Organizational Structure**: Department, role, and user management
- **Credential Management**: Secure storage of external service credentials
- **Execution Engine**: Workflow execution with monitoring and history
- **Audit Logging**: Comprehensive audit trail for all operations
- **File Upload**: Support for file attachments in approval requests

## 📋 Prerequisites

- Go 1.21 or higher
- PostgreSQL 13 or higher
- Redis (optional, for caching)

## 🛠 Installation

1. **Clone the repository**
   ```bash
   cd backend
   ```

2. **Install dependencies**
   ```bash
   go mod download
   ```

3. **Setup environment variables**
   ```bash
   cp .env.example .env
   # Edit .env with your configuration
   ```

4. **Setup PostgreSQL database**
   ```sql
   CREATE DATABASE workflow_automation;
   ```

5. **Run the application**
   ```bash
   go run main.go
   ```

The server will start on `http://localhost:8080`

## 🔧 Configuration

Key environment variables:

```env
# Database
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=password
DB_NAME=workflow_automation

# Server
PORT=8080
JWT_SECRET=your-super-secret-jwt-key

# CORS (for frontend integration)
CORS_ORIGINS=http://localhost:3000,http://localhost:5173
```

## 📡 API Endpoints

### Authentication
- `POST /api/auth/register` - Register new user
- `POST /api/auth/login` - User login
- `POST /api/auth/logout` - User logout
- `GET /api/auth/me` - Get current user
- `POST /api/auth/refresh` - Refresh JWT token
- `POST /api/auth/change-password` - Change password

### Workflows
- `GET /api/workflows` - List workflows (with pagination)
- `POST /api/workflows` - Create new workflow
- `GET /api/workflows/:id` - Get workflow details
- `PUT /api/workflows/:id` - Update workflow
- `DELETE /api/workflows/:id` - Delete workflow

### Workflow Nodes
- `POST /api/workflows/:id/nodes` - Add node to workflow
- `PUT /api/workflows/:id/nodes/:nodeId` - Update node
- `DELETE /api/workflows/:id/nodes/:nodeId` - Delete node

### Workflow Connections
- `POST /api/workflows/:id/connections` - Create connection between nodes
- `DELETE /api/workflows/:id/connections/:connectionId` - Delete connection

## 🔗 Frontend Integration

### 1. Authentication Integration

Replace the mock authentication in your frontend components:

```typescript
// In App.tsx - Replace handleWorkflowSave function
const handleWorkflowSave = useCallback(async () => {
  try {
    const response = await fetch(`/api/workflows/${currentWorkflowId}`, {
      method: 'PUT',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${authToken}`, // Add JWT token
      },
      body: JSON.stringify({
        name: currentWorkflow.name,
        // Add other workflow data
      }),
    });
    
    if (response.ok) {
      toast.success('Workflow saved successfully');
    } else {
      toast.error('Failed to save workflow');
    }
  } catch (error) {
    toast.error('Failed to save workflow');
  }
}, [currentWorkflowId, authToken]);
```

### 2. Workflow Management Integration

```typescript
// In WorkflowManagement.tsx - Replace mock data with API calls
const fetchWorkflows = async () => {
  try {
    const response = await fetch('/api/workflows', {
      headers: {
        'Authorization': `Bearer ${authToken}`,
      },
    });
    const data = await response.json();
    setWorkflows(data.workflows);
  } catch (error) {
    console.error('Failed to fetch workflows:', error);
  }
};
```

### 3. Approval System Integration

```typescript
// In ApprovalRequestForm.tsx - Replace handleSubmit function
const handleSubmit = async (e: React.FormEvent) => {
  e.preventDefault();
  
  if (!validateForm()) {
    toast.error('Please fix the errors in the form');
    return;
  }

  setIsSubmitting(true);
  
  try {
    const response = await fetch('/api/approvals/requests', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${authToken}`,
      },
      body: JSON.stringify({
        approval_type_id: selectedApprovalType.id,
        title: generateTitle(),
        description: generateDescription(),
        data: formData,
        priority: determinePriority(),
      }),
    });

    if (response.ok) {
      const result = await response.json();
      onSubmit(result);
      toast.success('Approval request submitted successfully!');
    } else {
      toast.error('Failed to submit approval request');
    }
  } catch (error) {
    toast.error('Failed to submit approval request');
  } finally {
    setIsSubmitting(false);
  }
};
```

### 4. Organizational Structure Integration

```typescript
// In OrganizationalStructure.tsx - Replace mock data with API calls
const handleExport = async () => {
  try {
    const response = await fetch('/api/organization/export', {
      headers: {
        'Authorization': `Bearer ${authToken}`,
      },
    });
    
    if (response.ok) {
      const blob = await response.blob();
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `organizational-structure-${new Date().toISOString().split('T')[0]}.json`;
      a.click();
      toast.success('Organizational structure exported successfully');
    }
  } catch (error) {
    toast.error('Failed to export organizational structure');
  }
};
```

### 5. Real-time Updates (Optional)

For real-time workflow execution updates, you can integrate WebSockets:

```typescript
// Add WebSocket connection for real-time updates
const wsConnect = () => {
  const ws = new WebSocket(`ws://localhost:8080/ws/workflows/${workflowId}`);
  
  ws.onmessage = (event) => {
    const update = JSON.parse(event.data);
    // Update workflow execution status in real-time
    updateWorkflowStatus(update);
  };
};
```

## 🗄️ Database Schema

The backend automatically creates and manages the following tables:

- `users` - User accounts and profiles
- `departments` - Organizational departments
- `roles` - User roles and permissions
- `workflows` - Workflow definitions
- `workflow_nodes` - Individual workflow nodes
- `workflow_connections` - Connections between nodes
- `workflow_executions` - Workflow execution instances
- `node_executions` - Individual node execution results
- `approval_types` - Approval type configurations
- `approval_fields` - Dynamic form fields for approvals
- `approval_levels` - Approval hierarchy levels
- `approval_requests` - Submitted approval requests
- `approval_actions` - Actions taken on approvals
- `approval_request_files` - File attachments
- `credentials` - Stored service credentials
- `audit_logs` - System audit trail
- `user_sessions` - Active user sessions

## 🔐 Security Features

- JWT-based authentication with refresh tokens
- Password hashing using bcrypt
- Role-based access control (RBAC)
- Session management with automatic expiration
- CORS protection
- Input validation and sanitization
- Audit logging for all operations
- Secure credential storage

## 📊 Development

### Running Tests
```bash
go test ./...
```

### Building for Production
```bash
go build -o workflow-automation
```

### Database Migrations
The application automatically runs migrations on startup using GORM's AutoMigrate feature.

## 🚀 Deployment

### Docker Deployment
```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o main .

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /app/main .
CMD ["./main"]
```

### Environment Variables for Production
```env
APP_ENV=production
JWT_SECRET=your-production-secret-key
DB_HOST=your-production-db-host
CORS_ORIGINS=https://your-frontend-domain.com
```

## 📝 API Documentation

Detailed API documentation can be generated using Swagger/OpenAPI. The endpoints follow RESTful conventions and return JSON responses.

### Response Format
```json
{
  "data": {},
  "message": "Success",
  "pagination": {
    "page": 1,
    "limit": 10,
    "total": 100,
    "pages": 10
  }
}
```

### Error Format
```json
{
  "error": true,
  "message": "Error description",
  "code": 400,
  "details": {}
}
```

## 🤝 Contributing

1. Follow Go coding standards
2. Add tests for new features
3. Update documentation
4. Use meaningful commit messages

## 📄 License

This project is licensed under the MIT License.