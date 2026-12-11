import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AnalyticsChartComponent } from './analytics-chart';

describe('AnalyticsChartComponent', () => {
  let fixture: ComponentFixture<AnalyticsChartComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [AnalyticsChartComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(AnalyticsChartComponent);
  });

  it('renders empty message when labels are empty and accessible fallback rows when data is provided', () => {
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'No chart data available',
    );

    fixture.componentRef.setInput('labels', ['VIP', 'Regular']);
    fixture.componentRef.setInput('datasets', [
      { label: 'Gross (ETB)', data: [3000, 1500] },
    ]);
    fixture.detectChanges();

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('VIP');
    expect(text).toContain('3000');
  });
});
