import { ComponentFixture, TestBed } from '@angular/core/testing';

import { KpiCardComponent } from './kpi-card';

describe('KpiCardComponent', () => {
  let fixture: ComponentFixture<KpiCardComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [KpiCardComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(KpiCardComponent);
    fixture.componentRef.setInput('label', 'Gross Sales');
    fixture.componentRef.setInput('value', 'ETB 1,500.00');
    fixture.componentRef.setInput('subtitle', '12 Confirmed Orders');
    fixture.detectChanges();
  });

  it('renders KPI label, tabular value, and subtitle', () => {
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toContain('Gross Sales');
    expect(el.textContent).toContain('ETB 1,500.00');
    expect(el.textContent).toContain('12 Confirmed Orders');
  });
});
