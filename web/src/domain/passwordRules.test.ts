import { describe, expect, it } from "vitest";
import { NEW_PASSWORD_ATTRS, confirmationProblem, newPasswordProblem, strengthAdvice } from "./passwordRules";

describe("newPasswordProblem", () => {
  it("asks for a password when empty", () => {
    expect(newPasswordProblem("")).toBe("Enter a new password.");
  });

  it("needs 8 characters, counted as characters not UTF-16 units", () => {
    expect(newPasswordProblem("1234567")).toBe("Use at least 8 characters.");
    expect(newPasswordProblem("😀😀😀😀")).toBe("Use at least 8 characters.");
    expect(newPasswordProblem("12345678")).toBeNull();
  });

  it("allows at most 1024 bytes", () => {
    expect(newPasswordProblem("a".repeat(1025))).toBe("Use at most 1024 bytes.");
  });

  it("must differ from the current password when one is given", () => {
    expect(newPasswordProblem("same-password", "same-password")).toBe(
      "Choose a password different from the current password.",
    );
  });
});

describe("confirmationProblem", () => {
  it("asks to repeat the password and checks it matches", () => {
    expect(confirmationProblem("", "next-pass-1")).toBe("Repeat the new password.");
    expect(confirmationProblem("next-pass-x", "next-pass-1")).toBe("Passwords must match.");
    expect(confirmationProblem("next-pass-1", "next-pass-1")).toBeNull();
  });
});

describe("strengthAdvice", () => {
  it.each([
    ["Too short", "Too short. Use at least 8 characters."],
    ["Weak", "Weak. Use more varied characters."],
    ["Fair", "Fair. A longer password would be stronger."],
    ["Good", "Good. A few more characters would make it strong."],
    ["Strong", "Strong."],
  ] as const)("explains a %s password", (label, advice) => {
    expect(strengthAdvice(label)).toBe(advice);
  });
});

describe("NEW_PASSWORD_ATTRS", () => {
  it("states the minimum length the server enforces", () => {
    expect(NEW_PASSWORD_ATTRS.minlength).toBe(8);
    expect(newPasswordProblem("a".repeat(NEW_PASSWORD_ATTRS.minlength))).toBeNull();
    expect(newPasswordProblem("a".repeat(NEW_PASSWORD_ATTRS.minlength - 1))).not.toBeNull();
  });

  it("limits generated passwords to a length every character width fits under the byte limit", () => {
    expect(NEW_PASSWORD_ATTRS.passwordrules).toBe("minlength: 8; maxlength: 128;");
    expect(newPasswordProblem("😀".repeat(128))).toBeNull();
  });
});
