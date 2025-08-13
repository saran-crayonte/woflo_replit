# Users API

This document describes the user management endpoints for the Woflo API.

## Table of Contents
- [Get Current User](#get-current-user)
- [Get User by ID](#get-user-by-id)
- [Update Current User](#update-current-user)
- [Get User's Teams](#get-users-teams)
- [Update User's Profile Picture](#update-users-profile-picture)

## Get Current User

Retrieve the currently authenticated user's information.

**Endpoint:** `GET /api/users/me`

**Response (200 OK):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "user@example.com",
  "first_name": "John",
  "last_name": "Doe",
  "full_name": "John Doe",
  "avatar_url": "https://example.com/avatars/123.jpg",
  "role": "admin",
  "department_id": "dept-123",
  "position": "Senior Developer",
  "phone": "+1234567890",
  "timezone": "America/New_York",
  "is_active": true,
  "last_login_at": "2023-01-01T12:00:00Z",
  "created_at": "2022-01-01T00:00:00Z",
  "updated_at": "2023-01-01T00:00:00Z"
}
```

## Get User by ID

Retrieve a user's information by their ID.

**Endpoint:** `GET /api/users/:id`

**Response (200 OK):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "user@example.com",
  "first_name": "John",
  "last_name": "Doe",
  "full_name": "John Doe",
  "avatar_url": "https://example.com/avatars/123.jpg",
  "role": "admin",
  "department": {
    "id": "dept-123",
    "name": "Engineering"
  },
  "position": "Senior Developer",
  "is_active": true,
  "created_at": "2022-01-01T00:00:00Z"
}
```

## Update Current User

Update the currently authenticated user's information.

**Endpoint:** `PUT /api/users/me`

**Request Body:**
```json
{
  "first_name": "John",
  "last_name": "Doe",
  "phone": "+1234567890",
  "timezone": "America/New_York",
  "position": "Senior Developer"
}
```

**Response (200 OK):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "user@example.com",
  "first_name": "John",
  "last_name": "Doe",
  "phone": "+1234567890",
  "timezone": "America/New_York",
  "position": "Senior Developer",
  "updated_at": "2023-01-02T10:30:00Z"
}
```

## Get User's Teams

Get all teams that the current user belongs to.

**Endpoint:** `GET /api/users/me/teams`

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "team-123",
      "name": "Frontend Team",
      "description": "Frontend development team",
      "role": "member",
      "joined_at": "2022-01-01T00:00:00Z"
    }
  ]
}
```

## Update User's Profile Picture

Upload a new profile picture for the current user.

**Endpoint:** `POST /api/users/me/avatar`

**Headers:**
```
Content-Type: multipart/form-data
```

**Form Data:**
- `file`: (binary) The image file to upload (JPG, PNG, or GIF, max 5MB)

**Response (200 OK):**
```json
{
  "avatar_url": "https://example.com/avatars/new-avatar.jpg",
  "message": "Profile picture updated successfully"
}
```

## Search Users

Search for users by name or email.

**Endpoint:** `GET /api/users/search`

**Query Parameters:**
- `q`: Search query (required)
- `limit`: Maximum number of results (default: 10)

**Response (200 OK):**
```json
{
  "data": [
    {
      "id": "user-123",
      "email": "john.doe@example.com",
      "name": "John Doe",
      "avatar_url": "https://example.com/avatars/123.jpg",
      "department": "Engineering"
    }
  ]
}
```
