interface PasswordCredentialInit {
  readonly id: string;
  readonly password: string;
  readonly name: string;
}

type PasswordCredentialConstructor = new (init: PasswordCredentialInit) => Credential;

declare global {
  interface Window {
    /** Only Chromium browsers define it, and the DOM typings omit it. */
    PasswordCredential?: PasswordCredentialConstructor;
  }
}

export async function savePasswordToBrowser(username: string, password: string): Promise<void> {
  const Constructor = window.PasswordCredential;
  if (!Constructor || !window.isSecureContext || typeof navigator.credentials?.store !== "function") {
    return;
  }
  try {
    await navigator.credentials.store(new Constructor({ id: username, password, name: username }));
  } catch {
    return;
  }
}
