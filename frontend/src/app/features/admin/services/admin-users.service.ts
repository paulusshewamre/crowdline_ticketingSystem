import { HttpClient, HttpContext, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';

import { environment } from '../../../../environments/environment';
import { SKIP_GLOBAL_ERROR_TOAST } from '../../../core/interceptors/http-context.tokens';
import {
  ApiSuccessResponse,
  PaginationMeta,
} from '../../../core/models/api-response.model';
import {
  AdminUsersQuery,
  UpdateUserStatusRequest,
  User,
} from '../../../core/models/user.model';

export interface AdminUsersListResult {
  users: User[];
  pagination: PaginationMeta;
}

@Injectable({ providedIn: 'root' })
export class AdminUsersService {
  private readonly http = inject(HttpClient);
  private readonly adminUsersUrl = `${environment.apiBaseUrl}/admin/users`;

  listUsers(query: AdminUsersQuery = {}): Observable<AdminUsersListResult> {
    let params = new HttpParams();

    if (query.role) {
      params = params.set('role', query.role);
    }
    if (typeof query.is_active === 'boolean') {
      params = params.set('is_active', String(query.is_active));
    }
    if (query.q && query.q.trim().length > 0) {
      params = params.set('q', query.q.trim());
    }
    if (query.page !== undefined && query.page >= 1) {
      params = params.set('page', String(query.page));
    }
    if (query.limit !== undefined && query.limit >= 1) {
      params = params.set('limit', String(query.limit));
    }

    return this.http
      .get<ApiSuccessResponse<User[] | null>>(this.adminUsersUrl, { params })
      .pipe(
        map((res) => {
          const users = Array.isArray(res.data) ? res.data : [];
          const pagination: PaginationMeta = res.pagination ?? {
            page: query.page ?? 1,
            limit: query.limit ?? 20,
            total: users.length,
            total_pages: users.length > 0 ? 1 : 0,
          };
          return { users, pagination };
        }),
      );
  }

  updateUserStatus(userId: string, isActive: boolean): Observable<User> {
    const payload: UpdateUserStatusRequest = { is_active: isActive };
    const context = new HttpContext().set(SKIP_GLOBAL_ERROR_TOAST, true);

    return this.http
      .patch<ApiSuccessResponse<User>>(
        `${this.adminUsersUrl}/${encodeURIComponent(userId)}/status`,
        payload,
        { context },
      )
      .pipe(map((res) => res.data));
  }
}
