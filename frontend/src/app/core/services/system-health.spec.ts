
import {
  provideHttpClient,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import {
  SystemHealth,
  SystemHealthError,
} from './system-health';

describe('SystemHealth', () => {
  let service: SystemHealth;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });

    service = TestBed.inject(SystemHealth);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('should be created', () => {
    expect(service).toBeTruthy();
  });

  it('should return the backend health status when the request succeeds', async () => {
    const expectedResponse = {
      data: {
        status: 'ok',
      },
    };

    const responsePromise = firstValueFrom(
      service.checkHealth(),
    );

    const request = httpMock.expectOne('/health');

    expect(request.request.method).toBe('GET');

    request.flush(expectedResponse);

    await expect(responsePromise).resolves.toEqual(
      expectedResponse,
    );
  });

  it('should handle a 503 database unavailable response', async () => {
    const responsePromise = firstValueFrom(
      service.checkHealth(),
    );

    const request = httpMock.expectOne('/health');

    request.flush(
      {
        error: {
          code: 'DATABASE_UNAVAILABLE',
          message: 'Database is unavailable',
        },
        request_id: 'request-123',
      },
      {
        status: 503,
        statusText: 'Service Unavailable',
      },
    );

    await expect(responsePromise).rejects.toMatchObject({
      name: 'SystemHealthError',
      code: 'DATABASE_UNAVAILABLE',
      message: 'Database is unavailable',
      requestId: 'request-123',
      status: 503,
    });
  });

  it('should handle network failures', async () => {
    const responsePromise = firstValueFrom(
      service.checkHealth(),
    );

    const request = httpMock.expectOne('/health');

    request.error(new ProgressEvent('error'));

    await expect(responsePromise).rejects.toMatchObject({
      name: 'SystemHealthError',
      code: 'NETWORK_ERROR',
      message: 'Unable to connect to the Crowdline backend.',
      status: 0,
    });
  });

  it('should handle unexpected HTTP error responses', async () => {
    const responsePromise = firstValueFrom(
      service.checkHealth(),
    );

    const request = httpMock.expectOne('/health');

    request.flush(
      { unexpected: 'response' },
      {
        status: 500,
        statusText: 'Internal Server Error',
      },
    );

    await expect(responsePromise).rejects.toBeInstanceOf(
      SystemHealthError,
    );

    await expect(responsePromise).rejects.toMatchObject({
      code: 'HTTP_ERROR',
      message: 'The request could not be completed.',
      status: 500,
    });
  });
});
