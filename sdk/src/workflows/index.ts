import { HttpClient } from '../utils/httpClient';

export interface Workflow {
  id: string;
  name: string;
  description?: string;
  version: number;
  status: 'draft' | 'active' | 'archived';
  icon: string;
  color: string;
  definition: {
    nodes: WorkflowNode[];
    connections: WorkflowConnection[];
  };
  variables?: WorkflowVariable[];
  permissions?: {
    view: string[];
    edit: string[];
    execute: string[];
  };
  created_by: string;
  updated_by: string;
  created_at: string;
  updated_at: string;
}

export interface WorkflowNode {
  id: string;
  type: string;
  name: string;
  position: { x: number; y: number };
  data?: Record<string, any>;
}

export interface WorkflowConnection {
  id: string;
  source: string;
  target: string;
  label?: string;
  condition?: string;
}

export interface WorkflowVariable {
  name: string;
  type: 'string' | 'number' | 'boolean' | 'object' | 'array';
  required?: boolean;
  default?: any;
  description?: string;
}

export interface WorkflowInstance {
  id: string;
  workflow_id: string;
  workflow_name: string;
  status: 'pending' | 'running' | 'completed' | 'failed' | 'cancelled';
  input: Record<string, any>;
  output?: Record<string, any>;
  error?: string;
  created_by: string;
  started_at?: string;
  completed_at?: string;
  cancelled_at?: string;
  created_at: string;
  updated_at: string;
}

export interface WorkflowAction {
  id: string;
  name: string;
  description?: string;
  icon: string;
  schema: Record<string, any>;
}

export interface WorkflowWebhook {
  id: string;
  name: string;
  event: string;
  url: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export class WorkflowService {
  private http: HttpClient;
  private static instance: WorkflowService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): WorkflowService {
    if (!WorkflowService.instance) {
      WorkflowService.instance = new WorkflowService(httpClient);
    }
    return WorkflowService.instance;
  }

  // Workflows
  async getWorkflows(params?: {
    status?: 'draft' | 'active' | 'archived';
    search?: string;
    sort?: string;
    order?: 'asc' | 'desc';
    page?: number;
    limit?: number;
  }): Promise<{ data: Workflow[]; pagination: any }> {
    return this.http.get('/workflows', params);
  }

  async getWorkflow(id: string): Promise<Workflow> {
    return this.http.get(`/workflows/${id}`);
  }

  async createWorkflow(data: Omit<Workflow, 'id' | 'created_at' | 'updated_at' | 'created_by' | 'updated_by' | 'version'>): Promise<Workflow> {
    return this.http.post('/workflows', data);
  }

  async updateWorkflow(id: string, data: Partial<Workflow>): Promise<Workflow> {
    return this.http.put(`/workflows/${id}`, data);
  }

  async deleteWorkflow(id: string): Promise<void> {
    await this.http.delete(`/workflows/${id}`);
  }

  // Workflow Execution
  async executeWorkflow(id: string, input: Record<string, any>): Promise<WorkflowInstance> {
    return this.http.post(`/workflows/${id}/execute`, { input });
  }

  // Workflow Instances
  async getWorkflowInstances(params?: {
    workflow_id?: string;
    status?: 'pending' | 'running' | 'completed' | 'failed' | 'cancelled';
    start_date?: string;
    end_date?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: WorkflowInstance[]; pagination: any }> {
    return this.http.get('/workflows/instances', params);
  }

  async getWorkflowInstance(id: string): Promise<WorkflowInstance> {
    return this.http.get(`/workflows/instances/${id}`);
  }

  async cancelWorkflowInstance(id: string): Promise<void> {
    await this.http.post(`/workflows/instances/${id}/cancel`, {});
  }

  // Workflow Actions
  async getAvailableActions(): Promise<{ actions: WorkflowAction[] }> {
    return this.http.get('/workflows/actions');
  }

  // Webhooks
  async createWebhook(workflowId: string, data: {
    name: string;
    event: string;
    url: string;
    enabled?: boolean;
    secret?: string;
    headers?: Record<string, string>;
    payload_template?: string;
  }): Promise<WorkflowWebhook> {
    return this.http.post(`/workflows/${workflowId}/webhooks`, data);
  }

  async getWebhooks(workflowId: string): Promise<{ data: WorkflowWebhook[] }> {
    return this.http.get(`/workflows/${workflowId}/webhooks`);
  }

  async updateWebhook(workflowId: string, webhookId: string, data: Partial<WorkflowWebhook>): Promise<WorkflowWebhook> {
    return this.http.put(`/workflows/${workflowId}/webhooks/${webhookId}`, data);
  }

  async deleteWebhook(workflowId: string, webhookId: string): Promise<void> {
    await this.http.delete(`/workflows/${workflowId}/webhooks/${webhookId}`);
  }

  // Workflow Versions
  async getWorkflowVersions(workflowId: string): Promise<{ data: Workflow[] }> {
    return this.http.get(`/workflows/${workflowId}/versions`);
  }

  async getWorkflowVersion(workflowId: string, version: number): Promise<Workflow> {
    return this.http.get(`/workflows/${workflowId}/versions/${version}`);
  }

  async restoreWorkflowVersion(workflowId: string, version: number): Promise<Workflow> {
    return this.http.post(`/workflows/${workflowId}/versions/${version}/restore`, {});
  }
}

export default WorkflowService;
