export type OrganizerApprovalStatus = 'PENDING' | 'APPROVED' | 'REJECTED';

export interface OrganizerOwnerSummary {
  id: string;
  full_name: string;
  email: string;
}

export interface OrganizerDocument {
  id: string;
  organizer_id: string;
  document_type: string;
  file_name: string;
  mime_type: string;
  file_size: number;
  uploaded_at: string;
}

export interface OrganizerProfileSummary {
  id: string;
  user_id: string;
  organization_name: string;
  approval_status: OrganizerApprovalStatus;
  rejection_reason?: string | null;
}

export interface OrganizerProfile extends OrganizerProfileSummary {
  organization_type: string | null;
  registration_number: string | null;
  contact_email: string;
  contact_phone: string;
  address: string | null;
  rejection_reason: string | null;
  reviewed_by: string | null;
  reviewed_at: string | null;
  created_at: string;
  updated_at: string;
  documents: OrganizerDocument[];
  document_count: number;
  owner?: OrganizerOwnerSummary | null;
}

export interface OrganizerProfileRequest {
  organization_name: string;
  organization_type?: string | null;
  registration_number?: string | null;
  contact_email: string;
  contact_phone: string;
  address?: string | null;
}

export interface AdminOrganizersQuery {
  status?: OrganizerApprovalStatus | '';
  q?: string;
  page?: number;
  limit?: number;
}

export interface ApproveOrganizerRequest {
  comments?: string | null;
}

export interface RejectOrganizerRequest {
  reason: string;
}
