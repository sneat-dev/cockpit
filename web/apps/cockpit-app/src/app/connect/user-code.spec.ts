import {
  USER_CODE_ALPHABET,
  USER_CODE_PATTERN,
  formatUserCodeInput,
  normalizeUserCode,
  validateUserCode,
} from './user-code';

describe('user-code formatting and validation', () => {
  it('auto-formats lowercase and unhyphenated input to XXXX-XXXX', () => {
    expect(formatUserCodeInput('bcdf')).toBe('BCDF');
    expect(formatUserCodeInput('bcdfg')).toBe('BCDF-G');
    expect(formatUserCodeInput('bcdfghjk')).toBe('BCDF-GHJK');
    expect(formatUserCodeInput('  bcdf - ghjk  ')).toBe('BCDF-GHJK');
  });

  it('caps formatted input at 8 characters plus hyphen', () => {
    expect(formatUserCodeInput('BCDFGHJKLMNP')).toBe('BCDF-GHJK');
  });

  it('accepts every character in the wb/api/cockpit alphabet', () => {
    expect(USER_CODE_ALPHABET).toBe('BCDFGHJKLMNPQRSTVWXZ');
    expect(validateUserCode('BCDF-GHJK')).toEqual({
      valid: true,
      normalized: 'BCDF-GHJK',
    });
    expect(validateUserCode('lmnpqrst')).toEqual({
      valid: true,
      normalized: 'LMNP-QRST',
    });
    expect(validateUserCode('VWXZ-BCDF')).toEqual({
      valid: true,
      normalized: 'VWXZ-BCDF',
    });
    expect(USER_CODE_PATTERN.test('VWXZ-BCDF')).toBe(true);
  });

  it('rejects vowels and look-alike digits', () => {
    for (const forbidden of ['A', 'E', 'I', 'O', 'U', 'Y', '0', '1', '2', '9']) {
      const code = `BCD${forbidden}-GHJK`;
      const result = validateUserCode(code);
      expect(result.valid).toBe(false);
      if (!result.valid) {
        expect(result.reason).toBe('invalid_chars');
        expect(result.invalidChars).toContain(forbidden);
      }
      expect(normalizeUserCode(code)).toBeNull();
    }
  });

  it('rejects empty and incomplete codes with specific reasons', () => {
    const empty = validateUserCode('   ');
    expect(empty.valid).toBe(false);
    if (!empty.valid) {
      expect(empty.reason).toBe('empty');
    }

    const short = validateUserCode('BCDF-GH');
    expect(short.valid).toBe(false);
    if (!short.valid) {
      expect(short.reason).toBe('incomplete');
    }

    const tooLong = validateUserCode('BCDF-GHJKL');
    expect(tooLong.valid).toBe(false);
    if (!tooLong.valid) {
      expect(tooLong.reason).toBe('incomplete');
    }
  });

  it('normalizes valid codes and returns null for invalid ones', () => {
    expect(normalizeUserCode('bcdfghjk')).toBe('BCDF-GHJK');
    expect(normalizeUserCode(' BCDF - GHJK ')).toBe('BCDF-GHJK');
    expect(normalizeUserCode('')).toBeNull();
    expect(normalizeUserCode(null)).toBeNull();
    expect(normalizeUserCode('ABCD-EFGH')).toBeNull();
  });
});
