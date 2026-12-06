import { describe, expect, it } from "vitest";
import { explainFailure } from "./syncFailure";
import sharedCases from "../../../../internal/notification/testdata/failure_causes.json";

const TOO_LARGE = "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.";
const PARTS_TOO_LARGE =
  "A part of the library is still larger than the server's limit at 1024 parts. Raise syncMaxBodySizeMB on the server.";
const REDIRECT =
  "The sync server address redirects elsewhere. Enter the final address of the server in the sync settings.";
const INVALID_HEADER =
  "The sync API key or the device name has a character that cannot be sent. Enter the API key again.";
const LOGIN_HINT = "A login page, access proxy or firewall rule in front of SyncYomi can cause this.";
const NGINX_502 =
  "Failed to sync: 502 <html>\r\n<head><title>502 Bad Gateway</title></head>\r\n<body>\r\n<center><h1>502 Bad Gateway</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n";

describe("explainFailure", () => {
  it.each(sharedCases)("agrees with the server's notifications on $name", ({ detail, kind }) => {
    expect(explainFailure(detail, "Pixel 9").kind).toBe(kind);
  });

  describe("an upload over the size limit", () => {
    it.each([TOO_LARGE, PARTS_TOO_LARGE, "Server answered 413"])("is recognised in %j", (message) => {
      expect(explainFailure(message, "Kindle").kind).toBe("too-large");
    });

    it("explains it in plain words and names the setting only in the fix", () => {
      const explanation = explainFailure(TOO_LARGE, "Kindle");

      expect(explanation.title).toBe("Kindle's library is over the upload size limit");
      expect(explanation.summary).toBe("the upload was over the size limit");
      expect(explanation.detail).toBe("The server rejected an upload over its size limit.");
      expect(explanation.detail).not.toContain("syncMaxBodySizeMB");
      expect(explanation.fix).toEqual({
        text: "Raise this setting in config.toml (default 64), restart the server, then sync again on Kindle.",
        code: "syncMaxBodySizeMB",
      });
      expect(explanation.note).toBe("Behind a reverse proxy? Raise its upload limit too.");
      expect(explanation.nothingLost).toBe(true);
    });

    it("says that splitting the library into parts was not enough", () => {
      expect(explainFailure(PARTS_TOO_LARGE, "Kindle").detail).toBe(
        "Even split into 1,024 parts, one part is over the limit.",
      );
    });

    it("suggests no number, since the size never reaches the server's record", () => {
      expect(JSON.stringify(explainFailure(TOO_LARGE, "Kindle"))).not.toMatch(/= \d|\d+ MB/);
    });

    it("names the device generically when the server does not know it", () => {
      const explanation = explainFailure(TOO_LARGE, "");

      expect(explanation.title).toBe("The device's library is over the upload size limit");
      expect(explanation.fix?.text).toContain("then sync again on the device.");
    });
  });

  describe("an upload that arrived damaged", () => {
    it.each([
      'Failed to sync: 400 {"message":"gzip: invalid header"}\n',
      'Failed to sync: 400 {"message":"unexpected EOF"}\n',
      "flate: corrupt input before offset 413",
    ])("is recognised before any status code in %j", (message) => {
      const explanation = explainFailure(message, "Pixel 9");

      expect(explanation.kind).toBe("damaged-upload");
      expect(explanation.title).toBe("The upload from Pixel 9 arrived incomplete");
      expect(explanation.nothingLost).toBe(true);
    });
  });

  it("explains an upload the server could not read as a backup", () => {
    const explanation = explainFailure('Failed to sync: 400 {"message":"body is not a valid backup"}\n', "Pixel 9");

    expect(explanation).toMatchObject({
      kind: "unreadable-backup",
      title: "The server could not read the upload from Pixel 9",
      summary: "the server could not read the upload",
      fix: { text: "Update the app on Pixel 9, then sync again." },
      nothingLost: true,
    });
  });

  it.each([
    ['Failed to sync: 400 {"message":"missing or invalid X-Device-ID"}\n', "missing or invalid X-Device-ID"],
    ['Failed to sync: 400 {"message":"X-Sync-Part requires X-Sync-Full: true"}\n', "X-Sync-Part requires X-Sync-Full: true"],
  ])("shows the server's own words for a refused request in %j", (message, answer) => {
    const explanation = explainFailure(message, "Pixel 9");

    expect(explanation.kind).toBe("rejected-request");
    expect(explanation.title).toBe("Pixel 9 sent a request this server does not accept");
    expect(explanation.detail).toBe(`The server answered: ${answer}`);
    expect(explanation.nothingLost).toBe(true);
  });

  it.each(["Failed to sync: 401 Unauthorized", "Failed to sync: 403 Forbidden", "Failed to sync: 404 Not Found"])(
    "points at a login, access proxy or path rule in front of the server for %j",
    (message) => {
      const explanation = explainFailure(message, "Pixel 9");

      expect(explanation.kind).toBe("blocked");
      expect(explanation.title).toBe("Something in front of SyncYomi blocked the sync from Pixel 9");
      expect(explanation.detail).toContain(LOGIN_HINT);
      expect(explanation.fix?.text).not.toContain("Update the app");
      expect(explanation.nothingLost).toBe(true);
    },
  );

  it.each([
    NGINX_502,
    "Failed to sync: 503 ",
    "Failed to sync: 504 ",
    "Server answered 502",
    "Failed to sync: 520 ",
    "Failed to sync: 521 ",
    "Failed to sync: 522 ",
    "Failed to sync: 523 ",
    "Failed to sync: 524 ",
  ])(
    "blames the reverse proxy for a gateway error in %j",
    (message) => {
      const explanation = explainFailure(message, "Pixel 9");

      expect(explanation.kind).toBe("gateway");
      expect(explanation.title).toBe("The reverse proxy could not reach SyncYomi");
      expect(explanation.detail).not.toContain("<");
      expect(explanation.nothingLost).toBe(false);
    },
  );

  it("says a large first sync can outlast the proxy's time limit on a 524", () => {
    expect(explainFailure("Failed to sync: 524 ", "Pixel 9").detail).toContain(
      "A large first sync can take longer than the proxy's time limit.",
    );
    expect(explainFailure("Failed to sync: 502 ", "Pixel 9").detail).not.toContain("time limit");
  });

  it("does not promise nothing was lost when the server itself failed", () => {
    const explanation = explainFailure("Failed to sync: 500 ", "Pixel 9");

    expect(explanation.kind).toBe("server-error");
    expect(explanation.title).toBe("The server hit an error during the sync from Pixel 9");
    expect(explanation.nothingLost).toBe(false);
  });

  it.each(["OutOfMemoryError", "Not enough memory to sync this library"])(
    "explains a device that ran out of memory from %j",
    (message) => {
      const explanation = explainFailure(message, "Kindle");

      expect(explanation).toMatchObject({
        kind: "out-of-memory",
        title: "Kindle ran out of memory preparing the library",
        detail: "There was not enough free memory to prepare the upload.",
        fix: {
          text: "Close other apps on Kindle and sync again, or sync first from a device with more memory.",
        },
        nothingLost: false,
      });
      expect(JSON.stringify(explanation)).not.toContain("in parts");
    },
  );

  it("explains a failed capabilities check, pointing at a login in front of the server for 401 and 403", () => {
    const forbidden = explainFailure("Failed to probe server capabilities: 403", "Pixel 9");
    const missing = explainFailure("Failed to probe server capabilities: 404", "Pixel 9");

    expect(forbidden.kind).toBe("capabilities");
    expect(forbidden.title).toBe("Pixel 9 could not check what the server supports");
    expect(forbidden.detail).toBe(`The server address answered with status 403. ${LOGIN_HINT}`);
    expect(forbidden.nothingLost).toBe(true);
    expect(missing.detail).toBe(`The server address answered with status 404. ${LOGIN_HINT}`);
    expect(explainFailure("Failed to probe server capabilities: 400", "Pixel 9").detail).toBe(
      "The server address answered with status 400.",
    );
  });

  it("treats a gateway error on the capabilities check as a proxy problem", () => {
    expect(explainFailure("Failed to probe server capabilities: 502", "Pixel 9").kind).toBe("gateway");
  });

  it("says a failed push with the older sync method may only be a conflict", () => {
    const explanation = explainFailure("Failed to push sync data", "Old tablet");

    expect(explanation).toMatchObject({
      kind: "older-push",
      title: "Old tablet could not upload with the older sync method",
      detail: "This can be a clash with another device's upload, which clears on the next sync.",
      fix: { text: "Update the app on Old tablet to use the newer sync method." },
      nothingLost: false,
    });
  });

  it("explains a failed download with the older sync method, with the server's words", () => {
    const explanation = explainFailure('Failed to download sync data: {"message":"database is locked"}', "Old tablet");

    expect(explanation.kind).toBe("older-download");
    expect(explanation.title).toBe("Old tablet could not download the library with the older sync method");
    expect(explanation.detail).toBe("The server answered: database is locked");
    expect(explanation.nothingLost).toBe(true);
  });

  it("explains an address that redirects", () => {
    expect(explainFailure(REDIRECT, "Pixel 9")).toMatchObject({
      kind: "redirect",
      title: "The server address in the app on Pixel 9 redirects elsewhere",
      fix: { text: "Enter the final server address, often the https:// one, in the app's sync settings." },
      nothingLost: true,
    });
  });

  it("explains a key or device name that cannot be sent", () => {
    expect(explainFailure(INVALID_HEADER, "Pixel 9")).toMatchObject({
      kind: "invalid-header",
      title: "The API key or device name on Pixel 9 has a character that cannot be sent",
      fix: { text: "Enter the API key again in the app's sync settings, and check the device name." },
      nothingLost: true,
    });
  });

  it("shows any other message as the app sent it, without a fix or a promise", () => {
    const explanation = explainFailure("Missing X-Sync-Cursor", "Pixel 9");

    expect(explanation).toEqual({
      kind: "unknown",
      title: "Pixel 9's last sync failed",
      summary: 'the app reported "Missing X-Sync-Cursor"',
      detail: "The app reported: Missing X-Sync-Cursor",
      nothingLost: false,
    });
  });

  it("strips markup and shortens a long message so an error page never lands in a sentence", () => {
    const page = `<html><body><h1>Error</h1><p>${"x".repeat(400)}</p></body></html>`;

    const explanation = explainFailure(page, "Pixel 9");

    expect(explanation.detail).not.toContain("<");
    expect(explanation.detail.length).toBeLessThanOrEqual(150);
    expect(explanation.detail.endsWith("…")).toBe(true);
  });

  it("says the app gave no reason when the message is empty", () => {
    const explanation = explainFailure("  ", "Pixel 9");

    expect(explanation.summary).toBe("the app did not say why");
    expect(explanation.detail).toBe("The app did not say why.");
  });
});
