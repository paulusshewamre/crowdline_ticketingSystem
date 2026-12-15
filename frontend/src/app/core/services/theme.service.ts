import { DOCUMENT } from '@angular/common';
import {
  computed,
  DestroyRef,
  inject,
  Injectable,
  signal,
} from '@angular/core';

export type ThemeMode = 'light' | 'dark';

export const THEME_STORAGE_KEY = 'crowdline-theme';

@Injectable({ providedIn: 'root' })
export class ThemeService {
  private readonly doc = inject(DOCUMENT);
  private readonly destroyRef = inject(DestroyRef);

  private readonly _hasExplicitPreference = signal<boolean>(false);
  private readonly _theme = signal<ThemeMode>('light');

  readonly theme = this._theme.asReadonly();
  readonly hasExplicitPreference = this._hasExplicitPreference.asReadonly();
  readonly isDark = computed(() => this._theme() === 'dark');
  readonly isLight = computed(() => this._theme() === 'light');

  private initialized = false;

  constructor() {
    this.initialize();
  }

  initialize(): void {
    if (this.initialized) {
      this.applyThemeToDom(this._theme());
      return;
    }
    this.initialized = true;

    const stored = this.readStoredTheme();
    if (stored !== null) {
      this._hasExplicitPreference.set(true);
      this._theme.set(stored);
    } else {
      this._hasExplicitPreference.set(false);
      this._theme.set(this.detectSystemPreference());
    }

    this.applyThemeToDom(this._theme());
    this.listenToSystemPreferenceChanges();
  }

  setTheme(mode: ThemeMode): void {
    this._hasExplicitPreference.set(true);
    this._theme.set(mode);
    this.persistTheme(mode);
    this.applyThemeToDom(mode);
  }

  toggleTheme(): void {
    this.setTheme(this._theme() === 'dark' ? 'light' : 'dark');
  }

  clearPreference(): void {
    this._hasExplicitPreference.set(false);
    const win = this.doc.defaultView;
    try {
      win?.localStorage?.removeItem(THEME_STORAGE_KEY);
    } catch {
      // Ignore storage failures in restricted browsing contexts
    }
    const fallback = this.detectSystemPreference();
    this._theme.set(fallback);
    this.applyThemeToDom(fallback);
  }

  private detectSystemPreference(): ThemeMode {
    const win = this.doc.defaultView;
    try {
      if (win?.matchMedia?.('(prefers-color-scheme: dark)')?.matches) {
        return 'dark';
      }
    } catch {
      // Fall back to light mode when matchMedia is unavailable
    }
    return 'light';
  }

  private readStoredTheme(): ThemeMode | null {
    const win = this.doc.defaultView;
    try {
      const value = win?.localStorage?.getItem(THEME_STORAGE_KEY);
      if (value === 'light' || value === 'dark') {
        return value;
      }
    } catch {
      // Ignore storage access errors
    }
    return null;
  }

  private persistTheme(mode: ThemeMode): void {
    const win = this.doc.defaultView;
    try {
      win?.localStorage?.setItem(THEME_STORAGE_KEY, mode);
    } catch {
      // Ignore storage quota/privacy restrictions
    }
  }

  private applyThemeToDom(mode: ThemeMode): void {
    const root = this.doc.documentElement;
    if (!root) {
      return;
    }
    root.classList.toggle('dark', mode === 'dark');
    root.setAttribute('data-theme', mode);
    root.style.colorScheme = mode;
  }

  private listenToSystemPreferenceChanges(): void {
    const win = this.doc.defaultView;
    let mediaQuery: MediaQueryList | undefined;
    try {
      mediaQuery = win?.matchMedia?.('(prefers-color-scheme: dark)');
    } catch {
      return;
    }
    if (!mediaQuery || typeof mediaQuery.addEventListener !== 'function') {
      return;
    }

    const onChange = (event: MediaQueryListEvent): void => {
      if (this._hasExplicitPreference()) {
        return;
      }
      const next: ThemeMode = event.matches ? 'dark' : 'light';
      this._theme.set(next);
      this.applyThemeToDom(next);
    };

    mediaQuery.addEventListener('change', onChange);
    this.destroyRef.onDestroy(() => {
      mediaQuery?.removeEventListener('change', onChange);
    });
  }
}
