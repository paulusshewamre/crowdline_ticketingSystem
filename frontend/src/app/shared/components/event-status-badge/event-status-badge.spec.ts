import { ComponentFixture, TestBed } from '@angular/core/testing';

import { EVENT_STATUSES, EventStatus } from '../../../core/models/event.model';
import { EventStatusBadgeComponent } from './event-status-badge';

const EXPECTED_STATUS_CLASSES: Record<
  EventStatus,
  { badge: string[]; dot: string[] }
> = {
  DRAFT: {
    badge: ['bg-status-neutral-bg', 'text-status-neutral-text', 'border-status-neutral-border'],
    dot: ['border-dashed', 'border-status-neutral-dot', 'bg-transparent'],
  },
  PENDING_REVIEW: {
    badge: ['bg-status-info-bg', 'text-status-info-text', 'border-status-info-border'],
    dot: ['bg-status-info-dot'],
  },
  CHANGES_REQUESTED: {
    badge: ['bg-status-warning-bg', 'text-status-warning-text', 'border-status-warning-border'],
    dot: ['bg-status-warning-dot'],
  },
  APPROVED: {
    badge: ['bg-status-success-bg', 'text-status-success-text', 'border-status-success-border'],
    dot: ['bg-status-success-dot'],
  },
  REJECTED: {
    badge: ['bg-status-danger-bg', 'text-status-danger-text', 'border-status-danger-border'],
    dot: ['bg-status-danger-dot'],
  },
  SUSPENDED: {
    badge: ['bg-status-danger-bg', 'text-status-danger-text', 'border-status-danger-border'],
    dot: ['bg-status-danger-dot'],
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

  it('renders readable labels, attributes, and theme-adaptive status CSS classes for all 6 event statuses', () => {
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
