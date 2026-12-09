import { computed, Injectable, signal } from '@angular/core';

@Injectable({ providedIn: 'root' })
export class LoadingService {
  private readonly activeRequestsSignal = signal<number>(0);

  readonly activeRequests = this.activeRequestsSignal.asReadonly();
  readonly isLoading = computed(() => this.activeRequestsSignal() > 0);

  begin(): void {
    this.activeRequestsSignal.update((count) => count + 1);
  }

  end(): void {
    this.activeRequestsSignal.update((count) => Math.max(0, count - 1));
  }

  reset(): void {
    this.activeRequestsSignal.set(0);
  }
}
