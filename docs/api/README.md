# Woflo API Documentation

Welcome to the Woflo API documentation. This guide provides comprehensive information about the available API endpoints, request/response formats, and example usage.

## Table of Contents

1. [Authentication](./auth/README.md)
2. [Users](./users/README.md)
3. [Approvals](./approvals/README.md)
4. [Workflows](./workflows/README.md)
5. [Organization](./organization/README.md)
6. [Files](./files/README.md)

## Base URL

```
https://api.woflo.com/v1
```

## Authentication

All API requests require an authentication token in the `Authorization` header:

```
Authorization: Bearer <your_jwt_token>
```

## Rate Limiting

- 1000 requests per hour per user
- 100 requests per minute per endpoint

## Error Responses

### Common Error Responses

**400 Bad Request:**
```json
{
  "error": "Validation failed",
  "details": {
    "field_name": "error description"
  }
}
```

**401 Unauthorized:**
```json
{
  "error": "Unauthorized - Invalid or expired token"
}
```

**403 Forbidden:**
```json
{
  "error": "You don't have permission to perform this action"
}
```

**404 Not Found:**
```json
{
  "error": "Resource not found"
}
```

**500 Internal Server Error:**
```json
{
  "error": "An unexpected error occurred"
}
```

## Best Practices

1. Always check the response status code
2. Handle errors gracefully
3. Implement retry logic for failed requests
4. Cache responses when appropriate
5. Use pagination for large data sets
6. Include proper error messages for users
7. Implement proper loading states

## Support

For any questions or issues, please contact support@woflo.com
