export type ReservationStatus =
  | 'ACTIVE'
  | 'CONFIRMED'
  | 'EXPIRED'
  | 'CANCELLED';

export interface CreateReservationItemRequest {
  ticket_category_id: string;
  quantity: number;
}

export interface CreateReservationRequest {
  event_id: string;
  items: CreateReservationItemRequest[];
}

export interface ReservationItem {
  id: string;
  ticket_category_id: string;
  ticket_category_name: string;
  quantity: number;
  unit_price: string;
  line_total: string;
}

export interface Reservation {
  id: string;
  customer_id: string;
  event_id: string;
  event_name: string;
  event_start_date: string;
  event_location: string;
  status: ReservationStatus;
  is_expired: boolean;
  currency: string;
  total_amount: string;
  expires_at: string;
  created_at: string;
  items: ReservationItem[];
}
