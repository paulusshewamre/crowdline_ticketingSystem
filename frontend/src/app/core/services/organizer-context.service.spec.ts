import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { environment } from '../../../environments/environment';
import { User } from '../models/user.model';
import { AuthService } from './auth.service';
import { OrganizerContextService } from './organizer-context.service';

describe('OrganizerContextService', () => {
  let service: OrganizerContextService;
  let authService: AuthService;
  let httpMock: HttpTestingController;

  const apiBase = environment.apiBaseUrl;
  const orgUserA: User = {
    id: '11111111-1111-1111-1111-111111111111',
    full_name: 'Organizer A',
    email: 'orga@crowdline.et',
    phone: null,
    role: 'ORGANIZER',
    is_active: true,
    created_at: '2026-12-09T10:00:00Z',
    updated_at: '2026-12-09T10:00:00Z',
  };
  const orgUserB: User = {
    ...orgUserA,
    id: '22222222-2222-2222-2222-222222222222',
    email: 'orgb@crowdline.et',
  };

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });

    service = TestBed.inject(OrganizerContextService);
    authService = TestBed.inject(AuthService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  async function signIn(user: User): Promise<void> {
    const p = firstValueFrom(
      authService.login({ email: user.email, password: 'Password123!' }),
    );
    httpMock
      .expectOne(`${apiBase}/auth/login`)
      .flush({ data: { access_token: 'jwt', user } });
    await p;
    TestBed.flushEffects();
  }

  it('does not let an older user request clear a newer user in-flight check', async () => {
    await signIn(orgUserA);

    const checkAPromise = service.ensureApprovalStatus();
    const reqA = httpMock.expectOne(`${apiBase}/organizers/me`);

    // Switch to Organizer B while Organizer A's request is still in flight
    await signIn(orgUserB);

    const checkB1Promise = service.ensureApprovalStatus();
    const checkB2Promise = service.ensureApprovalStatus();
    // Both concurrent calls for Organizer B must share the single in-flight request
    const reqB = httpMock.expectOne(`${apiBase}/organizers/me`);

    // Now Organizer A's stale request completes; its finally() must NOT clear Organizer B's inFlightCheck
    reqA.flush({
      data: {
        id: 'prof-a',
        user_id: orgUserA.id,
        organization_name: 'Org A',
        approval_status: 'REJECTED',
      },
    });
    await expect(checkAPromise).resolves.toBe('REJECTED');
    expect(service.profile()).toBeNull();

    // A third call for Organizer B while reqB is still pending still deduplicates to reqB
    const checkB3Promise = service.ensureApprovalStatus();
    httpMock.expectNone(`${apiBase}/organizers/me`);

    reqB.flush({
      data: {
        id: 'prof-b',
        user_id: orgUserB.id,
        organization_name: 'Org B',
        approval_status: 'APPROVED',
      },
    });

    await expect(checkB1Promise).resolves.toBe('APPROVED');
    await expect(checkB2Promise).resolves.toBe('APPROVED');
    await expect(checkB3Promise).resolves.toBe('APPROVED');
    expect(service.isApproved()).toBe(true);
    expect(service.profile()?.id).toBe('prof-b');
  });
});
