import {
  ChangeDetectionStrategy,
  Component,
  effect,
  input,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';

export interface DateRangeSelection {
  from: string;
  to: string;
}

export type DatePresetKey = '7d' | '30d' | 'month' | 'all';

@Component({
  selector: 'app-date-range-filter',
  standalone: true,
  imports: [FormsModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div
      class="dt-card flex flex-col gap-3 p-3.5 xl:flex-row xl:items-center xl:justify-between"
      role="region"
      aria-label="Date range filter"
    >
      <div class="flex flex-wrap items-center gap-2.5">
        <div class="flex items-center gap-2">
          <label
            for="filter-date-from"
            class="font-mono text-[11px] font-medium tracking-wider text-text-secondary uppercase"
          >
            From
          </label>
          <input
            id="filter-date-from"
            type="date"
            [ngModel]="fromDraft()"
            (ngModelChange)="fromDraft.set($event)"
            class="h-9 rounded-md border border-border-strong bg-surface-elevated px-2.5 font-mono text-xs text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
          />
        </div>

        <div class="flex items-center gap-2">
          <label
            for="filter-date-to"
            class="font-mono text-[11px] font-medium tracking-wider text-text-secondary uppercase"
          >
            To
          </label>
          <input
            id="filter-date-to"
            type="date"
            [ngModel]="toDraft()"
            (ngModelChange)="toDraft.set($event)"
            class="h-9 rounded-md border border-border-strong bg-surface-elevated px-2.5 font-mono text-xs text-text-primary focus:border-brand-action focus:ring-2 focus:ring-brand-action/20 focus:outline-none"
          />
        </div>

        <button
          type="button"
          (click)="applyCustomRange()"
          class="dt-btn-primary h-9 px-3.5 text-xs"
        >
          Apply
        </button>

        @if (fromDraft() || toDraft()) {
          <button
            type="button"
            (click)="selectPreset('all')"
            class="dt-btn-outline h-9 px-3 text-xs"
          >
            Reset
          </button>
        }
      </div>

      <div
        class="inline-flex flex-wrap items-center gap-1 self-start rounded-md border border-border-subtle bg-surface-elevated p-1 xl:self-auto"
        role="group"
        aria-label="Quick date presets"
      >
        @for (preset of presets; track preset.key) {
          <button
            type="button"
            (click)="selectPreset(preset.key)"
            [class]="
              activePreset() === preset.key
                ? 'h-7 rounded px-3 text-xs font-semibold bg-brand-action text-text-inverse'
                : 'h-7 rounded px-3 text-xs font-medium text-text-secondary hover:text-text-primary'
            "
            class="transition-colors focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:outline-none"
          >
            {{ preset.label }}
          </button>
        }
      </div>
    </div>
  `,
})
export class DateRangeFilterComponent {
  readonly from = input<string>('');
  readonly to = input<string>('');
  readonly rangeChange = output<DateRangeSelection>();

  protected readonly fromDraft = signal('');
  protected readonly toDraft = signal('');
  protected readonly activePreset = signal<DatePresetKey | null>('all');

  protected readonly presets: readonly { key: DatePresetKey; label: string }[] =
    [
      { key: '7d', label: 'Last 7 Days' },
      { key: '30d', label: 'Last 30 Days' },
      { key: 'month', label: 'This Month' },
      { key: 'all', label: 'All Time' },
    ];

  constructor() {
    effect(() => {
      const f = this.from();
      const t = this.to();
      this.fromDraft.set(f);
      this.toDraft.set(t);
      if (!f && !t) {
        this.activePreset.set('all');
      }
    });
  }

  protected applyCustomRange(): void {
    this.activePreset.set(
      !this.fromDraft() && !this.toDraft() ? 'all' : null,
    );
    this.rangeChange.emit({
      from: this.fromDraft(),
      to: this.toDraft(),
    });
  }

  protected selectPreset(preset: DatePresetKey): void {
    this.activePreset.set(preset);
    if (preset === 'all') {
      this.fromDraft.set('');
      this.toDraft.set('');
      this.rangeChange.emit({ from: '', to: '' });
      return;
    }

    const now = new Date();
    const toStr = this.toDateInputString(now);
    let start: Date;

    if (preset === '7d') {
      start = new Date(now);
      start.setDate(now.getDate() - 6);
    } else if (preset === '30d') {
      start = new Date(now);
      start.setDate(now.getDate() - 29);
    } else {
      start = new Date(now.getFullYear(), now.getMonth(), 1);
    }

    const fromStr = this.toDateInputString(start);
    this.fromDraft.set(fromStr);
    this.toDraft.set(toStr);
    this.rangeChange.emit({ from: fromStr, to: toStr });
  }

  private toDateInputString(date: Date): string {
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
  }
}
