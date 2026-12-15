import { Component, inject, OnInit, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { getDefaultRouteForRole } from '../../../../core/guards/auth.guard';
import { extractApiError } from '../../../../core/models/api-error.model';
import { UserRole } from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { ThemeToggleComponent } from '../../../../shared/components/theme-toggle/theme-toggle';

/**
 * Validates that `returnUrl` is a safe internal application path permitted
 * for the authenticated user's role, falling back to `getDefaultRouteForRole(role)`.
 */
export function resolveSafeReturnUrl(
  raw: string | null,
  role: UserRole,
): string {
  const fallback = getDefaultRouteForRole(role);
  if (!raw) {
    return fallback;
  }

  const trimmed = raw.trim();
  if (
    !trimmed.startsWith('/') ||
    trimmed.startsWith('//') ||
    trimmed.startsWith('/\\') ||
    trimmed.startsWith('/auth')
  ) {
    return fallback;
  }

  const pathname = trimmed.split(/[?#]/)[0];

  if (pathname === '/admin' || pathname.startsWith('/admin/')) {
    return role === 'ADMIN' ? trimmed : fallback;
  }
  if (pathname === '/organizer' || pathname.startsWith('/organizer/')) {
    return role === 'ORGANIZER' ? trimmed : fallback;
  }
  if (pathname === '/customer' || pathname.startsWith('/customer/')) {
    return role === 'CUSTOMER' ? trimmed : fallback;
  }
  if (pathname === '/events' || pathname.startsWith('/events/')) {
    return trimmed;
  }

  return fallback;
}

@Component({
  selector: 'app-login-page',
  standalone: true,
  imports: [ReactiveFormsModule, RouterLink, ThemeToggleComponent],
  templateUrl: './login-page.html',
})
export class LoginPage implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly authService = inject(AuthService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected readonly showPassword = signal(false);
  protected readonly submitting = signal(false);
  protected readonly errorMessage = signal<string | null>(null);
  protected readonly infoBanner = signal<string | null>(null);

  protected readonly form = this.fb.nonNullable.group({
    email: ['', [Validators.required, Validators.email, Validators.maxLength(255)]],
    password: ['', [Validators.required]],
  });

  ngOnInit(): void {
    const params = this.route.snapshot.queryParamMap;
    const prefillEmail = params.get('email');
    if (prefillEmail) {
      this.form.controls.email.setValue(prefillEmail);
    }

    if (params.get('registered') === '1') {
      this.infoBanner.set(
        'Account created successfully. Sign in with your credentials to continue.',
      );
    } else if (params.get('passwordChanged') === '1') {
      this.infoBanner.set(
        'Your password was updated and active sessions were signed out. Please sign in with your new password.',
      );
    }
  }

  protected togglePasswordVisibility(): void {
    this.showPassword.update((visible) => !visible);
  }

  protected onSubmit(): void {
    if (this.submitting()) {
      return;
    }

    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }

    this.submitting.set(true);
    this.errorMessage.set(null);

    const { email, password } = this.form.getRawValue();

    this.authService
      .login(
        {
          email: email.trim().toLowerCase(),
          password,
        },
        { skipGlobalErrorToast: true },
      )
      .subscribe({
        next: (user) => {
          this.submitting.set(false);
          const destination = resolveSafeReturnUrl(
            this.route.snapshot.queryParamMap.get('returnUrl'),
            user.role,
          );
          void this.router.navigateByUrl(destination);
        },
        error: (err: unknown) => {
          this.submitting.set(false);
          const apiErr = extractApiError(err);
          this.errorMessage.set(apiErr.message);
        },
      });
  }
}
