export type UserNotificationType =
  | 'ORGANIZER_APPROVED'
  | 'ORGANIZER_REJECTED'
  | (string & {});

export interface UserNotification {
  id: string;
  title: string;
  message: string;
  type: UserNotificationType;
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
