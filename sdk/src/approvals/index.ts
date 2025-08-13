import { HttpClient } from '../utils/httpClient';

export interface ApprovalRequest {
  id: string;
  title: string;
  description?: string;
  status: 'pending' | 'approved' | 'rejected' | 'cancelled' | 'in_progress';
  priority: 'low' | 'medium' | 'high' | 'urgent';
  requester_id: string;
  approver_ids: string[];
  approval_type_id: string;
  data: Record<string, any>;
  due_date?: string;
  created_at: string;
  updated_at: string;
}

export interface ApprovalType {
  id: string;
  name: string;
  description?: string;
  icon: string;
  color: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface ApprovalAction {
  id: string;
  request_id: string;
  action: 'approve' | 'reject' | 'request_changes' | 'comment';
  comment?: string;
  user_id: string;
  created_at: string;
}

export interface Comment {
  id: string;
  content: string;
  user_id: string;
  created_at: string;
  updated_at: string;
}

export interface ApprovalStats {
  total_requests: number;
  pending: number;
  approved: number;
  rejected: number;
  cancelled: number;
  avg_approval_time_hours: number;
  by_status: Array<{ status: string; count: number; percentage: number }>;
  by_priority: Array<{ priority: string; count: number; percentage: number }>;
}

export class ApprovalService {
  private http: HttpClient;
  private static instance: ApprovalService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): ApprovalService {
    if (!ApprovalService.instance) {
      ApprovalService.instance = new ApprovalService(httpClient);
    }
    return ApprovalService.instance;
  }

  // Approval Types
  async getApprovalTypes(params?: {
    is_active?: boolean;
    page?: number;
    limit?: number;
  }): Promise<{ data: ApprovalType[]; pagination: any }> {
    return this.http.get('/approvals/types', params);
  }

  async getApprovalType(id: string): Promise<ApprovalType> {
    return this.http.get(`/approvals/types/${id}`);
  }

  async createApprovalType(data: Omit<ApprovalType, 'id' | 'created_at' | 'updated_at'>): Promise<ApprovalType> {
    return this.http.post('/approvals/types', data);
  }

  async updateApprovalType(id: string, data: Partial<ApprovalType>): Promise<ApprovalType> {
    return this.http.put(`/approvals/types/${id}`, data);
  }

  async deleteApprovalType(id: string): Promise<void> {
    await this.http.delete(`/approvals/types/${id}`);
  }

  // Approval Requests
  async getApprovalRequests(params?: {
    status?: 'pending' | 'approved' | 'rejected' | 'cancelled' | 'in_progress';
    page?: number;
    limit?: number;
    search?: string;
    sort?: string;
    order?: 'asc' | 'desc';
  }): Promise<{ data: ApprovalRequest[]; pagination: any }> {
    return this.http.get('/approvals/requests', params);
  }

  async getApprovalRequest(id: string): Promise<ApprovalRequest> {
    return this.http.get(`/approvals/requests/${id}`);
  }

  async createApprovalRequest(data: {
    approval_type_id: string;
    title: string;
    description?: string;
    priority: 'low' | 'medium' | 'high' | 'urgent';
    due_date?: string;
    data: Record<string, any>;
    assignee_ids: string[];
  }): Promise<ApprovalRequest> {
    return this.http.post('/approvals/requests', data);
  }

  async updateApprovalRequest(id: string, data: Partial<ApprovalRequest>): Promise<ApprovalRequest> {
    return this.http.put(`/approvals/requests/${id}`, data);
  }

  async deleteApprovalRequest(id: string): Promise<void> {
    await this.http.delete(`/approvals/requests/${id}`);
  }

  // Approval Actions
  async approveRequest(id: string, comment?: string): Promise<ApprovalAction> {
    return this.http.post(`/approvals/requests/${id}/approve`, { comment });
  }

  async rejectRequest(id: string, comment: string): Promise<ApprovalAction> {
    return this.http.post(`/approvals/requests/${id}/reject`, { comment });
  }

  async requestChanges(id: string, comment: string): Promise<ApprovalAction> {
    return this.http.post(`/approvals/requests/${id}/request-changes`, { comment });
  }

  // Comments
  async addComment(requestId: string, content: string): Promise<Comment> {
    return this.http.post(`/approvals/requests/${requestId}/comment`, { content });
  }

  async getComments(requestId: string): Promise<{ data: Comment[]; pagination: any }> {
    return this.http.get(`/approvals/requests/${requestId}/comments`);
  }

  // User-specific
  async getMyApprovals(params?: {
    status?: 'pending' | 'approved' | 'rejected' | 'cancelled' | 'in_progress';
    page?: number;
    limit?: number;
  }): Promise<{ data: ApprovalRequest[]; pagination: any }> {
    return this.http.get('/approvals/my-approvals', params);
  }

  // Statistics
  async getApprovalStats(params?: {
    start_date?: string;
    end_date?: string;
    approval_type_id?: string;
  }): Promise<ApprovalStats> {
    return this.http.get('/approvals/stats', params);
  }
}

export default ApprovalService;
