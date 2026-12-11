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
      class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap"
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
        return 'border-emerald-200 bg-emerald-50 text-emerald-800';
      case 'PENDING':
        return 'border-amber-200 bg-amber-50 text-amber-800';
      case 'INITIATING':
      case 'USED':
        return 'border-blue-200 bg-blue-50 text-blue-800';
      case 'INITIATION_UNKNOWN':
      case 'REFUND_REQUIRED':
        return 'border-orange-200 bg-orange-50 text-orange-800';
      case 'REFUNDED':
        return 'border-violet-200 bg-violet-50 text-violet-800';
      case 'SUSPENDED':
        return 'border-rose-300 bg-rose-50 text-rose-800';
      case 'EXPIRED':
      case 'CANCELLED':
        return 'border-slate-300 bg-slate-100 text-slate-700';
      case 'FAILED':
      default:
        return 'border-red-200 bg-red-50 text-red-800';
    }
  });

  protected readonly dotClasses = computed(() => {
    switch (this.status().trim().toUpperCase()) {
      case 'CONFIRMED':
      case 'SUCCESS':
      case 'VALID':
        return 'bg-emerald-600';
      case 'PENDING':
        return 'bg-amber-500';
      case 'INITIATING':
      case 'USED':
        return 'bg-blue-600';
      case 'INITIATION_UNKNOWN':
      case 'REFUND_REQUIRED':
        return 'bg-orange-500';
      case 'REFUNDED':
        return 'bg-violet-600';
      case 'SUSPENDED':
        return 'bg-rose-600';
      case 'EXPIRED':
      case 'CANCELLED':
        return 'bg-slate-500';
      case 'FAILED':
      default:
        return 'bg-red-600';
    }
  });
}
