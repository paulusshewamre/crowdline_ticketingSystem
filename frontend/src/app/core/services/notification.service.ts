import { Injectable, signal } from '@angular/core';

export type NotificationSeverity = 'info' | 'success' | 'warning' | 'error';

export interface AppNotification {
  id: string;
  severity: NotificationSeverity;
  title: string;
  message: string;
  requestId?: string | null;
}

@Injectable({ providedIn: 'root' })
export class NotificationService {
  private readonly notificationsSignal = signal<readonly AppNotification[]>([]);
  private counter = 0;

  readonly notifications = this.notificationsSignal.asReadonly();

  show(
    severity: NotificationSeverity,
    title: string,
    message: string,
    requestId: string | null = null,
  ): string {
    const id = `notif-${++this.counter}`;
    const entry: AppNotification = {
      id,
      severity,
      title,
      message,
      requestId,
    };
    this.notificationsSignal.update((items) => [...items.slice(-4), entry]);
    return id;
  }

  error(title: string, message: string, requestId: string | null = null): string {
    return this.show('error', title, message, requestId);
  }

  warning(title: string, message: string): string {
    return this.show('warning', title, message);
  }

  success(title: string, message: string): string {
    return this.show('success', title, message);
  }

  dismiss(id: string): void {
    this.notificationsSignal.update((items) =>
      items.filter((item) => item.id !== id),
    );
  }

  clear(): void {
    this.notificationsSignal.set([]);
  }
}
