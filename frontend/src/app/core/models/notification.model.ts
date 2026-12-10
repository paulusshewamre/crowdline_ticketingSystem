export type UserNotificationType =
  | 'ORGANIZER_APPROVED'
  | 'ORGANIZER_REJECTED'
  | 'EVENT_APPROVED'
  | 'EVENT_REJECTED'
  | 'EVENT_CHANGES_REQUESTED'
  | 'EVENT_SUSPENDED'
  | 'EVENT_UNSUSPENDED'
  | (string & {});

export interface UserNotification {
  id: string;
  title: string;
  message: string;
  type: UserNotificationType;
  entity_id?: string | null;
  is_read: boolean;
  created_at: string;
}

export interface NotificationsQuery {
  is_read?: boolean | '';
  page?: number;
  limit?: number;
}

export interface NotificationsListData {
  notifications: UserNotification[];
  unread_count: number;
}
