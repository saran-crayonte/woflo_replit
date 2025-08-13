import { HttpClient } from '../utils/httpClient';

export interface NodeType {
  id: string;
  name: string;
  category: string;
  icon: string;
  color: string;
  description: string;
  inputPort: number;
  outputPort: number;
  type: string;
}

export interface NodeTypeDB {
  id: string;
  type: string;
  type_data: Record<string, any>;
}

export interface NodeConfig {
  uid: string;
  node: string;
  config_data: Record<string, any>;
}

export class NodeService {
  private http: HttpClient;
  private static instance: NodeService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): NodeService {
    if (!NodeService.instance) {
      NodeService.instance = new NodeService(httpClient);
    }
    return NodeService.instance;
  }

  // Node Types
  async getNodeTypes(params?: {
    category?: string;
    search?: string;
    limit?: number;
    offset?: number;
  }): Promise<{ data: NodeType[]; total: number }> {
    return this.http.get('/node-types', { params });
  }

  async getNodeType(id: string): Promise<NodeType> {
    return this.http.get(`/node-types/${id}`);
  }

  async createNodeType(data: Omit<NodeType, 'id'>): Promise<NodeType> {
    return this.http.post('/node-types', data);
  }

  async updateNodeType(id: string, data: Partial<NodeType>): Promise<NodeType> {
    return this.http.put(`/node-types/${id}`, data);
  }

  async deleteNodeType(id: string): Promise<void> {
    return this.http.delete(`/node-types/${id}`);
  }

  // Node Configs
  async getNodeConfigs(params?: {
    node?: string;
    search?: string;
    limit?: number;
    offset?: number;
  }): Promise<{ data: NodeConfig[]; total: number }> {
    return this.http.get('/node-configs', { params });
  }

  async getNodeConfig(uid: string): Promise<NodeConfig> {
    return this.http.get(`/node-configs/${uid}`);
  }

  async createNodeConfig(data: Omit<NodeConfig, 'uid'>): Promise<NodeConfig> {
    return this.http.post('/node-configs', data);
  }

  async updateNodeConfig(uid: string, data: Partial<NodeConfig>): Promise<NodeConfig> {
    return this.http.put(`/node-configs/${uid}`, data);
  }

  async deleteNodeConfig(uid: string): Promise<void> {
    return this.http.delete(`/node-configs/${uid}`);
  }
}

export default NodeService;
