import { HttpClient } from '../utils/httpClient';

// File represents a file in the Woflo system
export interface File extends Blob {
  readonly lastModified: number;
  readonly name: string;
  readonly webkitRelativePath: string;
  readonly type: string;
  
  // Woflo specific fields
  id: string;
  mime_type: string;
  url: string;
  created_at: string;
  updated_at: string;
  created_by: string;
  updated_by: string;
  organization_id: string;
  folder_id: string | null;
  is_public: boolean;
  metadata?: Record<string, any>;
  
  // File interface methods
  arrayBuffer(): Promise<ArrayBuffer>;
  slice(start?: number, end?: number, contentType?: string): Blob;
  stream(): ReadableStream<Uint8Array>;
  text(): Promise<string>;
}

export interface Folder {
  id: string;
  name: string;
  parent_id?: string;
  is_team_folder: boolean;
  team_id?: string;
  created_by: string;
  updated_by: string;
  created_at: string;
  updated_at: string;
}

export interface FileVersion {
  id: string;
  file_id: string;
  version_number: number;
  size: number;
  mime_type: string;
  url: string;
  created_by: string;
  created_at: string;
}

export interface FileShare {
  id: string;
  file_id: string;
  shared_with_user_id?: string;
  shared_with_team_id?: string;
  permission: 'view' | 'comment' | 'edit' | 'manage';
  created_by: string;
  created_at: string;
  updated_at: string;
  expires_at?: string;
}

export interface FileComment {
  id: string;
  file_id: string;
  content: string;
  user_id: string;
  user_name: string;
  user_avatar?: string;
  created_at: string;
  updated_at: string;
  replies?: FileComment[];
}

export interface FileActivity {
  id: string;
  file_id: string;
  user_id: string;
  user_name: string;
  user_avatar?: string;
  action: string;
  details?: Record<string, any>;
  created_at: string;
}

export class FileService {
  private http: HttpClient;
  private static instance: FileService;

  private constructor(httpClient: HttpClient) {
    this.http = httpClient;
  }

  public static getInstance(httpClient: HttpClient): FileService {
    if (!FileService.instance) {
      FileService.instance = new FileService(httpClient);
    }
    return FileService.instance;
  }

  // Files
  async uploadFile(
    file: globalThis.File,
    options: {
      folderId?: string;
      isPublic?: boolean;
      metadata?: Record<string, any>;
      onUploadProgress?: (progressEvent: any) => void;
    } = {}
  ): Promise<File> {
    const { folderId, isPublic = false, metadata, onUploadProgress } = options;
    
    const formData = new FormData();
    formData.append('file', file);
    
    const data: Record<string, any> = {
      is_public: isPublic,
      ...(folderId && { folder_id: folderId }),
      ...(metadata && { metadata: JSON.stringify(metadata) })
    };
    
    return this.http.uploadFile<File>(
      '/files/upload',
      file,
      data,
      onUploadProgress,
      {
        headers: {
          'Content-Type': 'multipart/form-data'
        }
      }
    );
  }

  async getFiles(params?: {
    folder_id?: string;
    team_id?: string;
    is_public?: boolean;
    search?: string;
    mime_type?: string;
    sort?: string;
    order?: 'asc' | 'desc';
    page?: number;
    limit?: number;
  }): Promise<{ data: File[]; pagination: any }> {
    return this.http.get('/files', params);
  }

  async getFile(id: string): Promise<File> {
    return this.http.get(`/files/${id}`);
  }

  async updateFile(
    id: string,
    data: {
      name?: string;
      folder_id?: string | null;
      is_public?: boolean;
      metadata?: Record<string, any>;
    }
  ): Promise<File> {
    return this.http.put(`/files/${id}`, data);
  }

  async deleteFile(id: string, permanent: boolean = false): Promise<void> {
    await this.http.delete(`/files/${id}`, { params: { permanent } });
  }

  async restoreFile(id: string): Promise<File> {
    return this.http.post(`/files/${id}/restore`, {});
  }

  // File Download
  async getFileDownloadUrl(id: string, version_id?: string): Promise<{ url: string }> {
    return this.http.get(`/files/${id}/download-url`, { version_id });
  }

  // File Versions
  async getFileVersions(fileId: string): Promise<{ data: FileVersion[] }> {
    return this.http.get(`/files/${fileId}/versions`);
  }

  async restoreFileVersion(fileId: string, versionId: string): Promise<File> {
    return this.http.post(`/files/${fileId}/versions/${versionId}/restore`, {});
  }

  // File Sharing
  async shareFile(fileId: string, data: {
    shared_with_user_id?: string;
    shared_with_team_id?: string;
    permission: 'view' | 'comment' | 'edit' | 'manage';
    expires_at?: string;
  }): Promise<FileShare> {
    return this.http.post(`/files/${fileId}/shares`, data);
  }

  async getFileShares(fileId: string): Promise<{ data: FileShare[] }> {
    return this.http.get(`/files/${fileId}/shares`);
  }

  async updateFileShare(shareId: string, data: {
    permission: 'view' | 'comment' | 'edit' | 'manage';
    expires_at?: string | null;
  }): Promise<FileShare> {
    return this.http.put(`/file-shares/${shareId}`, data);
  }

  async removeFileShare(shareId: string): Promise<void> {
    await this.http.delete(`/file-shares/${shareId}`);
  }

  // File Comments
  async addFileComment(fileId: string, content: string, parentId?: string): Promise<FileComment> {
    return this.http.post(`/files/${fileId}/comments`, { content, parent_id: parentId });
  }

  async getFileComments(fileId: string): Promise<{ data: FileComment[] }> {
    return this.http.get(`/files/${fileId}/comments`);
  }

  async updateFileComment(commentId: string, content: string): Promise<FileComment> {
    return this.http.put(`/file-comments/${commentId}`, { content });
  }

  async deleteFileComment(commentId: string): Promise<void> {
    await this.http.delete(`/file-comments/${commentId}`);
  }

  // File Activities
  async getFileActivities(fileId: string): Promise<{ data: FileActivity[] }> {
    return this.http.get(`/files/${fileId}/activities`);
  }

  // Folders
  async createFolder(data: {
    name: string;
    parent_id?: string;
    team_id?: string;
  }): Promise<Folder> {
    return this.http.post('/folders', data);
  }

  async getFolders(params?: {
    parent_id?: string | null;
    team_id?: string;
    search?: string;
    page?: number;
    limit?: number;
  }): Promise<{ data: Folder[]; pagination: any }> {
    return this.http.get('/folders', params);
  }

  async updateFolder(id: string, data: { name: string; parent_id?: string | null }): Promise<Folder> {
    return this.http.put(`/folders/${id}`, data);
  }

  async deleteFolder(id: string): Promise<void> {
    await this.http.delete(`/folders/${id}`);
  }

  // Search
  async searchFiles(params: {
    query: string;
    mime_type?: string;
    folder_id?: string;
    team_id?: string;
    is_public?: boolean;
    page?: number;
    limit?: number;
  }): Promise<{ data: File[]; pagination: any }> {
    return this.http.get('/files/search', params);
  }
}

export default FileService;
