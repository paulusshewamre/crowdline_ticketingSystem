export type PaymentStatus =
  | 'INITIATING'
  | 'PENDING'
  | 'INITIATION_UNKNOWN'
  | 'SUCCESS'
  | 'FAILED'
  | 'CANCELLED';

export interface Payment {
  id: string;
  order_id: string;
  provider: string;
  payment_reference: string;
  provider_reference?: string;
  idempotency_key: string;
  amount: string;
  currency: string;
  status: PaymentStatus;
  failure_reason?: string;
  verified_at?: string;
  created_at: string;
}

export interface InitiatePaymentRequest {
  order_id: string;
  idempotency_key: string;
}

export interface InitiatePaymentResponse {
  payment: Payment;
  checkout_url?: string;
  order_status: string;
}

export interface PaymentVerifyResponse {
  payment: Payment;
  order_status: string;
  tickets_issued: number;
  refund_required: boolean;
}
