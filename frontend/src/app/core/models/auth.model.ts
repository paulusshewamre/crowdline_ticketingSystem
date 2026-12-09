import { SelfRegistrableRole, User } from './user.model';

export interface RegisterRequest {
  full_name: string;
  email: string;
  password: string;
  phone?: string | null;
  role: SelfRegistrableRole;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface LoginResponseData {
  access_token: string;
  user: User;
}

export interface RefreshResponseData {
  access_token: string;
}

export interface ProfileUpdateRequest {
  full_name?: string;
  phone?: string | null;
}

export interface PasswordChangeRequest {
  current_password: string;
  new_password: string;
}

export type UpdateMeRequest = ProfileUpdateRequest &
  Partial<PasswordChangeRequest>;
