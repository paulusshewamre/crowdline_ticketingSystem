import { ChangeDetectionStrategy, Component, input } from '@angular/core';

@Component({
  selector: 'app-kpi-card',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <article
      class="dt-card flex h-full flex-col justify-between p-5 transition-colors hover:border-border-strong"
    >
      <div class="flex items-start justify-between gap-2">
        <p class="font-mono text-[11px] font-medium tracking-wider text-text-secondary uppercase">
          {{ label() }}
        </p>
        @if (badge()) {
          <span
            class="inline-flex shrink-0 rounded-full border border-border-subtle bg-surface-elevated px-2.5 py-0.5 font-mono text-[11px] font-medium text-brand-text"
          >
            {{ badge() }}
          </span>
        }
      </div>
      <div class="mt-3">
        <p
          class="font-mono text-2xl leading-tight font-bold tracking-tight text-text-primary tabular-nums"
        >
          {{ value() }}
        </p>
        @if (subtitle()) {
          <p class="mt-1.5 text-xs leading-relaxed text-text-secondary tabular-nums">
            {{ subtitle() }}
          </p>
        }
      </div>
      <div class="empty:hidden mt-3">
        <ng-content />
      </div>
    </article>
  `,
})
export class KpiCardComponent {
  readonly label = input.required<string>();
  readonly value = input.required<string | number>();
  readonly subtitle = input<string | null>(null);
  readonly badge = input<string | null>(null);
}
