import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { ThemeService } from '../../../core/services/theme.service';

@Component({
  selector: 'app-theme-toggle',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      type="button"
      role="switch"
      data-testid="theme-toggle-btn"
      [attr.aria-checked]="themeService.isDark()"
      [attr.aria-label]="
        themeService.isDark()
          ? 'Switch to Light mode'
          : 'Switch to Dark mode'
      "
      [attr.title]="
        themeService.isDark()
          ? 'Dark mode active — click for Light mode'
          : 'Light mode active — click for Dark mode'
      "
      (click)="themeService.toggleTheme()"
      class="group inline-flex h-9 items-center gap-1 rounded-full border border-border-subtle bg-surface-elevated p-1 text-xs font-medium text-text-secondary transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-action focus-visible:ring-offset-2 focus-visible:ring-offset-bg-canvas"
    >
      <span
        aria-hidden="true"
        class="inline-flex h-7 items-center gap-1.5 rounded-full px-2 transition-colors"
        [class.bg-brand-action]="themeService.isLight()"
        [class.text-text-inverse]="themeService.isLight()"
        [class.shadow-xs]="themeService.isLight()"
        [class.text-text-muted]="themeService.isDark()"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2" />
          <path d="M12 20v2" />
          <path d="m4.93 4.93 1.41 1.41" />
          <path d="m17.66 17.66 1.41 1.41" />
          <path d="M2 12h2" />
          <path d="M20 12h2" />
          <path d="m6.34 17.66-1.41 1.41" />
          <path d="m19.07 4.93-1.41 1.41" />
        </svg>
        @if (!compact()) {
          <span class="hidden sm:inline font-semibold">Light</span>
        }
      </span>
      <span
        aria-hidden="true"
        class="inline-flex h-7 items-center gap-1.5 rounded-full px-2 transition-colors"
        [class.bg-brand-action]="themeService.isDark()"
        [class.text-text-inverse]="themeService.isDark()"
        [class.shadow-xs]="themeService.isDark()"
        [class.text-text-muted]="themeService.isLight()"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
        </svg>
        @if (!compact()) {
          <span class="hidden sm:inline font-semibold">Dark</span>
        }
      </span>
    </button>
  `,
})
export class ThemeToggleComponent {
  protected readonly themeService = inject(ThemeService);
  readonly compact = input<boolean>(false);
}
