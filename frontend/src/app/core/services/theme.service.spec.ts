import { DOCUMENT } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';

import { THEME_STORAGE_KEY, ThemeService } from './theme.service';

describe('ThemeService', () => {
  let originalMatchMedia: typeof window.matchMedia;

  function mockMatchMedia(prefersDark: boolean): {
    dispatch: (matches: boolean) => void;
  } {
    let listener: ((ev: MediaQueryListEvent) => void) | null = null;
    const mql = {
      matches: prefersDark,
      media: '(prefers-color-scheme: dark)',
      addEventListener: (_event: string, cb: (ev: MediaQueryListEvent) => void) => {
        listener = cb;
      },
      removeEventListener: () => {
        listener = null;
      },
    } as unknown as MediaQueryList;

    window.matchMedia = vi.fn().mockReturnValue(mql);
    return {
      dispatch: (matches: boolean) => {
        listener?.({ matches } as MediaQueryListEvent);
      },
    };
  }

  beforeEach(() => {
    originalMatchMedia = window.matchMedia;
    localStorage.removeItem(THEME_STORAGE_KEY);
    document.documentElement.classList.remove('dark');
    document.documentElement.removeAttribute('data-theme');
    document.documentElement.style.colorScheme = '';
  });

  afterEach(() => {
    window.matchMedia = originalMatchMedia;
    localStorage.removeItem(THEME_STORAGE_KEY);
    document.documentElement.classList.remove('dark');
    document.documentElement.removeAttribute('data-theme');
    document.documentElement.style.colorScheme = '';
  });

  it('initializes from saved localStorage preference before OS preference', () => {
    localStorage.setItem(THEME_STORAGE_KEY, 'light');
    mockMatchMedia(true);

    const service = TestBed.inject(ThemeService);
    const doc = TestBed.inject(DOCUMENT);

    expect(service.theme()).toBe('light');
    expect(service.hasExplicitPreference()).toBe(true);
    expect(doc.documentElement.classList.contains('dark')).toBe(false);
    expect(doc.documentElement.getAttribute('data-theme')).toBe('light');
  });

  it('uses system dark preference when no saved preference exists', () => {
    const mm = mockMatchMedia(true);

    const service = TestBed.inject(ThemeService);

    expect(service.theme()).toBe('dark');
    expect(service.hasExplicitPreference()).toBe(false);
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    // Responds to OS theme updates while no explicit choice was stored
    mm.dispatch(false);
    expect(service.theme()).toBe('light');
    expect(document.documentElement.classList.contains('dark')).toBe(false);
  });

  it('falls back to light mode when no saved or dark system preference exists', () => {
    mockMatchMedia(false);

    const service = TestBed.inject(ThemeService);

    expect(service.theme()).toBe('light');
    expect(service.isLight()).toBe(true);
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
  });

  it('persists explicit toggles and overrides subsequent OS changes', () => {
    const mm = mockMatchMedia(false);
    const service = TestBed.inject(ThemeService);

    service.toggleTheme();

    expect(service.theme()).toBe('dark');
    expect(service.isDark()).toBe(true);
    expect(service.hasExplicitPreference()).toBe(true);
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    mm.dispatch(false);
    expect(service.theme()).toBe('dark');
  });
});
