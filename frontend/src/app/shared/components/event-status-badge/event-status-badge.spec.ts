import { ComponentFixture, TestBed } from '@angular/core/testing';

import { EVENT_STATUSES, EventStatus } from '../../../core/models/event.model';
import { EventStatusBadgeComponent } from './event-status-badge';

const EXPECTED_STATUS_CLASSES: Record<
  EventStatus,
  { badge: string[]; dot: string[] }
> = {
  DRAFT: {
    badge: ['bg-slate-100', 'text-slate-700', 'border-slate-300'],
    dot: ['border-dashed', 'border-slate-500', 'bg-transparent'],
  },
  PENDING_REVIEW: {
    badge: ['bg-blue-50', 'text-blue-700', 'border-blue-200'],
    dot: ['bg-blue-600'],
  },
  CHANGES_REQUESTED: {
    badge: ['bg-amber-50', 'text-amber-800', 'border-amber-200'],
    dot: ['bg-amber-500'],
  },
  APPROVED: {
    badge: ['bg-emerald-50', 'text-emerald-700', 'border-emerald-200'],
    dot: ['bg-emerald-600'],
  },
  REJECTED: {
    badge: ['bg-red-50', 'text-red-700', 'border-red-200'],
    dot: ['bg-red-600'],
  },
  SUSPENDED: {
    badge: ['bg-rose-50', 'text-rose-800', 'border-rose-300'],
    dot: ['bg-rose-600'],
  },
};

describe('EventStatusBadgeComponent', () => {
  let fixture: ComponentFixture<EventStatusBadgeComponent>;

  beforeEach(async () => {
    TestBed.resetTestingModule();
    await TestBed.configureTestingModule({
      imports: [EventStatusBadgeComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(EventStatusBadgeComponent);
  });

  it('renders readable labels, attributes, and DESIGN.md status CSS classes for all 6 event statuses', () => {
    for (const opt of EVENT_STATUSES) {
      fixture.componentRef.setInput('status', opt.value);
      fixture.detectChanges();

      const badge = fixture.nativeElement.querySelector(
        'span[data-status]',
      ) as HTMLElement;
      expect(badge).toBeTruthy();
      expect(badge.getAttribute('data-status')).toBe(opt.value);
      expect(badge.textContent?.trim()).toBe(opt.label);

      const expected = EXPECTED_STATUS_CLASSES[opt.value];
      for (const cls of expected.badge) {
        expect(badge.classList.contains(cls)).toBe(true);
      }

      const dot = badge.querySelector('span[aria-hidden="true"]') as HTMLElement;
      expect(dot).toBeTruthy();
      for (const cls of expected.dot) {
        expect(dot.classList.contains(cls)).toBe(true);
      }
    }
  });
});
