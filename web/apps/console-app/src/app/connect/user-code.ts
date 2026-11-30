/**
 * User-code alphabet from `wb/api/console/console.go` and `backend/const4console/const4console.go`:
 * 20 uppercase consonants with no vowels (A, E, I, O, U, Y) and no digits/look-alikes.
 */
export const USER_CODE_ALPHABET = 'BCDFGHJKLMNPQRSTVWXZ';
export const USER_CODE_LENGTH = 8;
export const USER_CODE_PATTERN =
  /^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$/;

const ALPHABET_SET = new Set(USER_CODE_ALPHABET.split(''));

export interface UserCodeValidationSuccess {
  readonly valid: true;
  readonly normalized: string;
}

export interface UserCodeValidationFailure {
  readonly valid: false;
  readonly reason: 'empty' | 'incomplete' | 'invalid_chars';
  readonly invalidChars?: readonly string[];
  readonly message: string;
}

export type UserCodeValidationResult =
  | UserCodeValidationSuccess
  | UserCodeValidationFailure;

/**
 * Auto-formats user input into `XXXX-XXXX` (uppercased, hyphens and whitespace
 * normalized, capped at 8 characters before inserting the hyphen).
 * Keeps invalid characters visible so validation can tell the user which
 * characters are not in the alphabet.
 */
export function formatUserCodeInput(raw: string): string {
  const compact = raw.toUpperCase().replace(/[\s-]+/g, '').slice(0, USER_CODE_LENGTH);
  if (compact.length <= 4) {
    return compact;
  }
  return `${compact.slice(0, 4)}-${compact.slice(4)}`;
}

/**
 * Validates a user code against `USER_CODE_ALPHABET` and `USER_CODE_LENGTH`.
 */
export function validateUserCode(raw: string): UserCodeValidationResult {
  const compact = raw.toUpperCase().replace(/[\s-]+/g, '');
  if (compact.length === 0) {
    return {
      valid: false,
      reason: 'empty',
      message: 'Enter the 8-character code shown in your terminal.',
    };
  }

  const invalidChars: string[] = [];
  for (const ch of compact) {
    if (!ALPHABET_SET.has(ch) && !invalidChars.includes(ch)) {
      invalidChars.push(ch);
    }
  }
  if (invalidChars.length > 0) {
    return {
      valid: false,
      reason: 'invalid_chars',
      invalidChars,
      message: `Invalid character${invalidChars.length === 1 ? '' : 's'}: ${invalidChars.join(', ')}. Codes use only ${USER_CODE_ALPHABET.split('').join(' ')} (no vowels or digits).`,
    };
  }

  if (compact.length !== USER_CODE_LENGTH) {
    return {
      valid: false,
      reason: 'incomplete',
      message: 'Enter all 8 characters (XXXX-XXXX).',
    };
  }

  const normalized = `${compact.slice(0, 4)}-${compact.slice(4)}`;
  return { valid: true, normalized };
}

/**
 * Normalizes a raw user code to canonical `XXXX-XXXX` form, or returns `null`
 * when it does not match the alphabet or length.
 */
export function normalizeUserCode(raw: string | null | undefined): string | null {
  if (!raw) return null;
  const result = validateUserCode(raw);
  return result.valid ? result.normalized : null;
}
