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
      class="flex flex-wrap items-end justify-between gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-xs"
      role="region"
      aria-label="Date range filter"
    >
      <div class="flex flex-wrap items-end gap-3">
        <div>
          <label
            for="filter-date-from"
            class="block text-xs font-medium text-slate-600"
          >
            From
          </label>
          <input
            id="filter-date-from"
            type="date"
            [ngModel]="fromDraft()"
            (ngModelChange)="fromDraft.set($event)"
            class="mt-1 h-9 rounded-lg border border-slate-300 bg-white px-2.5 text-sm text-slate-900 focus:border-[#1D4ED8] focus:ring-2 focus:ring-[#1D4ED8]/20 focus:outline-none"
          />
        </div>

        <div>
          <label
            for="filter-date-to"
            class="block text-xs font-medium text-slate-600"
          >
            To
          </label>
          <input
            id="filter-date-to"
            type="date"
            [ngModel]="toDraft()"
            (ngModelChange)="toDraft.set($event)"
            class="mt-1 h-9 rounded-lg border border-slate-300 bg-white px-2.5 text-sm text-slate-900 focus:border-[#1D4ED8] focus:ring-2 focus:ring-[#1D4ED8]/20 focus:outline-none"
          />
        </div>

        <button
          type="button"
          (click)="applyCustomRange()"
          class="inline-flex h-9 items-center justify-center rounded-lg bg-[#1D4ED8] px-3.5 text-sm font-medium text-white transition hover:bg-[#1E40AF] focus-visible:ring-2 focus-visible:ring-[#1D4ED8] focus-visible:ring-offset-2 focus-visible:outline-none"
        >
          Apply
        </button>

        @if (fromDraft() || toDraft()) {
          <button
            type="button"
            (click)="selectPreset('all')"
            class="inline-flex h-9 items-center justify-center rounded-lg border border-slate-300 bg-white px-3 text-sm font-medium text-slate-700 transition hover:bg-slate-50 focus-visible:ring-2 focus-visible:ring-[#1D4ED8] focus-visible:ring-offset-2 focus-visible:outline-none"
          >
            Reset
          </button>
        }
      </div>

      <div class="flex flex-wrap items-center gap-1.5" role="group" aria-label="Quick date presets">
        @for (preset of presets; track preset.key) {
          <button
            type="button"
            (click)="selectPreset(preset.key)"
            [class]="
              activePreset() === preset.key
                ? 'h-8 rounded-lg border border-[#1D4ED8] bg-blue-50 px-2.5 text-xs font-semibold text-[#1D4ED8]'
                : 'h-8 rounded-lg border border-slate-200 bg-slate-50 px-2.5 text-xs font-medium text-slate-700 hover:bg-slate-100'
            "
            class="transition focus-visible:ring-2 focus-visible:ring-[#1D4ED8] focus-visible:outline-none"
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
