import { Component, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { extractApiError } from '../../../../core/models/api-error.model';
import { SelfRegistrableRole } from '../../../../core/models/user.model';
import { AuthService } from '../../../../core/services/auth.service';
import { ThemeToggleComponent } from '../../../../shared/components/theme-toggle/theme-toggle';
import {
  passwordByteLengthValidator,
  utf8ByteLength,
} from '../../../../shared/validators/password-byte-length.validator';

/**
 * Self-registration view matching Stitch `auth-register.html`.
 * Per the Stitch design, registration uses a single password field with live
 * 8-72 UTF-8 byte validation (`passwordByteLengthValidator`), whereas password
 * confirmation (`passwordsMatchValidator`) is used on `AccountProfilePage`.
 */
@Component({
  selector: 'app-register-page',
  standalone: true,
  imports: [ReactiveFormsModule, RouterLink, ThemeToggleComponent],
  templateUrl: './register-page.html',
})
export class RegisterPage {
  private readonly fb = inject(FormBuilder);
  private readonly authService = inject(AuthService);
  private readonly router = inject(Router);

  protected readonly showPassword = signal(false);
  protected readonly submitting = signal(false);
  protected readonly errorMessage = signal<string | null>(null);

  protected readonly form = this.fb.nonNullable.group({
    role: ['CUSTOMER' as SelfRegistrableRole, [Validators.required]],
    full_name: [
      '',
      [Validators.required, Validators.minLength(2), Validators.maxLength(150)],
    ],
    email: ['', [Validators.required, Validators.email, Validators.maxLength(255)]],
    phone: ['', [Validators.maxLength(30)]],
    password: ['', [Validators.required, passwordByteLengthValidator()]],
  });

  protected selectRole(role: SelfRegistrableRole): void {
    this.form.controls.role.setValue(role);
  }

  protected togglePasswordVisibility(): void {
    this.showPassword.update((visible) => !visible);
  }

  protected currentPasswordBytes(): number {
    return utf8ByteLength(this.form.controls.password.value);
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

    const raw = this.form.getRawValue();
    const trimmedPhone = raw.phone.trim();
    const normalizedEmail = raw.email.trim().toLowerCase();

    this.authService
      .register(
        {
          role: raw.role,
          full_name: raw.full_name.trim(),
          email: normalizedEmail,
          phone: trimmedPhone.length > 0 ? trimmedPhone : null,
          password: raw.password,
        },
        { skipGlobalErrorToast: true },
      )
      .subscribe({
        next: () => {
          this.submitting.set(false);
          void this.router.navigate(['/auth/login'], {
            queryParams: {
              registered: '1',
              email: normalizedEmail,
            },
          });
        },
        error: (err: unknown) => {
          this.submitting.set(false);
          const apiErr = extractApiError(err);
          this.errorMessage.set(apiErr.message);
        },
      });
  }
}
