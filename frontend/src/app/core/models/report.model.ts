import { PaginationMeta } from './api-response.model';

export type ReportType =
  | 'organizers'
  | 'events'
  | 'ticket-sales'
  | 'transactions'
  | 'revenue'
  | 'commissions'
  | 'ticket-availability'
  | 'event-performance';

export type ReportFormat = 'json' | 'pdf' | 'xlsx';

export interface ReportQuery {
  from?: string;
  to?: string;
  organizer_id?: string;
  event_id?: string;
  format?: ReportFormat;
  page?: number;
  limit?: number;
}

export interface ReportColumn {
  key: string;
  label: string;
  type: 'text' | 'number' | 'currency' | 'percent' | 'datetime';
}

export interface ReportResponse {
  report_type: ReportType;
  title: string;
  generated_at: string;
  currency: string;
  columns: ReportColumn[];
  rows: Record<string, unknown>[];
  summary?: Record<string, unknown>;
}

export interface ReportPageResult {
  report: ReportResponse;
  pagination: PaginationMeta;
}
