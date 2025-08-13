# Authentication API

This document describes the authentication endpoints for the Woflo API.

## Table of Contents
- [Login](#login)
- [Refresh Token](#refresh-token)
- [Logout](#logout)
- [Forgot Password](#forgot-password)
- [Reset Password](#reset-password)

## Login

Authenticate a user and retrieve an access token.

**Endpoint:** `POST /api/auth/login`

**Request Body:**
```json
{
  "email": "user@example.com",
  "password": "your_secure_password"
}
```

**Response (200 OK):**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "email": "user@example.com",
    "name": "John Doe",
    "role": "admin"
  }
}
```

**Error Responses:**
- `400 Bad Request`: Invalid request format
- `401 Unauthorized`: Invalid credentials
- `429 Too Many Requests`: Too many login attempts

## Refresh Token

Refresh an expired access token using a refresh token.

**Endpoint:** `POST /api/auth/refresh`

**Request Headers:**
```
Authorization: Bearer <refresh_token>
```

**Response (200 OK):**
```json
{
  "token": "new_access_token_here",
  "refresh_token": "new_refresh_token_here"
}
```

## Logout

Invalidate the current user's session.

**Endpoint:** `POST /api/auth/logout`

**Response (200 OK):**
```json
{
  "message": "Successfully logged out"
}
```

## Forgot Password

Request a password reset email.

**Endpoint:** `POST /api/auth/forgot-password`

**Request Body:**
```json
{
  "email": "user@example.com"
}
```

**Response (200 OK):**
```json
{
  "message": "If an account exists with this email, a password reset link has been sent"
}
```

## Reset Password

Reset password using a token from the password reset email.

**Endpoint:** `POST /api/auth/reset-password`

**Request Body:**
```json
{
  "token": "reset_token_from_email",
  "password": "new_secure_password",
  "password_confirmation": "new_secure_password"
}
```

**Response (200 OK):**
```json
{
  "message": "Password has been reset successfully"
}
```

## Change Password

Change the current user's password.

**Endpoint:** `PUT /api/auth/change-password`

**Request Body:**
```json
{
  "current_password": "current_password",
  "new_password": "new_secure_password",
  "new_password_confirmation": "new_secure_password"
}
```

**Response (200 OK):**
```json
{
  "message": "Password updated successfully"
}
```
