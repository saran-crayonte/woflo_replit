import { HttpClient, ApiError } from '../utils/httpClient';
import { storage } from '../utils/storage';

export interface LoginCredentials {
  email: string;
  password: string;
}

export interface AuthResponse {
  token: string;
  refresh_token: string;
  user: {
    id: string;
    email: string;
    name: string;
    role: string;
    avatar_url?: string;
  };
}

export interface UserProfile {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  full_name: string;
  avatar_url?: string;
  role: string;
  department_id?: string;
  position?: string;
  phone?: string;
  timezone?: string;
  is_active: boolean;
  last_login_at?: string;
  created_at: string;
  updated_at: string;
}

export class AuthService {
  private http: HttpClient;
  private static instance: AuthService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): AuthService {
    if (!AuthService.instance) {
      AuthService.instance = new AuthService(httpClient);
    }
    return AuthService.instance;
  }

  async login(credentials: LoginCredentials): Promise<AuthResponse> {
    try {
      const response = await this.http.post<AuthResponse>('/auth/login', credentials);
      this.http.setAuthToken(response.token);
      return response;
    } catch (error) {
      throw this.handleAuthError(error);
    }
  }

  async refreshToken(refreshToken: string): Promise<{ token: string; refresh_token: string }> {
    try {
      const response = await this.http.post<{ token: string; refresh_token: string }>(
        '/auth/refresh',
        {},
        {
          headers: {
            Authorization: `Bearer ${refreshToken}`,
          },
        }
      );
      this.http.setAuthToken(response.token);
      return response;
    } catch (error) {
      this.logout();
      throw this.handleAuthError(error);
    }
  }

  async logout(): Promise<void> {
    try {
      await this.http.post('/auth/logout', {});
    } catch (error) {
      // Even if the logout API call fails, we still want to clear the local auth state
      console.warn('Logout API call failed, but clearing local auth state', error);
    } finally {
      this.clearAuth();
    }
  }

  async getCurrentUser(): Promise<UserProfile> {
    return this.http.get<UserProfile>('/users/me');
  }

  async updateProfile(updates: Partial<UserProfile>): Promise<UserProfile> {
    return this.http.put<UserProfile>('/users/me', updates);
  }

  async changePassword(currentPassword: string, newPassword: string): Promise<void> {
    await this.http.put('/auth/change-password', {
      current_password: currentPassword,
      new_password: newPassword,
      new_password_confirmation: newPassword,
    });
  }

  async forgotPassword(email: string): Promise<void> {
    await this.http.post('/auth/forgot-password', { email });
  }

  async resetPassword(token: string, password: string): Promise<void> {
    await this.http.post('/auth/reset-password', {
      token,
      password,
      password_confirmation: password,
    });
  }

  isAuthenticated(): boolean {
    return !!this.http.getAuthToken();
  }

  private clearAuth(): void {
    this.http.clearAuthToken();
    // Clear any other auth-related data from storage
    storage.removeItem('user_profile');
  }

  private handleAuthError(error: any): Error {
    if (error instanceof ApiError) {
      // Handle specific auth errors
      if (error.status === 401) {
        return new Error('Invalid email or password');
      }
      if (error.status === 403) {
        return new Error('Your account has been deactivated');
      }
    }
    return error instanceof Error ? error : new Error('Authentication failed');
  }
}

export default AuthService;
