# HTTP API

Base path: `/api`. The machine-readable version of this document is [`OpenAPI.yaml`](../OpenAPI.yaml).

## Authentication

| Method | Used by | How |
|---|---|---|
| API key | sync clients | `X-API-Token: <key>` header (also accepted as `?apikey=<key>`) |
| Session | web UI | `user_session` cookie set by `POST /auth/login` |

The sync client endpoints (`/sync/content`, `/sync/event`, `/sync/v2/*`) need an API key; a session alone gets `401`, because a sync is always filed under a key. The web UI's endpoints, `/sync/admin/*` included, accept the session only: an API key must not be able to inspect another key's data.

## Sync v2 (clients)

See [sync-protocol-v2.md](sync-protocol-v2.md) for the protocol.

| Endpoint | Purpose |
|---|---|
| `GET /sync/v2/capabilities` | `200 {"version":2,"merge":…,"deletions":…,"snapshot":…,"features":["parts","items","known-fields","tracker-unlinks","keeps-unstated-lists"],"fullSync":{"parts":n},"knownFields":{"kinds":["manga","chapter","history"]}}`; `n` is the suggested part count for the key (stored chapters of the key, tombstones included, / 10000, rounded up); `items` means the server merges [client-defined items](sync-protocol-v2.md#client-defined-items) (`Backup.items`); `known-fields` means it honours [`X-Sync-Known-Fields`](sync-protocol-v2.md#fields-a-client-does-not-model) for the kinds in `knownFields.kinds`, and a client sends no other kind; `tracker-unlinks` means it honours [`X-Sync-Known-Trackers`](sync-protocol-v2.md#trackers-a-client-does-not-know): a tracker an upload leaves out is kept, and an unlink is a deletion of kind `tracking`; `keeps-unstated-lists` means a manga uploaded without categories or without tracking keeps the stored ones unless the client lists field 17 or 18 (with `X-Sync-Known-Trackers` the tracking is always kept), see [Lists an upload does not state](sync-protocol-v2.md#lists-an-upload-does-not-state); old servers answer `404`, servers without parts omit `features` and `fullSync` |
| `POST /sync/v2/merge` | merge the uploaded backup, receive what the client lacks (`X-Device-ID` required; `X-Device-Name`, `X-App-Name` and `X-App-Version` optional, see [Device headers](#device-headers); `X-Sync-Cursor`, `X-Sync-Full`, `X-Sync-Part`, `X-Sync-Deleted-Categories`, `X-Sync-Known-Fields`, `X-Sync-Known-Trackers`; responds with `X-Sync-Cursor`, `X-Sync-Changed`, `X-Sync-Full-Requested`, and `X-Sync-Part` when it answered in part mode) |
| `POST /sync/v2/deletions` | tombstone deletions of any of the eleven built-in item kinds (`tracking` is a [tracker unlink](sync-protocol-v2.md#unlinking), keyed `<manga key>` + `0x1f` + `<tracker id>`) or a client-defined kind (`{"items":[{"kind":…,"key":…,"at":…}]}` plus the legacy `deletedChapters`/`deletedCategories` shapes); responds `{"acknowledged":n,"applied":m}`. Idempotent; an entry the server cannot apply (a kind that is neither built-in nor a valid client-defined name, an empty, NUL-containing or oversized key — over 4096 bytes, or 1024 for a client-defined kind — or one a newer stored copy supersedes) is acknowledged but not applied |
| `GET /sync/v2/snapshot` | the whole merged library; `304` when `X-Sync-Cursor` is current |

Errors: `500` on `/sync/v2/capabilities` when the chapters cannot be counted; `400` missing device id / invalid cursor / invalid `X-Sync-Part` or one without `X-Sync-Full: true` / invalid `X-Sync-Known-Fields` or `X-Sync-Known-Trackers` / a manga outside the declared part / body not a backup / an invalid client-defined item (the message names the problem), `401`, `413` body larger than `syncMaxBodySizeMB`, or a gzipped body inflating past four times it (`/sync/v2/merge`), `404` (snapshot, nothing stored). On `/sync/v2/deletions` a `400` only covers a body that is not JSON and a missing or invalid `X-Device-ID`; per-entry problems are acknowledged, not rejected.

## Sync v1 (clients, deprecated)

Still supported; every response carries `Deprecation: true`. The payload is now rendered from
the server's item store and uploads are merged rather than stored as-is.

### `GET /sync/content`

Download the payload stored for the key.

| Header | Direction | Meaning |
|---|---|---|
| `If-None-Match` | request | ETag from a previous response; answer is `304` if unchanged |
| `X-Device-ID`, `X-Device-Name`, `X-App-Name`, `X-App-Version` | request | optional; records the device in the web UI, see [Device headers](#device-headers) |
| `ETag` | response | opaque version tag, echo it back verbatim |
| `Content-Encoding: gzip` | response | when the request sent `Accept-Encoding: gzip` |

Responses: `200` payload (`application/octet-stream`), `304`, `401`, `404` nothing stored yet.

### `PUT /sync/content`

Replace the payload and get a new `ETag`.

| Header | Meaning |
|---|---|
| `If-Match` | last ETag the client saw; `412` if the stored ETag differs (another device wrote in between). Omit to overwrite unconditionally. |
| `Content-Encoding: gzip` | body is gzip-compressed |
| `X-Device-ID`, `X-Device-Name`, `X-App-Name`, `X-App-Version` | optional device identification, see [Device headers](#device-headers) |

Responses: `200` + `ETag`, `400` body is not a valid backup, `401`, `412`, `413` body larger than `syncMaxBodySizeMB`. A gzipped payload may inflate to at most four times `syncMaxBodySizeMB`; a larger one is stored and served back verbatim but never imported.

### `POST /sync/event`

Report sync progress; drives notifications and the status shown in the web UI.

```json
{ "event": "SYNC_SUCCESS", "device_id": "…", "device_name": "Pixel 8", "message": "" }
```

`event` is one of `SYNC_STARTED`, `SYNC_SUCCESS`, `SYNC_FAILED`, `SYNC_ERROR`, `SYNC_CANCELLED`. `device_id`/`device_name` are optional; the `X-Device-*` headers take precedence, and `X-App-Name`/`X-App-Version` are read from the headers only. Responses: `204`, `400`, `401`.

### Device headers

Every sync request (v1 and v2) and `POST /sync/event` may carry these headers. All are optional, and a client that sends none keeps working.

| Header | Meaning |
|---|---|
| `X-Device-ID` | stable identifier of the device (required by v2 merge and deletions) |
| `X-Device-Name` | the name the device reports about itself, for example `Pixel 8` |
| `X-App-Name` | the app the device runs, for example `TachiyomiSY` |
| `X-App-Version` | the version of that app, for example `1.12.0` |

`X-App-Name` and `X-App-Version` are untrusted input: the server trims them, drops control characters and cuts each to 64 characters. A non-empty value replaces the stored one; an empty or absent header leaves it as it was. The web UI shows them next to the device.

### ETag semantics

- Opaque string, currently `seq=<n>` (`uuid=<uuid4>` before 1.3). Do not parse or compare for ordering.
- Sent and echoed **unquoted**; the value is the whole header.
- A restore from history (see below) produces a new ETag, so devices holding the old one get `412` on their next `If-Match` upload and re-sync.

## Sync admin (web UI, session only)

| Endpoint | Returns |
|---|---|
| `GET /sync/admin/{apikey}/status` | last upload, last event/status/device/message, stored payload size, and `syncing`, the number of syncs in progress — `404` if nothing is known yet and no sync is in progress |
| `GET /sync/admin/{apikey}/devices` | devices seen for the key, newest first. Each has `id`, `device_id`, `device_name` (what the device reports), `display_name` (the name a user gave it, empty when unset), `app_name`, `app_version` (empty until the device sends them), `last_seen`, `last_event`, `last_status`, `last_message`, `protocol`, `cursor` and `created_at` |
| `PATCH /sync/admin/{apikey}/devices/{id}` | rename a device: `{"name":"Kitchen tablet"}`, `Content-Type: application/json`. The name is trimmed and at most 64 characters without control characters; an empty name clears it. Sync requests never change `display_name`, even when the device later reports another `device_name`. Returns the updated device (`200`), `400` malformed JSON / missing `name` / name too long or with control characters / non-numeric id, `401`, `404` no such device for the key, `413` body over 4 KiB |
| `DELETE /sync/admin/{apikey}/devices/{id}` | forget a device (`204`, `404` no such device for the key); `{id}` is the `id` of the list entry, not the `device_id` |
| `GET /sync/admin/{apikey}/history` | kept payload versions, newest first (`id`, `etag`, `size`, `created_at`) |
| `POST /sync/admin/{apikey}/history/{id}/restore` | rebuilds the item store from that version; returns `{"etag": "…"}`, `404` for an unknown id, `422` if the entry cannot be decoded |
| `GET /sync/admin/{apikey}/log?limit=&before=&filter=` | sync history: one entry per sync, newest first, as `{"entries":[…],"next_before":id\|null}`. `limit` is 1 to 100 (default 25), `before` an entry id for the next page, `filter` one of `all` (default), `changes` (any non-zero change count) or `failed` (`failed` and `error`). `400` for an unknown filter or a bad number, `404` for an unknown key |
| `GET /sync/admin/{apikey}/progress` | the syncs in progress, oldest first, as `{"syncs":[…]}`; an empty list when no device is syncing. `404` for an unknown key |

### Sync history

Each entry of the sync history has `id`, `device_id`, `device_name` (the name a user gave the device when set, else the name it reported at the time), `protocol`, `kind` (`full` or `delta`), `status` (`success`, `failed`, `error`, `cancelled` or `unreported`), `message` (the device's message for a failure, at most 500 characters), `started_at`, `finished_at`, `duration_ms`, `uploaded_items`, `sent_items`, `bytes_received` and `changes`:

```json
{ "manga_added": 2, "manga_changed": 0, "manga_removed": 0,
  "chapters_added": 0, "chapters_changed": 12, "chapters_removed": 0, "chapters_read": 12,
  "categories_added": 0, "categories_changed": 0, "categories_removed": 0, "categories_renamed": 0,
  "history_changed": 1, "other_changed": 0 }
```

`added` counts items that were new to the server or deleted before, `changed` items it already had, `removed` deletions it applied. `chapters_read` (unread on the server, read in the upload) and `categories_renamed` are subsets of the changed counts. `history_changed` and `other_changed` (settings, sources and client-defined kinds) count every write and deletion. An item the server's copy won is not counted. `sent_items` is what another device changed for a delta, and every item in the answers for a full sync.

An entry opens with the device's `SYNC_STARTED` event or its first v2 request (capabilities, merge, deletions or snapshot), whichever comes first, and collects every request of that device until it reports `SYNC_SUCCESS`, `SYNC_FAILED`, `SYNC_ERROR` or `SYNC_CANCELLED`. A device that goes quiet gets an `unreported` entry: after 30 minutes when it reported a start, after two minutes when it did not. A request that is still running is never quiet, however long the upload takes, and a sync still open when the server stops is closed the same way. A device that neither merged nor reported a start (a capabilities probe, for example) leaves no entry, and an event from a device the server has not seen sync with v2 is not recorded. A full sync in parts is one entry. The newest 200 entries per key are kept.

### Sync progress

Each sync in progress has `device_id`, `device_name` (the name a user gave the device when set, else the name it reported), `kind` (`full` or `delta`), `stage`, `parts`, `upload`, `bytes_received`, `uploaded_items`, `sent_items` and `started_at`:

```json
{ "device_id": "b7e1…", "device_name": "Galaxy Tab S9", "kind": "full", "stage": "receiving",
  "parts": { "done": 2, "total": 8 }, "upload": { "received": 27262976, "expected": 73400320 },
  "bytes_received": 41943040, "uploaded_items": 1200, "sent_items": 3,
  "started_at": "2026-12-07T14:25:00Z" }
```

`stage` is `receiving` while a merge request's body arrives, `merging` while the server applies it, `sending` while the answer goes back, and `waiting` between requests. When several parts are in flight at once it is the furthest of their stages. `parts` is `null` unless the sync uses `X-Sync-Part`; `done` counts the distinct parts answered so far. `upload` covers the merge requests in flight: `received` so far and `expected` from their `Content-Length`, `0` when a length is unknown. `bytes_received` counts only uploads the server has merged, the figure the sync history records when the sync ends.

Progress lives in memory only: it is lost when the server restarts, and a sync opens and closes as described for the sync history. A device that has been quiet for two minutes is left out until its next request. Syncs made with the v1 protocol are not listed. The route is cheap enough to poll every second.

The history is observation only. It is held in memory until the sync ends, nothing in the protocol reads it, and the server still keeps no state between requests or parts: losing an open entry (a restart) changes no sync result. Syncs with the deprecated v1 protocol are not recorded.

## Other endpoints

| Endpoint | Purpose |
|---|---|
| `POST /auth/login`, `POST /auth/logout`, `GET /auth/validate` | web UI session |
| `POST /auth/password` | change the web UI password: `{"current_password":…,"new_password":…,"revoke_passkeys":false}` (at least 8 characters, at most 1024 bytes; `revoke_passkeys: true` also removes every passkey), session only, `Content-Type: application/json`. `204` signs every other session out and keeps the caller's; `400` invalid new password, `401` no session, `403` wrong current password, `413` body over 4 KiB, `415` wrong content type, `429` blocked (see below), `503` too many password checks in progress |
| `POST /auth/login`, `POST /auth/password` rate limit | at most 5 attempts per client address per 15 minutes (a success resets the count; IPv6 addresses count per /64). Beyond that: `429` with `Retry-After` (seconds), even for correct credentials. `POST /auth/login` also answers `413` for bodies over 4 KiB and `503` when too many password checks are running |
| `GET /auth/capabilities` | public; `{"passkeys": true}` when `webauthnOrigin` is set |
| `POST /auth/passkey/login/begin`, `POST /auth/passkey/login/finish` | sign in with a passkey (WebAuthn assertion; single-use `passkey_ceremony` cookie, 5 minutes). A failed assertion counts towards the same per-address limit as password logins. `login/finish` answers `200 {"username":…}` and sets the session cookie. `404` while passkeys are off |
| `GET /auth/passkeys`, `POST /auth/passkeys/register/begin`, `POST /auth/passkeys/register/finish`, `DELETE /auth/passkeys/{id}` | manage passkeys (session only). `register/begin` takes `{"name":…,"current_password":…}` and counts wrong passwords towards the limit; at most 10 passkeys (`409`) |
| `GET /auth/onboard`, `POST /auth/onboard` | first-run admin user creation; the password follows the same rules (`400` otherwise) |
| `GET /keys`, `POST /keys`, `DELETE /keys/{apikey}` | API key management (deleting a key revokes it at once and removes everything stored under it; on SQLite the stored data is cleared in the background) |
| `GET /config`, `PATCH /config` | server configuration (session only). `GET` also returns `network_addresses`: up to three private IPv4 addresses of this computer that a phone on the same network could use, most likely first; always an array, empty inside a container or when none are found; `database_type`, `sqlite` or `postgres`; and `public_url`: the `publicUrl` setting notifications link back to, an empty string when it is not set. None of them can be changed through `PATCH` |
| `GET /notification`, `POST /notification`, `POST /notification/test`, `PUT /notification/{id}`, `DELETE /notification/{id}` | notification targets; type `WEBHOOK` posts JSON to `webhook` and sends `token` as a bearer token when set, and a rejected URL answers `500 {"message": …}`. Each target has `quiet_routine` (boolean, off when left out): started, completed and cancelled syncs then arrive without sound. `POST /notification/test` sends two samples, a completed and a failed sync. What each service receives and the webhook schema are in [Operations](operations.md#notifications) |
| `GET /logs/files`, `GET /logs/files/{file}` | log files |
| `GET /updates/latest`, `GET /updates/check` | release check |
| `GET /changelog` | release notes for every released version, newest first, with the running version (`{"current_version":…,"releases":[…]}`); session only |
| `GET /events?stream=logs` | server-sent log stream |
| `GET /healthz/liveness`, `GET /healthz/readiness` | health (unauthenticated) |
