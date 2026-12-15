import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  effect,
  ElementRef,
  inject,
  input,
  OnDestroy,
  signal,
  viewChild,
} from '@angular/core';
import { Chart, ChartConfiguration, registerables } from 'chart.js';

import { ThemeService } from '../../../core/services/theme.service';

let chartRegistered = false;
function ensureChartRegistered(): void {
  if (!chartRegistered) {
    Chart.register(...registerables);
    chartRegistered = true;
  }
}

export interface AnalyticsChartDataset {
  label: string;
  data: number[];
  backgroundColor?: string | string[];
  borderColor?: string | string[];
  borderWidth?: number;
}

@Component({
  selector: 'app-analytics-chart',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="space-y-3">
      @if (labels().length === 0) {
        <p class="py-8 text-center font-mono text-xs text-text-muted">
          {{ emptyMessage() }}
        </p>
      } @else {
        <div
          class="relative w-full"
          [style.height.px]="heightPx()"
          [attr.aria-label]="ariaLabel()"
          role="img"
        >
          <canvas #chartCanvas class="h-full w-full"></canvas>
        </div>

        @if (showFallbackTable() || !canvasRendered()) {
          <div class="dt-table-wrap overflow-x-auto">
            <table class="min-w-full text-xs">
              <thead class="dt-table-head">
                <tr>
                  <th scope="col" class="px-3 py-2 text-left font-medium">
                    {{ categoryColumnLabel() }}
                  </th>
                  @for (ds of datasets(); track ds.label) {
                    <th scope="col" class="px-3 py-2 text-right font-medium">
                      {{ ds.label }}
                    </th>
                  }
                </tr>
              </thead>
              <tbody class="divide-y divide-divider bg-surface-card">
                @for (label of labels(); track label; let idx = $index) {
                  <tr class="hover:bg-surface-elevated/50">
                    <td class="px-3 py-2 font-medium text-text-primary">
                      {{ label }}
                    </td>
                    @for (ds of datasets(); track ds.label) {
                      <td class="px-3 py-2 text-right font-mono text-text-secondary tabular-nums">
                        {{ ds.data[idx] ?? 0 }}
                      </td>
                    }
                  </tr>
                }
              </tbody>
            </table>
          </div>
        } @else {
          <table class="sr-only">
            <caption>{{ ariaLabel() }}</caption>
            <thead>
              <tr>
                <th scope="col">{{ categoryColumnLabel() }}</th>
                @for (ds of datasets(); track ds.label) {
                  <th scope="col">{{ ds.label }}</th>
                }
              </tr>
            </thead>
            <tbody>
              @for (label of labels(); track label; let idx = $index) {
                <tr>
                  <td>{{ label }}</td>
                  @for (ds of datasets(); track ds.label) {
                    <td>{{ ds.data[idx] ?? 0 }}</td>
                  }
                </tr>
              }
            </tbody>
          </table>
        }
      }
    </div>
  `,
})
export class AnalyticsChartComponent implements AfterViewInit, OnDestroy {
  readonly chartType = input<'bar' | 'doughnut' | 'line'>('bar');
  readonly labels = input<string[]>([]);
  readonly datasets = input<AnalyticsChartDataset[]>([]);
  readonly heightPx = input<number>(240);
  readonly ariaLabel = input<string>('Analytics chart');
  readonly emptyMessage = input<string>('No chart data available for this range.');
  readonly categoryColumnLabel = input<string>('Segment');
  readonly currencyPrefix = input<string>('');
  readonly showFallbackTable = input<boolean>(false);

  private readonly themeService = inject(ThemeService);
  private readonly canvasRef = viewChild<ElementRef<HTMLCanvasElement>>('chartCanvas');
  private readonly viewReady = signal(false);
  protected readonly canvasRendered = signal(false);
  private chartInstance: Chart | null = null;

  constructor() {
    effect(() => {
      const ready = this.viewReady();
      const canvas = this.canvasRef()?.nativeElement;
      const type = this.chartType();
      const labels = this.labels();
      const datasets = this.datasets();
      const prefix = this.currencyPrefix();
      const isDark = this.themeService.isDark();

      if (!ready || !canvas || labels.length === 0) {
        this.destroyChart();
        return;
      }

      this.renderChart(canvas, type, labels, datasets, prefix, isDark);
    });
  }

  ngAfterViewInit(): void {
    this.viewReady.set(true);
  }

  ngOnDestroy(): void {
    this.destroyChart();
  }

  private renderChart(
    canvas: HTMLCanvasElement,
    type: 'bar' | 'doughnut' | 'line',
    labels: string[],
    datasets: AnalyticsChartDataset[],
    currencyPrefix: string,
    isDark: boolean,
  ): void {
    this.destroyChart();
    const ctx = canvas.getContext?.('2d');
    if (!ctx) {
      this.canvasRendered.set(false);
      return;
    }

    ensureChartRegistered();

    const legendColor = isDark ? '#9FB3B6' : '#43575B';
    const tickColor = isDark ? '#7B9296' : '#5E7377';
    const gridColor = isDark ? '#233337' : '#E6EDF0';
    const tooltipBg = isDark ? '#162124' : '#FFFFFF';
    const tooltipTitle = isDark ? '#E8F0F1' : '#111B1D';
    const tooltipBody = isDark ? '#9FB3B6' : '#43575B';
    const tooltipBorder = isDark ? '#3B545A' : '#BAC7CC';

    const config: ChartConfiguration = {
      type,
      data: {
        labels,
        datasets: datasets.map((d) => ({
          ...d,
          tension: type === 'line' ? 0.25 : undefined,
        })),
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: {
            position: 'bottom',
            labels: {
              boxWidth: 12,
              color: legendColor,
              font: { size: 12 },
            },
          },
          tooltip: {
            backgroundColor: tooltipBg,
            titleColor: tooltipTitle,
            bodyColor: tooltipBody,
            borderColor: tooltipBorder,
            borderWidth: 1,
            callbacks: currencyPrefix
              ? {
                  label: (context) => {
                    const num = Number(context.parsed?.y ?? context.parsed ?? 0);
                    return `${context.dataset.label}: ${currencyPrefix} ${num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
                  },
                }
              : undefined,
          },
        },
        scales:
          type === 'doughnut'
            ? undefined
            : {
                x: {
                  grid: { display: false },
                  ticks: { color: tickColor, font: { size: 11 } },
                },
                y: {
                  beginAtZero: true,
                  grid: { color: gridColor },
                  ticks: { color: tickColor, font: { size: 11 } },
                },
              },
      },
    };

    try {
      this.chartInstance = new Chart(ctx, config);
      this.canvasRendered.set(true);
    } catch {
      this.canvasRendered.set(false);
    }
  }

  private destroyChart(): void {
    if (this.chartInstance) {
      this.chartInstance.destroy();
      this.chartInstance = null;
    }
  }
}
