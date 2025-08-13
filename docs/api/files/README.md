# Files API

This document describes the file management endpoints for the Woflo API.

## Table of Contents
- [Upload File](#upload-file)
- [Get File](#get-file)
- [Download File](#download-file)
- [List Files](#list-files)
- [Update File](#update-file)
- [Delete File](#delete-file)
- [Create Folder](#create-folder)
- [Share File](#share-file)
- [File Versions](#file-versions)
- [File Comments](#file-comments)

## Upload File

Upload a new file to the system.

**Endpoint:** `POST /api/files/upload`

**Headers:**
```
Content-Type: multipart/form-data
```

**Form Data:**
- `file` (binary, required): The file to upload
- `folder_id` (string, optional): ID of the folder to upload to
- `name` (string, optional): Custom file name (defaults to original filename)
- `description` (string, optional): File description
- `tags` (string, optional): Comma-separated list of tags
- `is_public` (boolean, optional): Whether the file is publicly accessible (default: false)

**Response (201 Created):**
```json
{
  "id": "file-123",
  "name": "document.pdf",
  "original_name": "original_document.pdf",
  "description": "Quarterly report",
  "size": 1048576,
  "mime_type": "application/pdf",
  "extension": "pdf",
  "url": "https://storage.woflo.com/files/document.pdf",
  "thumbnail_url": "https://storage.woflo.com/thumbnails/document.jpg",
  "folder_id": "folder-123",
  "created_by": "user-123",
  "updated_by": "user-123",
  "is_public": false,
  "tags": ["report", "q1"],
  "metadata": {
    "pages": 15,
    "dimensions": null,
    "duration": null
  },
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Get File

Retrieve file metadata by ID.

**Endpoint:** `GET /api/files/:id`

**Response (200 OK):**
```json
{
  "id": "file-123",
  "name": "document.pdf",
  "description": "Quarterly report",
  "size": 1048576,
  "mime_type": "application/pdf",
  "url": "https://storage.woflo.com/files/document.pdf",
  "thumbnail_url": "https://storage.woflo.com/thumbnails/document.jpg",
  "folder_id": "folder-123",
  "created_by": {
    "id": "user-123",
    "name": "John Doe",
    "email": "john@example.com",
    "avatar_url": "https://example.com/avatars/123.jpg"
  },
  "updated_by": {
    "id": "user-123",
    "name": "John Doe",
    "email": "john@example.com"
  },
  "is_public": false,
  "tags": ["report", "q1"],
  "metadata": {
    "pages": 15,
    "dimensions": null,
    "duration": null
  },
  "permissions": {
    "can_view": true,
    "can_edit": true,
    "can_share": true,
    "can_delete": true
  },
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Download File

Download a file by ID.

**Endpoint:** `GET /api/files/:id/download`

**Query Parameters:**
- `version` (string, optional): Specific version to download (default: latest)
- `disposition` (string, optional): Content-Disposition header value (inline, attachment; default: attachment)

**Response (200 OK):**
```
Content-Type: application/pdf
Content-Disposition: attachment; filename="document.pdf"
Content-Length: 1048576

[binary file content]
```

## List Files

List files with filtering and pagination.

**Endpoint:** `GET /api/files`

**Query Parameters:**
- `folder_id` (string, optional): Filter by folder ID
- `q` (string, optional): Search query
- `type` (string, optional): Filter by file type (image, document, video, audio, archive, other)
- `mime_type` (string, optional): Filter by MIME type
- `tag` (string, optional): Filter by tag
- `uploaded_by` (string, optional): Filter by uploader user ID
- `sort` (string, optional): Sort field (name, size, created_at, updated_at)
- `order` (string, optional): Sort order (asc, desc)
- `page` (number, optional): Page number (default: 1)
- `limit` (number, optional): Items per page (default: 20)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "file-123",
      "name": "document.pdf",
      "size": 1048576,
      "mime_type": "application/pdf",
      "thumbnail_url": "https://storage.woflo.com/thumbnails/document.jpg",
      "folder_id": "folder-123",
      "created_by": "user-123",
      "created_at": "2023-01-01T00:00:00Z",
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

## Update File

Update file metadata.

**Endpoint:** `PUT /api/files/:id`

**Request Body:**
```json
{
  "name": "Q1 Report 2023.pdf",
  "description": "Updated quarterly report for Q1 2023",
  "folder_id": "folder-124",
  "tags": ["report", "q1", "2023"],
  "is_public": false
}
```

**Response (200 OK):**
```json
{
  "id": "file-123",
  "name": "Q1 Report 2023.pdf",
  "description": "Updated quarterly report for Q1 2023",
  "folder_id": "folder-124",
  "tags": ["report", "q1", "2023"],
  "is_public": false,
  "updated_at": "2023-01-02T10:30:00Z"
}
```

## Delete File

Delete a file by ID.

**Endpoint:** `DELETE /api/files/:id`

**Query Parameters:**
- `permanent` (boolean, optional): If true, permanently deletes the file (default: false, moves to trash)

**Response (204 No Content):**
```
```

## Create Folder

Create a new folder.

**Endpoint:** `POST /api/files/folders`

**Request Body:**
```json
{
  "name": "Project Documents",
  "parent_id": "folder-123",
  "description": "All project-related documents",
  "is_public": false
}
```

**Response (201 Created):**
```json
{
  "id": "folder-124",
  "name": "Project Documents",
  "description": "All project-related documents",
  "parent_id": "folder-123",
  "path": "/Documents/Project Documents",
  "created_by": "user-123",
  "updated_by": "user-123",
  "item_count": 0,
  "is_public": false,
  "created_at": "2023-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Share File

Share a file with other users or teams.

**Endpoint:** `POST /api/files/:id/share`

**Request Body:**
```json
{
  "permissions": [
    {
      "type": "user",
      "id": "user-456",
      "role": "editor"
    },
    {
      "type": "team",
      "id": "team-123",
      "role": "viewer"
    },
    {
      "type": "role",
      "id": "admin",
      "role": "owner"
    }
  ],
  "message": "Here's the document we discussed",
  "notify": true
}
```

**Response (200 OK):**
```json
{
  "id": "file-123",
  "shares": [
    {
      "id": "share-123",
      "type": "user",
      "target_id": "user-456",
      "role": "editor",
      "shared_by": "user-123",
      "shared_at": "2023-01-02T10:30:00Z"
    },
    {
      "id": "share-124",
      "type": "team",
      "target_id": "team-123",
      "role": "viewer",
      "shared_by": "user-123",
      "shared_at": "2023-01-02T10:30:00Z"
    }
  ]
}
```

## File Versions

### Get File Versions

**Endpoint:** `GET /api/files/:id/versions`

**Response (200 OK):**
```json
{
  "data": [
    {
      "version": 2,
      "size": 1048576,
      "mime_type": "application/pdf",
      "created_by": "user-123",
      "created_at": "2023-01-02T10:30:00Z",
      "is_current": true
    },
    {
      "version": 1,
      "size": 1024000,
      "mime_type": "application/pdf",
      "created_by": "user-123",
      "created_at": "2023-01-01T00:00:00Z",
      "is_current": false
    }
  ]
}
```

### Restore File Version

**Endpoint:** `POST /api/files/:id/versions/:version/restore`

**Response (200 OK):**
```json
{
  "id": "file-123",
  "version": 1,
  "restored_at": "2023-01-03T15:45:00Z",
  "restored_by": "user-123"
}
```

## File Comments

### Add Comment

**Endpoint:** `POST /api/files/:id/comments`

**Request Body:**
```json
{
  "content": "Please review section 3.2",
  "mentions": ["user-456"],
  "x": 100,
  "y": 200,
  "page": 3
}
```

**Response (201 Created):**
```json
{
  "id": "comment-123",
  "file_id": "file-123",
  "content": "Please review section 3.2",
  "mentions": ["user-456"],
  "position": {
    "x": 100,
    "y": 200,
    "page": 3
  },
  "created_by": "user-123",
  "created_at": "2023-01-02T10:30:00Z",
  "updated_at": "2023-01-02T10:30:00Z"
}
```

### Get Comments

**Endpoint:** `GET /api/files/:id/comments`

**Query Parameters:**
- `resolved` (boolean, optional): Filter by resolved status
- `page` (number, optional): Page number (default: 1)
- `limit` (number, optional): Items per page (default: 20)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "comment-123",
      "file_id": "file-123",
      "content": "Please review section 3.2",
      "mentions": ["user-456"],
      "position": {
        "x": 100,
        "y": 200,
        "page": 3
      },
      "resolved": false,
      "resolved_by": null,
      "resolved_at": null,
      "created_by": {
        "id": "user-123",
        "name": "John Doe",
        "email": "john@example.com",
        "avatar_url": "https://example.com/avatars/123.jpg"
      },
      "replies": [
        {
          "id": "reply-123",
          "content": "I've reviewed it, looks good!",
          "created_by": "user-456",
          "created_at": "2023-01-02T11:30:00Z"
        }
      ],
      "created_at": "2023-01-02T10:30:00Z",
      "updated_at": "2023-01-02T10:30:00Z"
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

## WebSocket Events

### Connection

Connect to: `wss://api.woflo.com/v1/ws`

**Authentication:**
Include the JWT token in the query string:
`wss://api.woflo.com/v1/ws?token=your_jwt_token`

### Events

#### file.uploaded
Sent when a new file is uploaded.

**Payload:**
```json
{
  "event": "file.uploaded",
  "data": {
    "id": "file-123",
    "name": "document.pdf",
    "size": 1048576,
    "folder_id": "folder-123",
    "uploaded_by": "user-123",
    "uploaded_at": "2023-01-01T00:00:00Z"
  }
}
```

#### file.updated
Sent when a file is updated.

**Payload:**
```json
{
  "event": "file.updated",
  "data": {
    "id": "file-123",
    "name": "Q1 Report 2023.pdf",
    "updated_by": "user-123",
    "updated_at": "2023-01-02T10:30:00Z"
  }
}
```

#### file.comment.added
Sent when a new comment is added to a file.

**Payload:**
```json
{
  "event": "file.comment.added",
  "data": {
    "id": "comment-123",
    "file_id": "file-123",
    "content": "Please review section 3.2",
    "created_by": "user-123",
    "mentions": ["user-456"],
    "created_at": "2023-01-02T10:30:00Z"
  }
}
```

## Best Practices

1. **Chunked Uploads**: For large files (over 100MB), implement chunked uploads to handle network interruptions.

2. **Virus Scanning**: Always scan uploaded files for viruses before making them available for download.

3. **Rate Limiting**: Implement rate limiting to prevent abuse of the file upload endpoints.

4. **File Type Restrictions**: Restrict allowed file types based on your application's requirements.

5. **Metadata Extraction**: Extract and store useful metadata (image dimensions, document page count, etc.) during upload.

6. **Thumbnail Generation**: Generate thumbnails for images and previews for documents when possible.

7. **Access Control**: Implement proper access control checks for all file operations.

8. **Versioning**: Maintain file versions to allow rollback to previous versions.

9. **Cleanup**: Implement a job to clean up orphaned files and temporary uploads.

10. **CORS**: If allowing direct uploads from client-side, configure CORS headers appropriately.
