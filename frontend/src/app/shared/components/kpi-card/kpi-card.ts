import { ChangeDetectionStrategy, Component, input } from '@angular/core';

@Component({
  selector: 'app-kpi-card',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <article
      class="rounded-xl border border-slate-200 bg-white p-5 shadow-xs transition hover:border-slate-300"
    >
      <div class="flex items-start justify-between gap-3">
        <p class="text-xs font-semibold tracking-wide text-slate-500 uppercase">
          {{ label() }}
        </p>
        @if (badge()) {
          <span
            class="inline-flex shrink-0 rounded-full border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-semibold text-slate-700"
          >
            {{ badge() }}
          </span>
        }
      </div>
      <p
        class="mt-2.5 text-[28px] leading-tight font-bold tracking-tight text-slate-900 tabular-nums"
      >
        {{ value() }}
      </p>
      @if (subtitle()) {
        <p class="mt-2 text-xs text-slate-600 tabular-nums">
          {{ subtitle() }}
        </p>
      }
      <div class="mt-3">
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
