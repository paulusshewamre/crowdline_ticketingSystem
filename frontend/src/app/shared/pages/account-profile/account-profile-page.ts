import { Component, computed, effect, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';

import { extractApiError } from '../../../core/models/api-error.model';
import { AuthService } from '../../../core/services/auth.service';
import {
  passwordByteLengthValidator,
  passwordsMatchValidator,
} from '../../validators/password-byte-length.validator';

@Component({
  selector: 'app-account-profile-page',
  standalone: true,
  imports: [ReactiveFormsModule],
  templateUrl: './account-profile-page.html',
})
export class AccountProfilePage {
  private readonly fb = inject(FormBuilder);
  protected readonly authService = inject(AuthService);
  private readonly router = inject(Router);

  protected readonly savingProfile = signal(false);
  protected readonly profileSuccess = signal<string | null>(null);
  protected readonly profileError = signal<string | null>(null);

  protected readonly savingPassword = signal(false);
  protected readonly passwordError = signal<string | null>(null);

  protected readonly showCurrentPassword = signal(false);
  protected readonly showNewPassword = signal(false);
  protected readonly showConfirmPassword = signal(false);

  private hydratedForUserId: string | null = null;

  protected readonly userInitials = computed(() => {
    const name = this.authService.currentUser()?.full_name?.trim() ?? '';
    if (!name) {
      return 'U';
    }
    return name
      .split(/\s+/)
      .slice(0, 2)
      .map((part) => part[0]?.toUpperCase() ?? '')
      .join('');
  });

  protected readonly profileForm = this.fb.nonNullable.group({
    full_name: [
      '',
      [Validators.required, Validators.minLength(2), Validators.maxLength(150)],
    ],
    phone: ['', [Validators.maxLength(30)]],
  });

  protected readonly passwordForm = this.fb.nonNullable.group(
    {
      current_password: ['', [Validators.required]],
      new_password: ['', [Validators.required, passwordByteLengthValidator()]],
      confirm_new_password: ['', [Validators.required]],
    },
    { validators: [passwordsMatchValidator('new_password', 'confirm_new_password')] },
  );

  constructor() {
    effect(() => {
      const user = this.authService.currentUser();
      if (!user) {
        this.hydratedForUserId = null;
        return;
      }

      // Hydrate once on user load, or refresh only when the user has no unsaved edits.
      if (this.hydratedForUserId !== user.id || this.profileForm.pristine) {
        this.profileForm.patchValue(
          {
            full_name: user.full_name,
            phone: user.phone ?? '',
          },
          { emitEvent: false },
        );
        this.profileForm.markAsPristine();
        this.hydratedForUserId = user.id;
      }
    });
  }

  protected saveProfile(): void {
    if (this.savingProfile()) {
      return;
    }

    if (this.profileForm.invalid) {
      this.profileForm.markAllAsTouched();
      return;
    }

    this.savingProfile.set(true);
    this.profileSuccess.set(null);
    this.profileError.set(null);

    const raw = this.profileForm.getRawValue();
    const trimmedPhone = raw.phone.trim();

    this.authService
      .updateMe(
        {
          full_name: raw.full_name.trim(),
          phone: trimmedPhone.length > 0 ? trimmedPhone : null,
        },
        { skipGlobalErrorToast: true },
      )
      .subscribe({
        next: () => {
          this.savingProfile.set(false);
          this.profileForm.markAsPristine();
          this.profileSuccess.set('Profile changes saved successfully.');
        },
        error: (err: unknown) => {
          this.savingProfile.set(false);
          this.profileError.set(extractApiError(err).message);
        },
      });
  }

  protected updatePassword(): void {
    if (this.savingPassword()) {
      return;
    }

    if (this.passwordForm.invalid) {
      this.passwordForm.markAllAsTouched();
      return;
    }

    this.savingPassword.set(true);
    this.passwordError.set(null);

    const { current_password, new_password } = this.passwordForm.getRawValue();

    this.authService
      .updateMe(
        {
          current_password,
          new_password,
        },
        { skipGlobalErrorToast: true },
      )
      .subscribe({
        next: () => {
          this.savingPassword.set(false);
          // Guarantee local session state is cleared before redirecting to login.
          if (this.authService.isAuthenticated()) {
            this.authService.clearSession();
          }
          this.passwordForm.reset();
          void this.router.navigate(['/auth/login'], {
            queryParams: { passwordChanged: '1' },
          });
        },
        error: (err: unknown) => {
          this.savingPassword.set(false);
          this.passwordError.set(extractApiError(err).message);
        },
      });
  }
}
