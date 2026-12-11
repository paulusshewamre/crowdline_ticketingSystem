import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of } from 'rxjs';

import { CommissionAdminService } from '../../../../core/services/commission-admin.service';
import { NotificationService } from '../../../../core/services/notification.service';
import { AdminEventsService } from '../../services/admin-events.service';
import { AdminOrganizersService } from '../../services/admin-organizers.service';
import { AdminCommissionsPage } from './admin-commissions';

describe('AdminCommissionsPage', () => {
  let fixture: ComponentFixture<AdminCommissionsPage>;

  const listRules = vi.fn().mockReturnValue(
    of({
      items: [
        {
          id: 'rule-global',
          scope_type: 'GLOBAL',
          target_name: 'Platform Global',
          rate: '5.00',
          is_active: true,
          created_at: '2026-12-11T00:00:00Z',
          updated_at: '2026-12-11T00:00:00Z',
        },
        {
          id: 'rule-org',
          scope_type: 'ORGANIZER',
          organizer_id: 'org-1',
          target_name: 'Abebe Events PLC',
          rate: '7.50',
          is_active: true,
          created_at: '2026-12-11T00:00:00Z',
          updated_at: '2026-12-11T00:00:00Z',
        },
      ],
      pagination: { page: 1, limit: 20, total: 1, total_pages: 1 },
    }),
  );

  const createRule = vi.fn().mockReturnValue(
    of({
      id: 'rule-new',
      scope_type: 'GLOBAL',
      target_name: 'Platform Global',
      rate: '6.00',
      is_active: true,
      created_at: '2026-12-11T00:00:00Z',
      updated_at: '2026-12-11T00:00:00Z',
    }),
  );

  beforeEach(async () => {
    listRules.mockClear();
    createRule.mockClear();

    await TestBed.configureTestingModule({
      imports: [AdminCommissionsPage],
      providers: [
        {
          provide: CommissionAdminService,
          useValue: {
            listRules,
            createRule,
            updateRule: vi.fn().mockReturnValue(of({})),
          },
        },
        {
          provide: AdminOrganizersService,
          useValue: {
            listOrganizers: vi.fn().mockReturnValue(
              of({
                data: [
                  {
                    id: 'org-1',
                    organization_name: 'Abebe Events PLC',
                    approval_status: 'APPROVED',
                  },
                ],
              }),
            ),
          },
        },
        {
          provide: AdminEventsService,
          useValue: {
            listEvents: vi.fn().mockReturnValue(of({ items: [] })),
          },
        },
        {
          provide: NotificationService,
          useValue: { success: vi.fn(), error: vi.fn() },
        },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(AdminCommissionsPage);
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    await fixture.whenStable();
    fixture.detectChanges();
  });

  it('displays replacement warning on active GLOBAL rule, disables deactivation of sole GLOBAL rule, and submits creation', async () => {
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toContain('EVENT > ORGANIZER > GLOBAL');
    expect(el.querySelector('[data-testid="replace-rule-warning"]')).toBeTruthy();

    const lockedBtn = Array.from(el.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Locked (Default)'),
    ) as HTMLButtonElement | undefined;
    expect(lockedBtn).toBeTruthy();
    expect(lockedBtn!.disabled).toBe(true);

    const rateInput = el.querySelector('#comm-rate') as HTMLInputElement;
    rateInput.value = '6.00';
    rateInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const saveBtn = Array.from(el.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Save Active Rule'),
    ) as HTMLButtonElement;
    saveBtn.click();
    await fixture.whenStable();

    expect(createRule).toHaveBeenCalledWith({
      scope_type: 'GLOBAL',
      rate: '6.00',
    });
  });
});
