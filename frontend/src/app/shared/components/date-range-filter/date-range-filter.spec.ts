import { ComponentFixture, TestBed } from '@angular/core/testing';

import {
  DateRangeFilterComponent,
  DateRangeSelection,
} from './date-range-filter';

describe('DateRangeFilterComponent', () => {
  let fixture: ComponentFixture<DateRangeFilterComponent>;
  let component: DateRangeFilterComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [DateRangeFilterComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(DateRangeFilterComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('emits selected date ranges for presets and custom apply', () => {
    const emitted: DateRangeSelection[] = [];
    component.rangeChange.subscribe((val) => emitted.push(val));

    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    const last7Btn = buttons.find((b) =>
      b.textContent?.includes('Last 7 Days'),
    );
    expect(last7Btn).toBeTruthy();
    last7Btn!.click();

    expect(emitted.length).toBe(1);
    expect(emitted[0].from).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(emitted[0].to).toMatch(/^\d{4}-\d{2}-\d{2}$/);

    const allTimeBtn = buttons.find((b) => b.textContent?.includes('All Time'));
    allTimeBtn!.click();
    expect(emitted[1]).toEqual({ from: '', to: '' });
  });
});
