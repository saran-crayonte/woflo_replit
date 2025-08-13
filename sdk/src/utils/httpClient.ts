import axios, { AxiosError, AxiosInstance, AxiosRequestConfig, AxiosResponse, AxiosProgressEvent } from 'axios';
import { storage } from './storage';

export class ApiError extends Error {
  status: number;
  code?: string;
  details?: any;

  constructor(message: string, status: number, code?: string, details?: any) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
    
    // Set the prototype explicitly for TypeScript
    Object.setPrototypeOf(this, ApiError.prototype);
  }

  static fromError(error: any): ApiError {
    if (axios.isAxiosError(error)) {
      const response = error.response;
      if (response) {
        const { message, code, details } = response.data?.error || {};
        return new ApiError(
          message || error.message,
          response.status,
          code || error.code,
          details
        );
      }
      return new ApiError(error.message, 0, error.code);
    }
    return new ApiError(error.message || 'Unknown error', 0);
  }
}

export class HttpClient {
  private client: AxiosInstance;
  private baseURL: string;
  private token: string | null = null;

  constructor(baseURL: string = 'https://api.woflo.com/v1') {
    this.baseURL = baseURL.endsWith('/') ? baseURL.slice(0, -1) : baseURL;
    
    this.client = axios.create({
      baseURL: this.baseURL,
      headers: {
        'Content-Type': 'application/json',
        'Accept': 'application/json',
      },
      timeout: 30000, // 30 seconds
    });

    // Load token from storage if available
    this.token = storage.getItem('auth_token');
    if (this.token) {
      this.setAuthToken(this.token);
    }

    // Request interceptor for auth
    this.client.interceptors.request.use(
      (config) => {
        if (this.token) {
          config.headers.Authorization = `Bearer ${this.token}`;
        }
        return config;
      },
      (error) => {
        return Promise.reject(error);
      }
    );

    // Response interceptor for error handling
    this.client.interceptors.response.use(
      (response) => response,
      (error: AxiosError) => {
        if (error.response?.status === 401) {
          // Token expired or invalid
          this.clearAuthToken();
          // You might want to trigger a logout or token refresh flow here
        }
        return Promise.reject(ApiError.fromError(error));
      }
    );
  }

  setAuthToken(token: string): void {
    this.token = token;
    storage.setItem('auth_token', token);
    this.client.defaults.headers.common['Authorization'] = `Bearer ${token}`;
  }

  clearAuthToken(): void {
    this.token = null;
    storage.removeItem('auth_token');
    delete this.client.defaults.headers.common['Authorization'];
  }

  getAuthToken(): string | null {
    return this.token;
  }

  async request<T = any>(config: AxiosRequestConfig): Promise<T> {
    try {
      const response: AxiosResponse<T> = await this.client({
        ...config,
        url: config.url?.startsWith('http') ? config.url : `${this.baseURL}${config.url?.startsWith('/') ? '' : '/'}${config.url || ''}`,
      });
      return response.data;
    } catch (error) {
      throw ApiError.fromError(error);
    }
  }

  async get<T = any>(url: string, params?: any, config: AxiosRequestConfig = {}): Promise<T> {
    return this.request<T>({ ...config, method: 'GET', url, params });
  }

  async post<T = any>(url: string, data?: any, config: AxiosRequestConfig = {}): Promise<T> {
    return this.request<T>({ ...config, method: 'POST', url, data });
  }

  async put<T = any>(url: string, data?: any, config: AxiosRequestConfig = {}): Promise<T> {
    return this.request<T>({ ...config, method: 'PUT', url, data });
  }

  async patch<T = any>(url: string, data?: any, config: AxiosRequestConfig = {}): Promise<T> {
    return this.request<T>({ ...config, method: 'PATCH', url, data });
  }

  async delete<T = any>(url: string, config: AxiosRequestConfig = {}): Promise<T> {
    return this.request<T>({ ...config, method: 'DELETE', url });
  }

  // File upload helper
  async uploadFile<T = any>(
    url: string,
    file: File,
    data?: Record<string, any>,
    onUploadProgress?: (progressEvent: AxiosProgressEvent) => void,
    config: AxiosRequestConfig = {}
  ): Promise<T> {
    const formData = new FormData();
    formData.append('file', file);

    if (data) {
      Object.entries(data).forEach(([key, value]) => {
        if (value !== undefined && value !== null) {
          formData.append(key, value);
        }
      });
    }

    return this.request<T>({
      ...config,
      method: 'POST',
      url,
      data: formData,
      headers: {
        ...config.headers,
        'Content-Type': 'multipart/form-data',
      },
      onUploadProgress,
    });
  }
}
