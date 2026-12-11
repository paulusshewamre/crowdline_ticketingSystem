import { EventStatus } from './event.model';
import { OrderStatus } from './order.model';
import { OrganizerApprovalStatus } from './organizer.model';
import { PaymentStatus } from './payment.model';

export interface DateRangeFilter {
  from?: string;
  to?: string;
}

export interface DashboardDateQuery {
  from?: string;
  to?: string;
}

export interface OrganizerEventCounts {
  total: number;
  draft: number;
  pending_review: number;
  changes_requested: number;
  approved: number;
  rejected: number;
  suspended: number;
}

export interface OrganizerTicketMetrics {
  total_sold: number;
  total_available: number;
  total_reserved: number;
  total_checked_in: number;
}

export interface OrganizerFinancialMetrics {
  successful_transactions: number;
  gross_sales_amount: string;
  platform_commission_amount: string;
  net_organizer_revenue: string;
}

export interface CategorySalesPoint {
  category_name: string;
  tickets_sold: number;
  gross_amount: string;
  percentage: string;
}

export interface OrganizerEventPerformanceRow {
  event_id: string;
  event_name: string;
  status: EventStatus;
  capacity: number;
  sold_quantity: number;
  checked_in_quantity: number;
  available_quantity: number;
  net_revenue: string;
}

export interface OrganizerRecentTransactionRow {
  order_id: string;
  order_number: string;
  payment_reference?: string;
  event_id: string;
  event_name: string;
  category_summary: string;
  status: OrderStatus;
  gross_amount: string;
  commission_amount: string;
  net_amount: string;
  created_at: string;
}

export interface OrganizerDashboardResponse {
  approval_status: OrganizerApprovalStatus;
  organization_name: string;
  currency: string;
  filter: DateRangeFilter;
  event_counts: OrganizerEventCounts;
  ticket_metrics: OrganizerTicketMetrics;
  financials: OrganizerFinancialMetrics;
  sales_by_category: CategorySalesPoint[];
  event_performance: OrganizerEventPerformanceRow[];
  recent_transactions: OrganizerRecentTransactionRow[];
}

export interface AdminOrganizerCounts {
  total: number;
  approved: number;
  pending: number;
  rejected: number;
}

export interface AdminCustomerTicketMetrics {
  total_customers: number;
  active_customers: number;
  total_tickets_sold: number;
  total_tickets_used: number;
}

export interface AdminFinancialMetrics {
  successful_payments: number;
  failed_payments: number;
  pending_or_unknown_payments: number;
  refund_required_orders: number;
  gross_transaction_volume: string;
  total_platform_commission: string;
  net_organizer_payout_liability: string;
}

export interface VolumeSeriesPoint {
  date: string;
  gross_volume: string;
  commission_amount: string;
  successful_count: number;
}

export interface AdminTopOrganizerRow {
  organizer_id: string;
  organization_name: string;
  approved_events: number;
  tickets_sold: number;
  gross_volume: string;
  commission_amount: string;
}

export interface AdminTopEventRow {
  event_id: string;
  event_name: string;
  location: string;
  organization_name: string;
  status: EventStatus;
  sold_quantity: number;
  capacity: number;
  checked_in_quantity: number;
  gross_volume: string;
}

export interface AdminDashboardResponse {
  currency: string;
  filter: DateRangeFilter;
  organizer_counts: AdminOrganizerCounts;
  event_counts: OrganizerEventCounts;
  customer_and_ticket_metrics: AdminCustomerTicketMetrics;
  payment_and_financial_metrics: AdminFinancialMetrics;
  volume_series: VolumeSeriesPoint[];
  top_organizers: AdminTopOrganizerRow[];
  top_events: AdminTopEventRow[];
}

export interface AdminPaymentListQuery {
  status?: PaymentStatus | 'ALL' | '';
  order_id?: string;
  q?: string;
  from?: string;
  to?: string;
  page?: number;
  limit?: number;
}

export interface AdminPaymentListItem {
  id: string;
  order_id: string;
  order_number: string;
  order_status: OrderStatus;
  event_id: string;
  event_name: string;
  provider: string;
  payment_reference: string;
  provider_reference?: string;
  amount: string;
  currency: string;
  status: PaymentStatus;
  failure_reason?: string;
  verified_at?: string;
  created_at: string;
}
