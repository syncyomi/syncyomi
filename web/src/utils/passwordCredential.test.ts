import { afterEach, describe, expect, it, vi } from "vitest";
import { installFakeCredentialStore as installBrowser } from "@/test/fakeCredentialStore";
import { savePasswordToBrowser } from "./passwordCredential";

describe("savePasswordToBrowser", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("hands the username and password to the browser's credential store", async () => {
    const { store, created } = installBrowser();

    await savePasswordToBrowser("admin", "correct horse");

    expect(store).toHaveBeenCalledTimes(1);
    expect(store).toHaveBeenCalledWith(created[0]);
    expect(created[0]).toMatchObject({ id: "admin", password: "correct horse", name: "admin" });
  });

  it("keeps the username exactly as given", async () => {
    const { created } = installBrowser();

    await savePasswordToBrowser("Ad Min", "correct horse");

    expect(created[0]).toMatchObject({ id: "Ad Min", name: "Ad Min" });
  });

  it("does nothing when the browser has no PasswordCredential", async () => {
    const { store } = installBrowser();
    vi.stubGlobal("PasswordCredential", undefined);

    await expect(savePasswordToBrowser("admin", "correct horse")).resolves.toBeUndefined();

    expect(store).not.toHaveBeenCalled();
  });

  it("does nothing when the credential store is missing", async () => {
    installBrowser();
    vi.stubGlobal("navigator", { credentials: {} });

    await expect(savePasswordToBrowser("admin", "correct horse")).resolves.toBeUndefined();
  });

  it("does nothing when the browser has no credential container", async () => {
    installBrowser();
    vi.stubGlobal("navigator", {});

    await expect(savePasswordToBrowser("admin", "correct horse")).resolves.toBeUndefined();
  });

  it("does nothing outside a secure context", async () => {
    const { store, created } = installBrowser({ secure: false });

    await savePasswordToBrowser("admin", "correct horse");

    expect(store).not.toHaveBeenCalled();
    expect(created).toHaveLength(0);
  });

  it("ignores a rejected store, such as a dismissed prompt", async () => {
    installBrowser({ store: () => Promise.reject(new DOMException("refused", "NotAllowedError")) });

    await expect(savePasswordToBrowser("admin", "correct horse")).resolves.toBeUndefined();
  });

  it("ignores a store that throws at once", async () => {
    installBrowser({
      store: () => {
        throw new TypeError("not allowed here");
      },
    });

    await expect(savePasswordToBrowser("admin", "correct horse")).resolves.toBeUndefined();
  });

  it("ignores a constructor that refuses the values", async () => {
    installBrowser();
    vi.stubGlobal(
      "PasswordCredential",
      class {
        constructor() {
          throw new TypeError("bad credential");
        }
      },
    );

    await expect(savePasswordToBrowser("admin", "correct horse")).resolves.toBeUndefined();
  });

  it("never logs the password", async () => {
    installBrowser({ store: () => Promise.reject(new Error("boom")) });
    const sinks = (["log", "info", "warn", "error", "debug"] as const).map((level) =>
      vi.spyOn(console, level).mockImplementation(() => {}),
    );

    await savePasswordToBrowser("admin", "correct horse");

    for (const sink of sinks) expect(JSON.stringify(sink.mock.calls)).not.toContain("correct horse");
  });
});
