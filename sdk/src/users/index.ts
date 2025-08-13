import { HttpClient } from '../utils/httpClient';

export interface User {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  avatar_url?: string;
  role: string;
  status: 'active' | 'inactive' | 'suspended';
  last_login_at?: string;
  created_at: string;
  updated_at: string;
  metadata?: Record<string, any>;
}

export interface CreateUserInput {
  email: string;
  first_name: string;
  last_name: string;
  password: string;
  role?: string;
  status?: 'active' | 'inactive' | 'suspended';
  metadata?: Record<string, any>;
}

export interface UpdateUserInput {
  email?: string;
  first_name?: string;
  last_name?: string;
  role?: string;
  status?: 'active' | 'inactive' | 'suspended';
  metadata?: Record<string, any>;
}

export interface ListUsersParams {
  page?: number;
  limit?: number;
  search?: string;
  status?: string;
  role?: string;
  sort_by?: string;
  sort_order?: 'asc' | 'desc';
}

export class UserService {
  constructor(private http: HttpClient) {}

  /**
   * Get the current authenticated user's profile
   */
  async getCurrentUser(): Promise<User> {
    return this.http.get<User>('/users/me');
  }

  /**
   * Get a user by ID
   */
  async getUser(userId: string): Promise<User> {
    return this.http.get<User>(`/users/${userId}`);
  }

  /**
   * List users with optional filtering and pagination
   */
  async listUsers(params: ListUsersParams = {}): Promise<{ data: User[]; total: number }> {
    return this.http.get<{ data: User[]; total: number }>('/users', { params });
  }

  /**
   * Create a new user
   */
  async createUser(userData: CreateUserInput): Promise<User> {
    return this.http.post<User>('/users', userData);
  }

  /**
   * Update a user
   */
  async updateUser(userId: string, updates: UpdateUserInput): Promise<User> {
    return this.http.patch<User>(`/users/${userId}`, updates);
  }

  /**
   * Delete a user
   */
  async deleteUser(userId: string): Promise<{ success: boolean }> {
    return this.http.delete<{ success: boolean }>(`/users/${userId}`);
  }

  /**
   * Update the current user's profile
   */
  async updateProfile(updates: Omit<UpdateUserInput, 'role' | 'status'>): Promise<User> {
    return this.http.patch<User>('/users/me', updates);
  }

  /**
   * Change the current user's password
   */
  async changePassword(currentPassword: string, newPassword: string): Promise<{ success: boolean }> {
    return this.http.post<{ success: boolean }>('/users/me/change-password', {
      current_password: currentPassword,
      new_password: newPassword,
    });
  }

  /**
   * Upload a profile picture
   */
  async uploadAvatar(file: File, onProgress?: (progress: number) => void): Promise<{ url: string }> {
    const formData = new FormData();
    formData.append('file', file);

    return this.http.uploadFile<{ url: string }>(
      '/users/me/avatar',
      file,
      { file },
      onProgress ? (e) => {
        if (e.total) {
          onProgress(Math.round((e.loaded * 100) / e.total));
        }
      } : undefined
    );
  }

  /**
   * Remove the current user's avatar
   */
  async removeAvatar(): Promise<{ success: boolean }> {
    return this.http.delete<{ success: boolean }>('/users/me/avatar');
  }

  /**
   * Send a password reset email
   */
  async forgotPassword(email: string): Promise<{ success: boolean }> {
    return this.http.post<{ success: boolean }>('/auth/forgot-password', { email });
  }

  /**
   * Reset password with a token from email
   */
  async resetPassword(
    token: string,
    newPassword: string,
    confirmPassword: string
  ): Promise<{ success: boolean }> {
    return this.http.post<{ success: boolean }>('/auth/reset-password', {
      token,
      password: newPassword,
      password_confirmation: confirmPassword,
    });
  }
}

export default UserService;
