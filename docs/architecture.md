# Architecture

## Components

```mermaid
flowchart LR
    subgraph clients [Clients]
        SY[TachiyomiSY / Komikku\nAndroid app]
        SUWA[Suwayomi-Server]
    end
    subgraph server [SyncYomi server]
        HTTP[HTTP API\ninternal/http]
        SVC[Services\ninternal/sync, internal/api, ...]
        DB[(SQLite or PostgreSQL\ninternal/database)]
        NOTIF[Notifications\nDiscord, Telegram, ntfy, Notifiarr, custom webhook]
        WEB[Web UI\nVue + shadcn-vue, embedded]
    end
    SY -- "X-API-Token" --> HTTP
    SUWA -- "X-API-Token" --> HTTP
    WEB -- "session cookie" --> HTTP
    HTTP --> SVC --> DB
    SVC --> NOTIF
```

- **Server** – a single Go binary (`main.go`) that serves the API and the embedded web UI. One process, one database.
- **Web UI** – Vue 3 SPA under `web/`, built with Vite and embedded into the binary via `web/build.go`. It only talks to the session-authenticated endpoints; it never touches sync payloads.
- **Clients** – TachiyomiSY, Komikku and Suwayomi-Server all implement the same client protocol. Suwayomi-Server is a *client* of SyncYomi (it syncs its own library), not an alternative server.
- **API key = user.** Every sync-related row is keyed by the API key; all devices that should share a library use the same key.

## Package map

| Package | Role |
|---|---|
| `internal/http` | chi router, handlers, auth middleware (`IsKeyAuthenticated` for the sync client endpoints, `IsSessionAuthenticated` for web-UI-only endpoints), per-address login rate limiter |
| `internal/sync` | sync service: content storage pass-through, device/status bookkeeping, sync-event notifications |
| `internal/api` | API key service with an in-process key cache used on every authenticated request |
| `internal/auth`, `internal/user` | web UI login / onboarding / password change and reset, session password stamp, argon2id password hashing (`pkg/argon2id`, RFC 9106 profile, old hashes upgraded at login) with a bounded number of concurrent hashes |
| `internal/passkey` | WebAuthn registration and sign-in (go-webauthn), single-use ceremony store; off until `webauthnOrigin` is set |
| `internal/cli` | the `reset-password` command (`main.go` dispatches to it before the server starts) |
| `internal/database` | repositories (raw SQL via squirrel) and schema migrations for both dialects |
| `internal/domain` | interfaces and models shared by the layers |
| `internal/notification` | notification senders |
| `internal/config` | TOML config loading (viper), defaults, hot reload |
| `web/` | the SPA |

## How a sync works (protocol v2)

The server keeps every library as merged items (manga, chapters, history, categories, settings and
the records clients define themselves) in `sync_item` and merges each upload item by item; clients
send what changed and receive what they lack. See [sync-protocol-v2.md](sync-protocol-v2.md) and [data-model.md](data-model.md).

| Package | Role |
|---|---|
| `internal/backup` | protobuf schema of the Tachiyomi backup (`pb/`), decode/encode, `Split` (backup → items) and `Render` (items → backup) |
| `internal/merge` | the merge rules on a generic item model; no I/O, no payload parsing |
| `internal/sync` | orchestration: legacy import, merge, delta/full responses, render cache, per-key locking |
| `internal/database/syncstore.go` | the item store transaction (`sync_state`, `sync_item`, render cache, device cursors) |

## Protocol v1 (deprecated)

Older clients download the whole library, merge it locally and upload the result. The server
now serves them the backup rendered from the item store and merges their uploads, so v1 and
v2 devices can share a library.

```mermaid
sequenceDiagram
    participant C as Client
    participant S as SyncYomi
    C->>S: GET /api/sync/content (If-None-Match: etag)
    alt unchanged
        S-->>C: 304
    else changed
        S-->>C: 200 payload + ETag
        C->>C: merge remote into local library
    end
    C->>S: PUT /api/sync/content (If-Match: etag)
    alt nobody else wrote in between
        S-->>C: 200 new ETag
        C->>C: restore merged data locally
    else another device wrote first
        S-->>C: 412
        C->>C: retry on next sync
    end
    C->>S: POST /api/sync/event (SYNC_SUCCESS / SYNC_FAILED ...)
    S-->>S: update device + status, send notifications
```

The `ETag` is an opaque token regenerated on every write. `If-Match` on `PUT` is the only concurrency control; without it the payload is replaced unconditionally.

A v2 merge runs in phases: settle a pending v1 upload, merge against a read snapshot, write the
result in a short transaction (the only time the SQLite write lock is held), then build the
response from a read after the commit. A merge, deletion or upload keeps running once it has started
when its client disconnects, so a retry with the old cursor finds the same content and returns the same delta.

### Data kept per API key

| Table | Content |
|---|---|
| `sync_state`, `sync_item` | the merged library: one row per manga/chapter/category/setting with its version and the `seq` of its last change |
| `sync_data` | the last full backup rendered from the items (served to v1 clients and as the v2 snapshot) and its ETag; rendered on demand and at most every 15 minutes per key after a change, never inside a merge |
| `sync_data_history` | the last *N* payloads (`syncHistoryLimit`): v1 uploads and each render, so a bad sync can be rolled back from the web UI |
| `sync_device` | devices seen for the key (from `X-Device-ID`/`X-Device-Name`/`X-App-Name`/`X-App-Version` headers or the `device_id`/`device_name` fields of sync events), the name a user gave each one, last seen time and last reported status |
| `sync_status` | last successful upload, last reported event and message |
| `sync_log` | the sync history: one row per finished v2 sync with what it changed, the newest 200 per key |

The sync service also keeps one open sync per device in memory while that device is syncing (opened by `SYNC_STARTED` or its first v2 request, closed by its closing event, silence (30 minutes after a reported start, two minutes otherwise, never while a request runs) or shutdown) and writes it to `sync_log` when it closes. This is observation only: no request reads it, and the protocol still keeps no state between requests or parts.

### Why the merge moved to the server

With client-side merging each client decided that an item missing on the other side was "deleted elsewhere" by comparing the item's modification time with the client's own last-sync time. With two or more devices that inference is wrong when device B syncs between device A adding an item and device A uploading it: B drops the new item as deleted, and then A does too (jobobby04/TachiyomiSY#1635). Only the server knows when an item first arrived; in v2 nothing is ever deleted by absence.
