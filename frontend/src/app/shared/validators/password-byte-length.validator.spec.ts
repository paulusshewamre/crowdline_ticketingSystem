import { FormControl, FormGroup } from '@angular/forms';

import {
  passwordByteLengthValidator,
  passwordsMatchValidator,
  utf8ByteLength,
} from './password-byte-length.validator';

describe('passwordByteLengthValidator & passwordsMatchValidator', () => {
  const byteValidator = passwordByteLengthValidator();

  it('computes exact UTF-8 byte lengths for ASCII and multibyte characters', () => {
    expect(utf8ByteLength('abcdefgh')).toBe(8);
    expect(utf8ByteLength('éééé')).toBe(8);
    expect(utf8ByteLength('😀😀')).toBe(8);
    expect(utf8ByteLength('a'.repeat(72))).toBe(72);
    expect(utf8ByteLength('😀'.repeat(18))).toBe(72);
    expect(utf8ByteLength('😀'.repeat(19))).toBe(76);
  });

  it('enforces the exact 8-byte minimum boundary across ASCII and multibyte inputs', () => {
    expect(byteValidator(new FormControl('abcdefg'))).toEqual({
      passwordMinBytes: { requiredBytes: 8, actualBytes: 7 },
    });
    expect(byteValidator(new FormControl('abcdefgh'))).toBeNull();

    // 3 two-byte chars = 6 bytes (too short); 4 two-byte chars = 8 bytes (valid)
    expect(byteValidator(new FormControl('ééé'))).toEqual({
      passwordMinBytes: { requiredBytes: 8, actualBytes: 6 },
    });
    expect(byteValidator(new FormControl('éééé'))).toBeNull();

    // 1 four-byte emoji = 4 bytes (too short); 2 four-byte emojis = 8 bytes (valid)
    expect(byteValidator(new FormControl('😀'))).toEqual({
      passwordMinBytes: { requiredBytes: 8, actualBytes: 4 },
    });
    expect(byteValidator(new FormControl('😀😀'))).toBeNull();
  });

  it('enforces the exact 72-byte maximum bcrypt boundary across ASCII and multibyte inputs', () => {
    expect(byteValidator(new FormControl('a'.repeat(72)))).toBeNull();
    expect(byteValidator(new FormControl('a'.repeat(73)))).toEqual({
      passwordMaxBytes: { maxBytes: 72, actualBytes: 73 },
    });

    // 18 emojis * 4 bytes = 72 bytes (valid); 19 emojis * 4 bytes = 76 bytes (invalid)
    expect(byteValidator(new FormControl('😀'.repeat(18)))).toBeNull();
    expect(byteValidator(new FormControl('😀'.repeat(19)))).toEqual({
      passwordMaxBytes: { maxBytes: 72, actualBytes: 76 },
    });
  });

  it('validates password confirmation matching on form groups', () => {
    const group = new FormGroup(
      {
        new_password: new FormControl('StrongPass123!'),
        confirm_new_password: new FormControl('DifferentPass123!'),
      },
      { validators: [passwordsMatchValidator()] },
    );

    expect(group.errors).toEqual({ passwordMismatch: true });

    group.controls.confirm_new_password.setValue('StrongPass123!');
    expect(group.errors).toBeNull();
  });
});
