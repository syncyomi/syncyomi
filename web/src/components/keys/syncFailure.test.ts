import { describe, expect, it } from "vitest";
import { explainFailure, suggestedUploadLimitMB } from "./syncFailure";

describe("explainFailure", () => {
  it.each([
    '{"message":"request body too large"}',
    "HTTP 413",
    "<html><head><title>413 Request Entity Too Large</title></head></html>",
    "Payload Too Large",
  ])("recognises an upload over the limit in %j", (message) => {
    expect(explainFailure(message, "Kindle").kind).toBe("too-large");
  });

  it("explains an upload over the limit in plain words and reassures nothing was lost", () => {
    const explanation = explainFailure('{"message":"request body too large"}', "Kindle");

    expect(explanation.title).toBe("Kindle's library is too big for this server's upload limit");
    expect(explanation.summary).toBe("the upload was bigger than this server accepts");
    expect(explanation.detail).toBe("The server turned the upload away because it is larger than syncMaxBodySizeMB allows.");
    expect(explanation.lossNote).toBe(true);
    expect(explanation.note).toBe("Behind a reverse proxy? It has its own upload limit that needs raising too.");
  });

  it("suggests no value when the message does not say how big the upload was", () => {
    const explanation = explainFailure("request body too large", "Kindle");

    expect(explanation.fix).toEqual({
      text: "Raise syncMaxBodySizeMB in config.toml above the size of this library's backup (the default is 64), restart the server, then sync again on Kindle.",
    });
  });

  it("suggests a limit above the size the message reports", () => {
    const explanation = explainFailure("Upload of 81 MB is over the 64 MB limit (413)", "Kindle");

    expect(explanation.detail).toBe("It tried to send 81 MB, and the server turned it away because that is more than syncMaxBodySizeMB allows.");
    expect(explanation.fix).toEqual({
      text: "Raise the limit in config.toml, restart the server, then sync again on Kindle.",
      code: "syncMaxBodySizeMB = 128",
    });
  });

  it("reads a size given in bytes", () => {
    expect(explainFailure("413: 85000000 bytes", "Kindle").fix?.code).toBe("syncMaxBodySizeMB = 128");
  });

  it("names the device generically when the server does not know it", () => {
    const explanation = explainFailure("request body too large", "");

    expect(explanation.title).toBe("The device's library is too big for this server's upload limit");
    expect(explanation.fix?.text).toContain("then sync again on the device.");
  });

  it("explains an upload the server could not read as a backup", () => {
    const explanation = explainFailure('{"message":"body is not a valid backup"}', "Pixel 9");

    expect(explanation).toMatchObject({
      kind: "unreadable-backup",
      title: "The server could not read the upload from Pixel 9",
      summary: "the server could not read the upload",
      fix: { text: "Update the app on Pixel 9, then sync again." },
      lossNote: true,
    });
  });

  it.each([
    "missing or invalid X-Device-ID",
    "invalid X-Sync-Cursor",
    "invalid X-Sync-Deleted-Categories",
    "invalid X-Sync-Part",
    "X-Sync-Part requires X-Sync-Full: true",
    "a manga in the body is outside the part declared in X-Sync-Part",
    'invalid client-defined item: kind "sy.thing": the key is empty',
  ])("explains a request the server refuses: %s", (message) => {
    const explanation = explainFailure(message, "Pixel 9");

    expect(explanation.kind).toBe("rejected-request");
    expect(explanation.title).toBe("Pixel 9 sent a request this server does not accept");
    expect(explanation.detail).toBe(`The server answered: ${message}`);
    expect(explanation.fix?.text).toBe("Update the app on Pixel 9 and this server, then sync again.");
    expect(explanation.lossNote).toBe(true);
  });

  it.each(["gzip: invalid header", "unexpected EOF", "flate: corrupt input before offset 5"])(
    "explains an upload that arrived damaged: %s",
    (message) => {
      const explanation = explainFailure(message, "Pixel 9");

      expect(explanation.kind).toBe("damaged-upload");
      expect(explanation.title).toBe("The upload from Pixel 9 arrived incomplete");
      expect(explanation.lossNote).toBe(true);
    },
  );

  it("does not promise nothing was lost when the server itself failed", () => {
    const explanation = explainFailure("HTTP 500 Internal Server Error", "Pixel 9");

    expect(explanation.kind).toBe("server-error");
    expect(explanation.title).toBe("The server ran into an error during the sync from Pixel 9");
    expect(explanation.lossNote).toBe(false);
  });

  it("shows any other message as the app sent it, without a fix or a promise", () => {
    const explanation = explainFailure("Could not reach the host", "Pixel 9");

    expect(explanation).toEqual({
      kind: "unknown",
      title: "Pixel 9's last sync failed",
      summary: 'the app reported "Could not reach the host"',
      detail: "The app reported: Could not reach the host",
      lossNote: false,
    });
  });

  it("says the app gave no reason when the message is empty", () => {
    const explanation = explainFailure("  ", "Pixel 9");

    expect(explanation.summary).toBe("the app did not say why");
    expect(explanation.detail).toBe("The app did not say why.");
  });
});

describe("suggestedUploadLimitMB", () => {
  it.each([
    [81, 128],
    [64, 128],
    [0.4, 1],
    [1, 2],
    [700, 1024],
  ])("suggests a power of two above %d MB: %d", (size, limit) => {
    expect(suggestedUploadLimitMB(size)).toBe(limit);
  });
});
