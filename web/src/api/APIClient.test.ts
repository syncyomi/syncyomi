import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";

// The 401 path pushes to the Login route; a stub keeps the real router (and its
// route table / history) out of the unit test. vi.hoisted lets the mock factory
// (which is hoisted above imports) reference pushMock safely.
const { pushMock } = vi.hoisted(() => ({ pushMock: vi.fn() }));
vi.mock("@/router", () => ({
  default: {
    push: pushMock,
    currentRoute: { value: { path: "/" } },
  },
}));

import { APIClient, HttpClient } from "./APIClient";
import { useAuthStore } from "@/store/auth/authStore";

const mockResponse = (init: {
  ok: boolean;
  status: number;
  json?: unknown;
  text?: string;
}) =>
  ({
    ok: init.ok,
    status: init.status,
    json: async () => init.json,
    text: async () => init.text ?? "",
  }) as Response;

describe("HttpClient", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.stubGlobal("window", {
      APP: { baseUrl: "/" },
      fetch: vi.fn(),
    });
    pushMock.mockReset();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("resolves parsed JSON on a 200", async () => {
    window.fetch = vi.fn().mockResolvedValue(
      mockResponse({ ok: true, status: 200, json: { hello: "world" } })
    );

    await expect(HttpClient("api/thing", "GET")).resolves.toEqual({
      hello: "world",
    });
  });

  it("resolves the raw response on a 204 without parsing", async () => {
    const res = mockResponse({ ok: true, status: 204 });
    window.fetch = vi.fn().mockResolvedValue(res);

    await expect(HttpClient("api/thing", "POST")).resolves.toBe(res);
  });

  it("logs out and redirects on a 401", async () => {
    window.fetch = vi.fn().mockResolvedValue(
      mockResponse({ ok: false, status: 401 })
    );
    const store = useAuthStore();
    store.login("alice");

    await expect(HttpClient("api/thing", "GET")).rejects.toThrow(
      "Unauthorized"
    );
    expect(store.isAuthenticated).toBe(false);
    expect(pushMock).toHaveBeenCalledWith({ name: "Login" });
  });

  it("rejects with the status on a non-ok, non-401 response", async () => {
    window.fetch = vi.fn().mockResolvedValue(
      mockResponse({ ok: false, status: 429, text: "slow down" })
    );

    await expect(HttpClient("api/thing", "GET")).rejects.toMatchObject({
      message: "slow down",
      status: 429,
    });
  });

  it("rejects with the body text on a non-ok, non-401 response", async () => {
    window.fetch = vi.fn().mockResolvedValue(
      mockResponse({ ok: false, status: 500, text: "boom" })
    );

    await expect(HttpClient("api/thing", "GET")).rejects.toThrow("boom");
  });
});

describe("APIClient.auth.changePassword", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.stubGlobal("window", {
      APP: { baseUrl: "/" },
      fetch: vi.fn(),
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("posts both passwords as JSON to the password endpoint", async () => {
    window.fetch = vi
      .fn()
      .mockResolvedValue(mockResponse({ ok: true, status: 204 }));

    await APIClient.auth.changePassword("old-password", "new-password-1", true);

    expect(window.fetch).toHaveBeenCalledWith(
      "/api/auth/password",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          current_password: "old-password",
          new_password: "new-password-1",
          revoke_passkeys: true,
        }),
      })
    );
  });

  it("surfaces the server's reason when the current password is wrong", async () => {
    window.fetch = vi.fn().mockResolvedValue(
      mockResponse({ ok: false, status: 403, text: "Current password is incorrect" })
    );

    await expect(
      APIClient.auth.changePassword("wrong", "new-password-1", false)
    ).rejects.toThrow("Current password is incorrect");
  });
});

describe("APIClient.sync", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.stubGlobal("window", {
      APP: { baseUrl: "/" },
      fetch: vi.fn(),
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("sends the etag of the payload being replaced when restoring history", async () => {
    window.fetch = vi
      .fn()
      .mockResolvedValue(
        mockResponse({ ok: true, status: 200, json: { etag: "uuid=restored" } })
      );

    await expect(APIClient.sync.restore("key1", 7, "seq=12")).resolves.toEqual({
      etag: "uuid=restored",
    });

    expect(window.fetch).toHaveBeenCalledWith(
      "/api/sync/admin/key1/history/7/restore",
      expect.objectContaining({
        method: "POST",
        headers: { "If-Match": "seq=12" },
      })
    );
  });

  it("binds a device delete to the device_id as well as the row id", async () => {
    window.fetch = vi
      .fn()
      .mockResolvedValue(mockResponse({ ok: true, status: 204 }));

    await APIClient.sync.deleteDevice("key1", 1, "dev a/b");

    expect(window.fetch).toHaveBeenCalledWith(
      "/api/sync/admin/key1/devices/1?device_id=dev%20a%2Fb",
      expect.objectContaining({ method: "DELETE" })
    );
  });
});
