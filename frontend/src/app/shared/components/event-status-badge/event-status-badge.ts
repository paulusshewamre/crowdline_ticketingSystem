import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { EventStatus } from '../../../core/models/event.model';
import { formatEventStatus } from '../../utils/event-format.util';

interface StatusVisualConfig {
  badgeClasses: string;
  dotClasses: string;
}

const EVENT_STATUS_STYLES: Record<EventStatus, StatusVisualConfig> = {
  DRAFT: {
    badgeClasses: 'bg-status-neutral-bg text-status-neutral-text border-status-neutral-border',
    dotClasses: 'border border-dashed border-status-neutral-dot bg-transparent',
  },
  PENDING_REVIEW: {
    badgeClasses: 'bg-status-info-bg text-status-info-text border-status-info-border',
    dotClasses: 'bg-status-info-dot',
  },
  CHANGES_REQUESTED: {
    badgeClasses: 'bg-status-warning-bg text-status-warning-text border-status-warning-border',
    dotClasses: 'bg-status-warning-dot',
  },
  APPROVED: {
    badgeClasses: 'bg-status-success-bg text-status-success-text border-status-success-border',
    dotClasses: 'bg-status-success-dot',
  },
  REJECTED: {
    badgeClasses: 'bg-status-danger-bg text-status-danger-text border-status-danger-border',
    dotClasses: 'bg-status-danger-dot',
  },
  SUSPENDED: {
    badgeClasses: 'bg-status-danger-bg text-status-danger-text border-status-danger-border',
    dotClasses: 'bg-status-danger-dot',
  },
};

@Component({
  selector: 'app-event-status-badge',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      class="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-medium tracking-wide"
      [class]="visual().badgeClasses"
      [attr.data-status]="status()"
    >
      <span
        aria-hidden="true"
        class="h-1.5 w-1.5 shrink-0 rounded-full"
        [class]="visual().dotClasses"
      ></span>
      <span>{{ label() }}</span>
    </span>
  `,
})
export class EventStatusBadgeComponent {
  readonly status = input.required<EventStatus>();

  protected readonly label = computed(() => formatEventStatus(this.status()));
  protected readonly visual = computed(
    () => EVENT_STATUS_STYLES[this.status()] ?? EVENT_STATUS_STYLES.DRAFT,
  );
}
