export type TicketStatus = 'VALID' | 'USED' | 'CANCELLED' | 'SUSPENDED';

export interface Ticket {
  id: string;
  ticket_number: string;
  order_id: string;
  order_number: string;
  order_status: string;
  event_id: string;
  event_name: string;
  event_start_date: string;
  event_end_date?: string;
  event_location: string;
  ticket_category_id: string;
  ticket_category: string;
  ticket_sequence: number;
  unit_price: string;
  currency: string;
  qr_payload: string;
  status: TicketStatus;
  issued_at: string;
  checked_in_at?: string;
}

export interface TicketListFilter {
  event_id?: string;
  page?: number;
  limit?: number;
}

export interface VerifyTicketRequest {
  qr_payload?: string;
  ticket_number?: string;
}

export interface VerifyTicketResponse {
  ticket: Ticket;
  checked_in: boolean;
}
