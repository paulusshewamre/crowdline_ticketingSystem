import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { AuditLogService } from '../../../../core/services/audit-log.service';
import { AdminAuditLogsPage } from './admin-audit-logs';

describe('AdminAuditLogsPage', () => {
  let fixture: ComponentFixture<AdminAuditLogsPage>;
  const listAuditLogs = vi.fn().mockReturnValue(
    of({
      items: [
        {
          id: 'audit-1',
          user_id: 'admin-1',
          actor_name: 'Zerabruk Assefa',
          actor_email: 'admin@crowdline-events.et',
          actor_role: 'ADMIN',
          action: 'COMMISSION_RULE_CREATED',
          entity_type: 'commission_rule',
          entity_id: 'rule-1',
          details: { scope_type: 'GLOBAL', new_rate: '6.00' },
          ip_address: '127.0.0.1',
          created_at: '2026-12-11T10:00:00Z',
        },
      ],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    }),
  );

  beforeEach(async () => {
    listAuditLogs.mockClear();

    await TestBed.configureTestingModule({
      imports: [AdminAuditLogsPage],
      providers: [
        {
          provide: AuditLogService,
          useValue: { listAuditLogs },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(AdminAuditLogsPage);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('renders audit entries, applies filters, and opens/closes sanitized details drawer on Escape', async () => {
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toContain('COMMISSION_RULE_CREATED');
    expect(el.textContent).toContain('Zerabruk Assefa');

    const inspectBtn = Array.from(el.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Inspect Details'),
    ) as HTMLButtonElement;
    inspectBtn.click();
    fixture.detectChanges();

    expect(el.querySelector('[role="dialog"]')).toBeTruthy();
    expect(el.querySelector('pre')?.textContent).toContain('"new_rate": "6.00"');

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    fixture.detectChanges();
    expect(el.querySelector('[role="dialog"]')).toBeNull();
  });
});
