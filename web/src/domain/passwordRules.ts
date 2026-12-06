import {
  MAX_PASSWORD_BYTES,
  MIN_PASSWORD_LENGTH,
  passwordBytes,
  passwordLength,
} from "@/domain/passwordPolicy";
import type { PasswordStrengthLabel } from "@/utils/passwordStrength";

export const LENGTH_HINT = `Use at least ${MIN_PASSWORD_LENGTH} characters.`;

const ADVICE = {
  "Too short": `Too short. ${LENGTH_HINT}`,
  Weak: "Weak. Use more varied characters.",
  Fair: "Fair. A longer password would be stronger.",
  Good: "Good. A few more characters would make it strong.",
  Strong: "Strong.",
} satisfies Record<PasswordStrengthLabel, string>;

export const newPasswordProblem = (value: string, current?: string): string | null => {
  if (!value) return "Enter a new password.";
  if (passwordLength(value) < MIN_PASSWORD_LENGTH) return LENGTH_HINT;
  if (passwordBytes(value) > MAX_PASSWORD_BYTES) return `Use at most ${MAX_PASSWORD_BYTES} bytes.`;
  if (current !== undefined && value === current) {
    return "Choose a password different from the current password.";
  }
  return null;
};

export const confirmationProblem = (value: string, next: string): string | null => {
  if (!value) return "Repeat the new password.";
  return value === next ? null : "Passwords must match.";
};

export const strengthAdvice = (label: PasswordStrengthLabel): string => ADVICE[label];
