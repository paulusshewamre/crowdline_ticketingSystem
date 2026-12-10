export interface PaginationMeta {
  page: number;
  limit: number;
  total: number;
  total_pages: number;
}

export interface ApiSuccessResponse<T> {
  data: T;
  pagination?: PaginationMeta;
}

/**
 * Normalized paginated result returned by Angular list services so callers
 * receive both unwrapped `items` and guaranteed `pagination` metadata.
 */
export interface PaginatedResult<T> {
  items: T[];
  pagination: PaginationMeta;
}

export function toPaginatedResult<T>(
  res: ApiSuccessResponse<T[] | null | undefined>,
  fallbackPage = 1,
  fallbackLimit = 20,
): PaginatedResult<T> {
  const items = Array.isArray(res.data) ? res.data : [];
  const pagination: PaginationMeta = res.pagination ?? {
    page: fallbackPage,
    limit: fallbackLimit,
    total: items.length,
    total_pages: items.length > 0 ? 1 : 0,
  };
  return { items, pagination };
}

export interface ApiErrorBody {
  code: string;
  message: string;
  details?: unknown;
}

export interface ApiErrorResponse {
  error: ApiErrorBody;
  request_id?: string;
}

export interface HealthStatusData {
  status: string;
}
