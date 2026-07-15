import type { KitApiClient } from './index.js';

export interface AuthUser {
  id: string;
  username: string;
  tenant_id?: string;
  role_ids?: string[];
  email?: string;
  display_name?: string;
  status?: string;
  external_id?: string;
  provider?: string;
}

export interface RegisterRequest {
  username: string;
  password: string;
  tenant_id?: string;
  email?: string;
  display_name?: string;
}

export interface RegisterResponse {
  user: AuthUser;
  access_token: string;
  expires_in: number;
}

export interface LoginRequest {
  username: string;
  password: string;
}

export interface LoginResponse {
  access_token: string;
  expires_in: number;
}

export interface ChangePasswordRequest {
  old_password: string;
  new_password: string;
}

export class AuthServiceClient {
  constructor(private client: KitApiClient) {}

  register(req: RegisterRequest): Promise<RegisterResponse> {
    return this.client.post<RegisterResponse>('auth/v1/register', req);
  }

  login(req: LoginRequest): Promise<LoginResponse> {
    return this.client.post<LoginResponse>('auth/v1/login', req);
  }

  changePassword(req: ChangePasswordRequest): Promise<void> {
    return this.client.post<void>('auth/v1/change-password', req);
  }
}
