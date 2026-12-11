export type OrderStatus =
  | 'PENDING'
  | 'CONFIRMED'
  | 'FAILED'
  | 'CANCELLED'
  | 'EXPIRED'
  | 'REFUND_REQUIRED'
  | 'REFUNDED';

export interface OrderItem {
  id: string;
  ticket_category_id: string;
  ticket_category_name?: string;
  quantity: number;
  unit_price: string;
  line_total: string;
}

export interface OrderPaymentSummary {
  id: string;
  order_id: string;
  provider: string;
  payment_reference: string;
  provider_reference?: string;
  idempotency_key: string;
  amount: string;
  currency: string;
  status: string;
  failure_reason?: string;
  verified_at?: string;
  created_at: string;
}

export interface OrderCommissionSummary {
  id: string;
  commission_rule_id: string;
  gross_amount: string;
  currency: string;
  commission_rate: string;
  commission_amount: string;
  organizer_net_amount: string;
  created_at: string;
}

export interface Order {
  id: string;
  order_number: string;
  customer_id: string;
  event_id: string;
  reservation_id: string;
  total_amount: string;
  currency: string;
  status: OrderStatus;
  created_at: string;
  updated_at: string;
  items?: OrderItem[];
  payments?: OrderPaymentSummary[];
  commission_record?: OrderCommissionSummary;
}

export interface OrderListFilter {
  status?: OrderStatus | 'ALL';
  event_id?: string;
  page?: number;
  limit?: number;
}

export interface ResolveRefundPayload {
  resolution_notes: string;
  external_refund_ref?: string;
}
