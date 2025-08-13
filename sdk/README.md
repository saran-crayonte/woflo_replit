# Woflo JavaScript/TypeScript SDK

Official JavaScript/TypeScript SDK for interacting with the Woflo API. This SDK provides a convenient way to integrate Woflo's features into your web applications.

## Features

- **Authentication**: Login, logout, token refresh, password reset
- **Users**: Manage user profiles and settings
- **Approvals**: Create and manage approval workflows
- **Workflows**: Design and execute business processes
- **Organization**: Manage departments, teams, and members
- **Files**: Upload, download, and manage files with versioning
- **TypeScript Support**: Full type definitions for all API responses and parameters

## Installation

### Using a CDN (browser only)

```html<!-- In your HTML -->
<script src="https://unpkg.com/axios/dist/axios.min.js"></script>
<script src="https://unpkg.com/jwt-decode/build/jwt-decode.min.js"></script>
<script src="path/to/woflo-sdk.umd.cjs"></script>

<script>
  const sdk = new WofloSDK({
    baseURL: 'https://your-woflo-instance.com/api/v1'
  });
  
  // Now you can use the SDK
  sdk.auth.login({
    email: 'user@example.com',
    password: 'password123'
  }).then(response => {
    console.log('Logged in!', response);
  }).catch(error => {
    console.error('Login failed', error);
  });
</script>
```

### Using ES Modules (recommended)

1. Install dependencies:
   ```bash
   npm install axios jwt-decode
   ```

2. Import and use the SDK:
   ```javascript
   import WofloSDK from './path/to/woflo-sdk.js';
   
   const sdk = new WofloSDK({
     baseURL: 'https://your-woflo-instance.com/api/v1'
   });
   
   // Use the SDK
   async function main() {
     try {
       const response = await sdk.auth.login({
         email: 'user@example.com',
         password: 'password123'
       });
       console.log('Logged in!', response);
     } catch (error) {
       console.error('Login failed', error);
     }
   }
   
   main();
   ```

## Development Setup

1. Clone the repository
2. Install dependencies:
   ```bash
   npm install
   ```

3. Build the SDK:
   ```bash
   npm run build
   ```
   This will create:
   - `dist/woflo-sdk.js` - ES Module version
   - `dist/woflo-sdk.umd.cjs` - UMD version (for browsers)
   - `dist/index.d.ts` - TypeScript type definitions

4. Start the development server with example:
   ```bash
   cd examples
   npm install
   npm run dev
   ```
   This will start a development server at http://localhost:3000

## API Reference

### Authentication

```typescript
// Initialize the SDK
const sdk = new WofloSDK({
  baseURL: 'https://your-woflo-instance.com/api/v1'
});

// Login
const authResponse = await sdk.auth.login({
  email: 'user@example.com',
  password: 'password123'
});

// Get current user
const currentUser = await sdk.auth.getCurrentUser();

// Logout
await sdk.auth.logout();
```

### Approvals

```typescript
// Get approval requests
const { data: requests } = await sdk.approvals.getApprovalRequests({
  status: 'pending',
  limit: 10
});

// Approve a request
await sdk.approvals.approveRequest('request-id', 'Looks good!');

// Reject a request
await sdk.approvals.rejectRequest('request-id', 'Needs more information');
```

### Workflows

```typescript
// Get workflows
const { data: workflows } = await sdk.workflows.getWorkflows();

// Execute a workflow
const instance = await sdk.workflows.executeWorkflow('workflow-id', {
  input: { /* your input data */ }
});
```

### Organization

```typescript
// Get organization details
const org = await sdk.organization.getOrganization();

// Get departments
const { data: departments } = await sdk.organization.getDepartments();

// Get members
const { data: members } = await sdk.organization.getMembers();
```

### Files

```typescript
// Upload a file
const fileInput = document.querySelector('input[type="file"]').files[0];
const uploadedFile = await sdk.files.uploadFile(fileInput, {
  folder_id: 'folder-id',
  is_public: false,
  onUploadProgress: (progressEvent) => {
    const percentCompleted = Math.round((progressEvent.loaded * 100) / progressEvent.total);
    console.log(`Upload progress: ${percentCompleted}%`);
  }
});

// Get file URL
const { url } = await sdk.files.getFileDownloadUrl(uploadedFile.id);
```

## Error Handling

The SDK throws `ApiError` for API errors, which includes:

- `message`: Error message
- `status`: HTTP status code
- `code`: Error code (if available)
- `details`: Additional error details (if available)

```typescript
try {
  await sdk.auth.login(/* ... */);
} catch (error) {
  if (error.status === 401) {
    console.error('Invalid credentials');
  } else {
    console.error('API Error:', error.message);
  }
}
```

## Browser Example

A complete browser example is available in the `examples/browser` directory. To run it:

1. Build the SDK:
   ```bash
   npm run build
   ```

2. Start the development server:
   ```bash
   cd examples
   npm install
   npm run dev
   ```

3. Open http://localhost:3000 in your browser

## License

MIT

## Support

For support, please contact your Woflo administrator or open an issue in the repository.
