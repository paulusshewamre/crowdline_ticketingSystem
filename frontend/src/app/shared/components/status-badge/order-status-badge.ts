import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
} from '@angular/core';

@Component({
  selector: 'app-order-status-badge',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-medium whitespace-nowrap"
      [class]="badgeClasses()"
      [attr.data-status]="status()"
    >
      <span
        aria-hidden="true"
        class="h-1.5 w-1.5 rounded-full"
        [class]="dotClasses()"
      ></span>
      {{ label() }}
    </span>
  `,
})
export class OrderStatusBadgeComponent {
  readonly status = input.required<string>();

  protected readonly label = computed(() =>
    this.status().trim().toUpperCase().replace(/_/g, ' '),
  );

  protected readonly badgeClasses = computed(() => {
    switch (this.status().trim().toUpperCase()) {
      case 'CONFIRMED':
      case 'SUCCESS':
      case 'VALID':
        return 'border-status-success-border bg-status-success-bg text-status-success-text';
      case 'PENDING':
      case 'INITIATION_UNKNOWN':
      case 'REFUND_REQUIRED':
        return 'border-status-warning-border bg-status-warning-bg text-status-warning-text';
      case 'INITIATING':
      case 'USED':
        return 'border-status-info-border bg-status-info-bg text-status-info-text';
      case 'REFUNDED':
        return 'border-status-violet-border bg-status-violet-bg text-status-violet-text';
      case 'EXPIRED':
      case 'CANCELLED':
        return 'border-status-neutral-border bg-status-neutral-bg text-status-neutral-text';
      case 'SUSPENDED':
      case 'FAILED':
      default:
        return 'border-status-danger-border bg-status-danger-bg text-status-danger-text';
    }
  });

  protected readonly dotClasses = computed(() => {
    switch (this.status().trim().toUpperCase()) {
      case 'CONFIRMED':
      case 'SUCCESS':
      case 'VALID':
        return 'bg-status-success-dot';
      case 'PENDING':
      case 'INITIATION_UNKNOWN':
      case 'REFUND_REQUIRED':
        return 'bg-status-warning-dot';
      case 'INITIATING':
      case 'USED':
        return 'bg-status-info-dot';
      case 'REFUNDED':
        return 'bg-status-violet-dot';
      case 'EXPIRED':
      case 'CANCELLED':
        return 'bg-status-neutral-dot';
      case 'SUSPENDED':
      case 'FAILED':
      default:
        return 'bg-status-danger-dot';
    }
  });
}
