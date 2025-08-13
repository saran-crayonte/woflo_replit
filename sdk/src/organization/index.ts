import { HttpClient } from '../utils/httpClient';

export interface Organization {
  uid: string;
  name: string;
  slug: string;
  logo_url?: string;
  timezone: string;
  locale: string;
  created_at: string;
  updated_at: string;
  settings: {
    theme: 'light' | 'dark' | 'system';
    date_format: string;
    time_format: string;
    notifications: {
      email: boolean;
      push: boolean;
      in_app: boolean;
    };
  };
}

export interface OrganizationMember {
  uid: string;
  user_id: string;
  organization_id: string;
  role: 'admin' | 'member' | 'viewer';
  status: 'active' | 'pending' | 'suspended';
  created_at: string;
  updated_at: string;
  user: {
    uid: string;
    email: string;
    first_name: string;
    last_name: string;
    avatar_url?: string;
  };
}

export interface OrganizationInvite {
  uid: string;
  email: string;
  role: 'admin' | 'member' | 'viewer';
  status: 'pending' | 'accepted' | 'expired' | 'revoked';
  expires_at: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export class OrganizationService {
  private http: HttpClient;
  private static instance: OrganizationService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): OrganizationService {
    if (!OrganizationService.instance) {
      OrganizationService.instance = new OrganizationService(httpClient);
    }
    return OrganizationService.instance;
  }

  // Organization CRUD
  async getOrganization(): Promise<Organization> {
    return this.http.get('/organizations/me');
  }

  async updateOrganization(data: Partial<Organization>): Promise<Organization> {
    return this.http.patch('/organizations/me', data);
  }

