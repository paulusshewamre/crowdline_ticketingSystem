import { AbstractControl, ValidationErrors, ValidatorFn } from '@angular/forms';

export const MIN_PASSWORD_BYTES = 8;
export const MAX_PASSWORD_BYTES = 72;

const utf8Encoder = new TextEncoder();

export function utf8ByteLength(value: string): number {
  return utf8Encoder.encode(value).length;
}

/**
 * Validates that a password's UTF-8 encoded length falls within [8, 72] bytes,
 * matching the Go backend's bcrypt byte-length enforcement (FR-01).
 */
export function passwordByteLengthValidator(
  minBytes: number = MIN_PASSWORD_BYTES,
  maxBytes: number = MAX_PASSWORD_BYTES,
): ValidatorFn {
  return (control: AbstractControl): ValidationErrors | null => {
    const value = control.value;
    if (typeof value !== 'string' || value.length === 0) {
      return null;
    }

    const byteLength = utf8ByteLength(value);
    if (byteLength < minBytes) {
      return {
        passwordMinBytes: {
          requiredBytes: minBytes,
          actualBytes: byteLength,
        },
      };
    }

    if (byteLength > maxBytes) {
      return {
        passwordMaxBytes: {
          maxBytes,
          actualBytes: byteLength,
        },
      };
    }

    return null;
  };
}

/**
 * Group-level validator ensuring `new_password` and `confirm_new_password` match.
 */
export function passwordsMatchValidator(
  passwordControlName = 'new_password',
  confirmControlName = 'confirm_new_password',
): ValidatorFn {
  return (group: AbstractControl): ValidationErrors | null => {
    const password = group.get(passwordControlName)?.value;
    const confirm = group.get(confirmControlName)?.value;

    if (typeof confirm !== 'string' || confirm.length === 0) {
      return null;
    }

    return password === confirm ? null : { passwordMismatch: true };
  };
}
