import { Component, inject } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';

@Component({
  selector: 'app-route-placeholder',
  standalone: true,
  imports: [RouterLink],
  template: `
    <section class="rounded-xl border border-border-subtle bg-surface-card p-6 shadow-xs sm:p-8">
      <div class="flex flex-wrap items-start justify-between gap-4 border-b border-divider pb-5">
        <div>
          <p class="text-xs font-semibold tracking-wider text-brand-action uppercase">
            {{ portal }}
          </p>
          <h1 class="mt-1 text-2xl font-bold tracking-tight text-text-primary">
            {{ title }}
          </h1>
          <p class="mt-1 text-sm text-text-secondary">
            {{ description }}
          </p>
        </div>
        @if (backLink && backLabel) {
          <a
            [routerLink]="backLink"
            class="inline-flex h-10 items-center rounded-lg border border-border-strong bg-white px-4 text-sm font-medium text-text-primary transition hover:bg-slate-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-action"
          >
            {{ backLabel }}
          </a>
        }
      </div>
      <div class="mt-6 rounded-lg border border-dashed border-border-strong bg-surface-subtle p-6 text-sm text-text-secondary">
        This workspace view is wired into the DAFTECH portal router and ready for feature implementation.
      </div>
    </section>
  `,
})
export class RoutePlaceholderPage {
  private readonly route = inject(ActivatedRoute);

  protected readonly portal =
    (this.route.snapshot.data['portal'] as string | undefined) ?? 'DAFTECH';
  protected readonly title =
    (this.route.snapshot.data['title'] as string | undefined) ?? 'Workspace';
  protected readonly description =
    (this.route.snapshot.data['description'] as string | undefined) ??
    'Manage your DAFTECH activity.';
  protected readonly backLink = this.route.snapshot.data['backLink'] as
    | string
    | undefined;
  protected readonly backLabel = this.route.snapshot.data['backLabel'] as
    | string
    | undefined;
}
