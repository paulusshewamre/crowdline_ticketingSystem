import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';

import {
  THEME_STORAGE_KEY,
  ThemeService,
} from '../../../core/services/theme.service';
import { ThemeToggleComponent } from './theme-toggle';

describe('ThemeToggleComponent', () => {
  let originalMatchMedia: typeof window.matchMedia;

  beforeEach(async () => {
    originalMatchMedia = window.matchMedia;
    localStorage.removeItem(THEME_STORAGE_KEY);
    window.matchMedia = vi.fn().mockReturnValue({
      matches: false,
      media: '(prefers-color-scheme: dark)',
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    } as unknown as MediaQueryList);

    await TestBed.configureTestingModule({
      imports: [ThemeToggleComponent],
    }).compileComponents();
  });

  afterEach(() => {
    window.matchMedia = originalMatchMedia;
    localStorage.removeItem(THEME_STORAGE_KEY);
    document.documentElement.classList.remove('dark');
    document.documentElement.removeAttribute('data-theme');
  });

  it('switches between Light and Dark mode cleanly with accessible state attributes', () => {
    const themeService = TestBed.inject(ThemeService);
    const fixture = TestBed.createComponent(ThemeToggleComponent);
    fixture.detectChanges();

    const btn = (fixture.nativeElement as HTMLElement).querySelector(
      '[data-testid="theme-toggle-btn"]',
    ) as HTMLButtonElement;

    expect(btn).toBeTruthy();
    expect(btn.getAttribute('role')).toBe('switch');
    expect(btn.getAttribute('aria-checked')).toBe('false');
    expect(btn.getAttribute('aria-label')).toContain('Switch to Dark mode');

    btn.click();
    fixture.detectChanges();

    expect(themeService.theme()).toBe('dark');
    expect(btn.getAttribute('aria-checked')).toBe('true');
    expect(btn.getAttribute('aria-label')).toContain('Switch to Light mode');
  });
});
