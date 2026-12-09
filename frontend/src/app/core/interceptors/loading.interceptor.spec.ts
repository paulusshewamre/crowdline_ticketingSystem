import {
  HttpClient,
  HttpContext,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import { LoadingService } from '../services/loading.service';
import { SKIP_GLOBAL_LOADING } from './http-context.tokens';
import { loadingInterceptor } from './loading.interceptor';

describe('loadingInterceptor', () => {
  let http: HttpClient;
  let httpMock: HttpTestingController;
  let loadingService: LoadingService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([loadingInterceptor])),
        provideHttpClientTesting(),
      ],
    });

    http = TestBed.inject(HttpClient);
    httpMock = TestBed.inject(HttpTestingController);
    loadingService = TestBed.inject(LoadingService);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('tracks concurrent in-flight requests and resets when settled', async () => {
    expect(loadingService.isLoading()).toBe(false);

    const p1 = firstValueFrom(http.get('/api/v1/one'));
    const p2 = firstValueFrom(http.get('/api/v1/two'));

    expect(loadingService.activeRequests()).toBe(2);
    expect(loadingService.isLoading()).toBe(true);

    httpMock.expectOne('/api/v1/one').flush({ ok: true });
    await p1;
    expect(loadingService.activeRequests()).toBe(1);
    expect(loadingService.isLoading()).toBe(true);

    httpMock
      .expectOne('/api/v1/two')
      .flush(null, { status: 500, statusText: 'Server Error' });
    await expect(p2).rejects.toBeTruthy();

    expect(loadingService.activeRequests()).toBe(0);
    expect(loadingService.isLoading()).toBe(false);
  });

  it('skips tracking when SKIP_GLOBAL_LOADING context token is true', async () => {
    const p = firstValueFrom(
      http.get('/api/v1/silent', {
        context: new HttpContext().set(SKIP_GLOBAL_LOADING, true),
      }),
    );

    expect(loadingService.activeRequests()).toBe(0);
    expect(loadingService.isLoading()).toBe(false);

    httpMock.expectOne('/api/v1/silent').flush({ ok: true });
    await p;
    expect(loadingService.activeRequests()).toBe(0);
  });
});
