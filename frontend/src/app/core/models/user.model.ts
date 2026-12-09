export type UserRole = 'ADMIN' | 'ORGANIZER' | 'CUSTOMER';

export type SelfRegistrableRole = 'CUSTOMER' | 'ORGANIZER';

export interface User {
  id: string;
  full_name: string;
  email: string;
  phone: string | null;
  role: UserRole;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface AdminUsersQuery {
  role?: UserRole | '';
  is_active?: boolean | '';
  q?: string;
  page?: number;
  limit?: number;
}

export interface UpdateUserStatusRequest {
  is_active: boolean;
}