  // Members
  async getMembers(params?: {
    status?: 'active' | 'pending' | 'suspended';
    role?: 'admin' | 'member' | 'viewer';
    search?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: OrganizationMember[]; pagination: any }> {
    return this.http.get('/organizations/members', { params });
  }

  async updateMemberRole(
    memberId: string,
    role: 'admin' | 'member' | 'viewer'
  ): Promise<OrganizationMember> {
    return this.http.patch(`/organizations/members/${memberId}/role`, { role });
  }

  async removeMember(memberId: string): Promise<void> {
    return this.http.delete(`/organizations/members/${memberId}`);
  }

  // Invitations
  async inviteMember(data: {
    email: string;
    role: 'admin' | 'member' | 'viewer';
  }): Promise<OrganizationInvite> {
    return this.http.post('/organizations/invites', data);
  }

  async getInvitations(params?: {
    status?: 'pending' | 'accepted' | 'expired' | 'revoked';
    page?: number;
    limit?: number;
  }): Promise<{ data: OrganizationInvite[]; pagination: any }> {
    return this.http.get('/organizations/invites', { params });
  }

  async revokeInvitation(inviteId: string): Promise<void> {
    return this.http.delete(`/organizations/invites/${inviteId}`);
  }

  // Settings
  async updateSettings(settings: Partial<Organization['settings']>): Promise<Organization> {
    return this.http.patch('/organizations/settings', { settings });
  }
}

export default OrganizationService;

export interface Department {
  id: string;
  name: string;
  description?: string;
  parent_id?: string;
  manager_id?: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface Team {
  id: string;
  name: string;
  description?: string;
  department_id: string;
  manager_id?: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface Position {
  id: string;
  title: string;
  department_id: string;
  description?: string;
  is_leadership: boolean;
  created_at: string;
  updated_at: string;
}

export interface Member {
  id: string;
  user_id: string;
  email: string;
  first_name: string;
  last_name: string;
  full_name: string;
  avatar_url?: string;
  position_id?: string;
  position_title?: string;
  department_id?: string;
  department_name?: string;
  team_id?: string;
  team_name?: string;
  hire_date?: string;
  status: 'active' | 'inactive' | 'on_leave' | 'terminated';
  created_at: string;
  updated_at: string;
}

export interface Invitation {
  id: string;
  email: string;
  role: string;
  department_id?: string;
  team_id?: string;
  position_id?: string;
  invited_by: string;
  status: 'pending' | 'accepted' | 'expired' | 'revoked';
  expires_at: string;
  created_at: string;
  updated_at: string;
}

export class OrganizationService {
  private http: HttpClient;
  private static instance: OrganizationService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): OrganizationService {
    if (!OrganizationService.instance) {
      OrganizationService.instance = new OrganizationService(httpClient);
    }
    return OrganizationService.instance;
  }

  // Organization
  async getOrganization(): Promise<Organization> {
    return this.http.get('/organization');
  }

  async updateOrganization(data: Partial<Organization>): Promise<Organization> {
    return this.http.put('/organization', data);
  }

  // Departments
  async getDepartments(params?: {
    is_active?: boolean;
    search?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: Department[]; pagination: any }> {
    return this.http.get('/organization/departments', params);
  }

  async createDepartment(data: Omit<Department, 'id' | 'created_at' | 'updated_at'>): Promise<Department> {
    return this.http.post('/organization/departments', data);
  }

  async updateDepartment(id: string, data: Partial<Department>): Promise<Department> {
    return this.http.put(`/organization/departments/${id}`, data);
  }

  async deleteDepartment(id: string): Promise<void> {
    await this.http.delete(`/organization/departments/${id}`);
  }

  // Teams
  async getTeams(params?: {
    department_id?: string;
    is_active?: boolean;
    search?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: Team[]; pagination: any }> {
    return this.http.get('/organization/teams', params);
  }

  async createTeam(data: Omit<Team, 'id' | 'created_at' | 'updated_at'>): Promise<Team> {
    return this.http.post('/organization/teams', data);
  }

  async updateTeam(id: string, data: Partial<Team>): Promise<Team> {
    return this.http.put(`/organization/teams/${id}`, data);
  }

  async deleteTeam(id: string): Promise<void> {
    await this.http.delete(`/organization/teams/${id}`);
  }

  // Positions
  async getPositions(params?: {
    department_id?: string;
    search?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: Position[]; pagination: any }> {
    return this.http.get('/organization/positions', params);
  }

  async createPosition(data: Omit<Position, 'id' | 'created_at' | 'updated_at'>): Promise<Position> {
    return this.http.post('/organization/positions', data);
  }

  async updatePosition(id: string, data: Partial<Position>): Promise<Position> {
    return this.http.put(`/organization/positions/${id}`, data);
  }

  async deletePosition(id: string): Promise<void> {
    await this.http.delete(`/organization/positions/${id}`);
  }

  // Members
  async getMembers(params?: {
    department_id?: string;
    team_id?: string;
    position_id?: string;
    status?: string;
    search?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: Member[]; pagination: any }> {
    return this.http.get('/organization/members', params);
  }

  async getMember(id: string): Promise<Member> {
    return this.http.get(`/organization/members/${id}`);
  }

  async updateMember(id: string, data: Partial<Member>): Promise<Member> {
    return this.http.put(`/organization/members/${id}`, data);
  }

  // Invitations
  async getInvitations(params?: {
    status?: 'pending' | 'accepted' | 'expired' | 'revoked';
    page?: number;
    limit?: number;
  }): Promise<{ data: Invitation[]; pagination: any }> {
    return this.http.get('/organization/invitations', params);
  }

  async inviteMember(data: {
    email: string;
    role: string;
    department_id?: string;
    team_id?: string;
    position_id?: string;
  }): Promise<Invitation> {
    return this.http.post('/organization/invitations', data);
  }

  async resendInvitation(id: string): Promise<void> {
    await this.http.post(`/organization/invitations/${id}/resend`, {});
  }

  async revokeInvitation(id: string): Promise<void> {
    await this.http.delete(`/organization/invitations/${id}`);
  }

  // Organization Chart
  async getOrganizationChart(): Promise<{
    departments: Array<{
      id: string;
      name: string;
      manager?: {
        id: string;
        name: string;
        avatar_url?: string;
        position: string;
      };
      teams: Array<{
        id: string;
        name: string;
        manager?: {
          id: string;
          name: string;
          avatar_url?: string;
          position: string;
        };
        members: Array<{
          id: string;
          name: string;
          avatar_url?: string;
          position: string;
        }>;
      }>;
    }>;
  }> {
    return this.http.get('/organization/chart');
  }
}

export default OrganizationService;
