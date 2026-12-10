import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { EventStatus } from '../../../core/models/event.model';
import { formatEventStatus } from '../../utils/event-format.util';

interface StatusVisualConfig {
  badgeClasses: string;
  dotClasses: string;
}

const EVENT_STATUS_STYLES: Record<EventStatus, StatusVisualConfig> = {
  DRAFT: {
    badgeClasses: 'bg-slate-100 text-slate-700 border-slate-300',
    dotClasses: 'border border-dashed border-slate-500 bg-transparent',
  },
  PENDING_REVIEW: {
    badgeClasses: 'bg-blue-50 text-blue-700 border-blue-200',
    dotClasses: 'bg-blue-600',
  },
  CHANGES_REQUESTED: {
    badgeClasses: 'bg-amber-50 text-amber-800 border-amber-200',
    dotClasses: 'bg-amber-500',
  },
  APPROVED: {
    badgeClasses: 'bg-emerald-50 text-emerald-700 border-emerald-200',
    dotClasses: 'bg-emerald-600',
  },
  REJECTED: {
    badgeClasses: 'bg-red-50 text-red-700 border-red-200',
    dotClasses: 'bg-red-600',
  },
  SUSPENDED: {
    badgeClasses: 'bg-rose-50 text-rose-800 border-rose-300',
    dotClasses: 'bg-rose-600',
  },
};

@Component({
  selector: 'app-event-status-badge',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      class="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-xs font-semibold tracking-wide"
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
