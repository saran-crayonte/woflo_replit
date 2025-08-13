import { HttpClient } from './utils/httpClient';
import { AuthService, AuthResponse, LoginCredentials, UserProfile } from './auth';
import { UserService } from './users';
import { NodeService, NodeType, NodeTypeDB, NodeConfig } from './nodes';

export * from './auth';
export * from './users';
export * from './nodes';

export interface WofloSDKConfig {
  baseURL?: string;
  token?: string;
}

export class WofloSDK {
  private http: HttpClient;
  public auth: AuthService;
  public users: UserService;
  public nodes: NodeService;

  constructor(config: WofloSDKConfig = {}) {
    this.http = new HttpClient(config.baseURL);
    
    if (config.token) {
      this.http.setAuthToken(config.token);
    }

    // Initialize services
    this.auth = AuthService.getInstance(this.http);
    this.users = new UserService(this.http);
    this.nodes = NodeService.getInstance(this.http);
  }

  // Helper method to check authentication
  isAuthenticated(): boolean {
    return this.auth.isAuthenticated();
  }

  // Method to set auth token manually
  setAuthToken(token: string): void {
    this.http.setAuthToken(token);
  }

  // Method to clear auth token
  clearAuth(): void {
    this.http.clearAuthToken();
  }
}

// Create a default instance for easier importing
export const woflo = new WofloSDK({
  baseURL: typeof window !== 'undefined' 
    ? window.location.origin + '/api/v1' 
    : 'https://api.woflo.com/v1'
});

// Export types
export type { AuthResponse, LoginCredentials, UserProfile };

export default WofloSDK;
