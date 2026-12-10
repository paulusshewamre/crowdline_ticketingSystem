import { OrganizerApprovalStatus } from './organizer.model';

export type EventCategory =
  | 'CONCERT'
  | 'FESTIVAL'
  | 'EXHIBITION'
  | 'SPORTS'
  | 'CONFERENCE'
  | 'OTHER';

export interface EventCategoryOption {
  value: EventCategory;
  label: string;
}

export const EVENT_CATEGORIES: readonly EventCategoryOption[] = [
  { value: 'CONCERT', label: 'Concert' },
  { value: 'FESTIVAL', label: 'Festival' },
  { value: 'EXHIBITION', label: 'Exhibition' },
  { value: 'SPORTS', label: 'Sports' },
  { value: 'CONFERENCE', label: 'Conference' },
  { value: 'OTHER', label: 'Other' },
] as const;

export type EventStatus =
  | 'DRAFT'
  | 'PENDING_REVIEW'
  | 'CHANGES_REQUESTED'
  | 'APPROVED'
  | 'REJECTED'
  | 'SUSPENDED';

export interface EventStatusOption {
  value: EventStatus;
  label: string;
}

export const EVENT_STATUSES: readonly EventStatusOption[] = [
  { value: 'DRAFT', label: 'Draft' },
  { value: 'PENDING_REVIEW', label: 'Pending Review' },
  { value: 'CHANGES_REQUESTED', label: 'Changes Requested' },
  { value: 'APPROVED', label: 'Approved' },
  { value: 'REJECTED', label: 'Rejected' },
  { value: 'SUSPENDED', label: 'Suspended' },
] as const;

export interface TicketCategory {
  id: string;
  event_id: string;
  name: string;
  description: string;
  price: string;
  currency: string;
  total_quantity: number;
  sold_quantity: number;
  reserved_quantity: number;
  available_quantity: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface EventDocument {
  id: string;
  event_id: string;
  document_type: string;
  file_name: string;
  mime_type: string;
  file_size: number;
  uploaded_at: string;
}

export interface EventImage {
  id: string;
  event_id: string;
  file_name: string;
  mime_type: string;
  file_size: number;
  is_primary: boolean;
  url: string;
  uploaded_at: string;
}

export interface PublicEventOrganizerSummary {
  id: string;
  organization_name: string;
}

export interface PublicEventSummary {
  id: string;
  name: string;
  category: EventCategory;
  description: string;
  start_date: string;
  end_date: string | null;
  location: string;
  capacity: number;
  status: EventStatus;
  published_at: string | null;
  is_purchasable: boolean;
  starting_price: string | null;
  currency: string;
  available_tickets: number;
  primary_image_id: string | null;
  primary_image_url: string | null;
  organizer?: PublicEventOrganizerSummary | null;
}

export interface PublicEventDetail extends PublicEventSummary {
  images: EventImage[];
  ticket_categories: TicketCategory[];
}

export interface PublicEventsQuery {
  q?: string;
  category?: EventCategory | '';
  date_from?: string;
  date_to?: string;
  location?: string;
  page?: number;
  limit?: number;
}

export interface OrganizerEvent {
  id: string;
  organizer_id: string;
  name: string;
  category: EventCategory;
  description: string;
  start_date: string;
  end_date: string | null;
  location: string;
  capacity: number;
  status: EventStatus;
  review_comments: string | null;
  reviewed_at: string | null;
  published_at: string | null;
  suspended_at: string | null;
  suspension_reason: string | null;
  allocated_quantity: number;
  has_sales_or_holds: boolean;
  ticket_categories: TicketCategory[];
  images: EventImage[];
  documents: EventDocument[];
  created_at: string;
  updated_at: string;
}

export interface OrganizerEventsQuery {
  status?: EventStatus | '';
  q?: string;
  page?: number;
  limit?: number;
}

export interface CreateEventRequest {
  name: string;
  category: EventCategory;
  description: string;
  start_date: string;
  end_date?: string | null;
  location: string;
  capacity: number;
}

export interface UpdateEventRequest {
  name?: string;
  category?: EventCategory;
  description?: string;
  start_date?: string;
  end_date?: string | null;
  clear_end_date?: boolean;
  location?: string;
  capacity?: number;
}

export interface CreateTicketCategoryRequest {
  name: string;
  description: string;
  price: number | string;
  total_quantity: number;
  is_active?: boolean;
}

export interface UpdateTicketCategoryRequest {
  name?: string;
  description?: string;
  price?: number | string;
  total_quantity?: number;
  is_active?: boolean;
}

export interface EventOrganizerDetailSummary {
  id: string;
  user_id: string;
  organization_name: string;
  approval_status: OrganizerApprovalStatus;
  contact_email: string;
}

export interface AdminEvent extends OrganizerEvent {
  reviewed_by: string | null;
  suspended_by: string | null;
  organizer?: EventOrganizerDetailSummary | null;
}

export interface AdminEventsQuery {
  status?: EventStatus | '';
  organizer_id?: string;
  category?: EventCategory | '';
  q?: string;
  page?: number;
  limit?: number;
}

export interface ApproveEventRequest {
  comments?: string | null;
}

export interface RequestEventChangesRequest {
  comments: string;
}

export interface RejectEventRequest {
  reason: string;
}

export interface SuspendEventRequest {
  reason: string;
}

export interface UnsuspendEventRequest {
  comments?: string | null;
}
