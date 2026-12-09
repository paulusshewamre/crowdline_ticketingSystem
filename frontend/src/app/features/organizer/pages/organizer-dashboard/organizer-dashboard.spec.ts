import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../../../environments/environment';
import { User } from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { OrganizerDashboard } from './organizer-dashboard';

describe('OrganizerDashboard', () => {
  let authService: AuthService;
  let httpMock: HttpTestingController;
  const apiBase = environment.apiBaseUrl;

  const organizerUser: User = {
    id: '11111111-1111-1111-1111-111111111111',
    full_name: 'Dawit Mekonnen',
    email: 'dawit@abebeevents.et',
    phone: '+251911456789',
    role: 'ORGANIZER',
    is_active: true,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
  };

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [OrganizerDashboard],
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();

    authService = TestBed.inject(AuthService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function signInOrganizer(): Promise<void> {
    const p = firstValueFrom(
      authService.login({
        email: organizerUser.email,
        password: 'Password123!',
      }),
    );
    httpMock.expectOne(`${apiBase}/auth/login`).flush({
      data: { access_token: 'jwt-org', user: organizerUser },
    });
    await p;
    TestBed.flushEffects();
  }

  it('renders onboarding banner when organizer has no profile yet (404)', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(OrganizerDashboard);
    fixture.detectChanges();

    httpMock
      .expectOne(`${apiBase}/organizers/me`)
      .flush(
        { error: { code: 'ORGANIZER_PROFILE_NOT_FOUND', message: 'Not found' } },
        { status: 404, statusText: 'Not Found' },
      );

    await Promise.resolve();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const banner = host.querySelector('[data-testid="approval-banner-missing"]');
    expect(banner).toBeTruthy();
    expect(banner?.textContent).toContain('Complete Your Organization Profile');
  });

  it('renders PENDING banner when organizer application is under review', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(OrganizerDashboard);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizers/me`).flush({
      data: {
        id: 'prof-1',
        user_id: organizerUser.id,
        organization_name: 'Abebe Events PLC',
        approval_status: 'PENDING',
      },
    });

    await Promise.resolve();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const banner = host.querySelector('[data-testid="approval-banner-pending"]');
    expect(banner).toBeTruthy();
    expect(banner?.textContent).toContain('Abebe Events PLC');
    expect(banner?.textContent).toContain('Under Administrative Review');
  });

  it('renders REJECTED alert banner with rejection_reason and resubmission CTA', async () => {
    await signInOrganizer();

    const fixture = TestBed.createComponent(OrganizerDashboard);
    fixture.detectChanges();

    httpMock.expectOne(`${apiBase}/organizers/me`).flush({
      data: {
        id: 'prof-1',
        user_id: organizerUser.id,
        organization_name: 'Abebe Events PLC',
        approval_status: 'REJECTED',
        rejection_reason: 'Please attach TIN certificate.',
      },
    });

    await Promise.resolve();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    const banner = host.querySelector(
      '[data-testid="approval-banner-rejected"]',
    );
    expect(banner).toBeTruthy();
    expect(banner?.getAttribute('role')).toBe('alert');
    expect(banner?.textContent).toContain('Please attach TIN certificate.');
    expect(banner?.textContent).toContain('Update & Resubmit Application');
  });
});
