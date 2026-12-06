import { vi } from "vitest";

interface FakeCredential {
  readonly id: string;
  readonly password: string;
  readonly name: string;
}

interface FakeCredentialStoreOptions {
  readonly secure?: boolean;
  readonly store?: (credential: FakeCredential) => Promise<unknown>;
}

export const installFakeCredentialStore = (options: FakeCredentialStoreOptions = {}) => {
  const created: FakeCredential[] = [];
  class FakePasswordCredential implements FakeCredential {
    readonly id: string;
    readonly password: string;
    readonly name: string;
    readonly type = "password";
    constructor(data: FakeCredential) {
      this.id = data.id;
      this.password = data.password;
      this.name = data.name;
      created.push(this);
    }
  }
  const store = vi.fn(options.store ?? (() => Promise.resolve(undefined)));
  vi.stubGlobal("PasswordCredential", FakePasswordCredential);
  vi.stubGlobal("isSecureContext", options.secure ?? true);
  vi.stubGlobal("navigator", { credentials: { store } });
  return { store, created };
};
