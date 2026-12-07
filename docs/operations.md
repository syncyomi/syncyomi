# Operations

## Configuration

`config.toml` in the directory passed with `--config` (created with defaults on first start). Changes to `logLevel`, `logPath` and `checkForUpdates` are picked up live; everything else needs a restart.

| Key | Default | Meaning |
|---|---|---|
| `host` | `localhost` | listen address; use `0.0.0.0` when clients connect directly without a reverse proxy |
| `port` | `8282` | listen port |
| `baseUrl` | `/` | path prefix when served under a sub-directory of a reverse proxy |
| `sessionSecret` | generated | signs the web UI session cookie; generated and written to `config.toml` on start when the key is missing or still the old placeholder |
| `secureCookie` | `false` | mark the session cookie `Secure`; enable only behind HTTPS |
| `corsAllowedOrigins` | empty | origins (`scheme://host[:port]`, no path, default ports dropped) of pages on the same site, such as another port or a subdomain, that may send the web UI session cookie; every other origin can still make requests without credentials |
| `webauthnOrigin` | empty | the exact address people use to open SyncYomi (for example `https://sync.example.com`); setting it turns passkeys on. Needs a domain name over https (plain http only for `localhost`); any other value is ignored with a warning in the log at start-up, and passkeys stay off |
| `webauthnRpName` | `SyncYomi` | name shown by the browser's passkey prompt |
| `publicUrl` | empty | the address people use to open SyncYomi (for example `https://sync.example.com`); setting it adds a link back to the web UI to [notifications](#notifications). Must start with `http://` or `https://`; `baseUrl` is added when the address does not already end with it. Any other value is ignored with a warning in the log at start-up, and notifications carry no link |
| `logLevel` | `DEBUG` | `ERROR`, `WARN`, `INFO`, `DEBUG`, `TRACE` |
| `logPath` | empty | log file path; empty logs to stdout only |
| `logMaxSize`, `logMaxBackups` | `50`, `3` | log rotation (MB, files) |
| `checkForUpdates` | `true` | periodic GitHub release check |
| `databaseType` | `sqlite` | `sqlite` or `postgres` |
| `postgresHost`, `postgresPort`, `postgresDatabase`, `postgresUser`, `postgresPass`, `postgresSslMode` | see template | PostgreSQL connection |
| `syncMaxBodySizeMB` | `64` | largest sync upload accepted (`413` above it); a gzipped payload may inflate to at most four times this size; `0` disables both limits |
| `syncHistoryLimit` | `10` | previous sync payloads kept per API key for rollback; `0` disables history |

Log files downloaded from the web UI have API keys, tokens, passwords and notification addresses (bot tokens, webhook and topic URLs) replaced with `REDACTED`, and lines over 1 MiB are cut short. The live log view and files read straight from disk are not filtered, so check a log before sharing it.

Besides its size, an upload is limited by the number of records it holds (manga, chapters, history, tracking, strings, category ids and every other repeated entry): one record per 64 inflated bytes of the allowance above, about 4.2 million at the default `syncMaxBodySizeMB`. `syncMaxBodySizeMB = 0` disables this limit too. A larger `/sync/v2/merge` upload is answered with `413`; a larger v1 upload is stored and served back verbatim but never imported, and the log names `syncMaxBodySizeMB`.

Sizing note: with history enabled the database holds up to `syncHistoryLimit + 1` payloads (v1 uploads and rendered backups) per API key plus one row per manga/chapter/category in `sync_item`. A large library is a few MB per payload and a similar amount of item rows.

## Databases

- **SQLite** (default): `syncyomi.db` next to `config.toml`, WAL mode, no extra setup. Fine for personal use. Writers queue for the single write lock for up to 30 s before failing. See [SQLite settings](#sqlite-settings).
- **PostgreSQL**: set `databaseType = "postgres"` and the `postgres*` keys. `docker-compose.yml` in the repository shows a working pairing. The database must be owned by the configured user (PostgreSQL 15+ no longer grants `CREATE` on `public` to everyone).

Schema migrations run automatically at start-up, inside one transaction. SQLite tracks the version in `PRAGMA user_version`, PostgreSQL in `schema_migrations`. Downgrading the binary below the schema version is refused.

## Diagnosing a slow or failed sync

Look at the `merged` line first. Every v2 sync (`POST /api/sync/v2/merge`) writes exactly one entry to the log when it finishes, at `info` level on success:

```json
{"level":"info","device":"A","full":false,"cursor":1,"uploaded_items":2,"written":1,"tombstones":0,"seq":2,"returned_manga":0,"lock_wait":0.00241,"settle":0.09886,"prepare":0.179029,"write":0.195849,"respond":0.736805,"total":1.224583,"message":"merged"}
```

| Field | Meaning |
|---|---|
| `device` | the device key the client sent (`X-Device-ID`); never the API key |
| `full` | the client asked for a full sync |
| `cursor` | the cursor the client sent |
| `seq` | the cursor in the response; missing when the sync failed before a response existed |
| `uploaded_items` | items (categories, manga, chapters, history entries, sources, preferences) the upload split into |
| `written` | items that were new or newer than the server's copy and got stored |
| `tombstones` | deletions stored |
| `returned_manga` | manga in the response; a delta returns only what other devices changed |
| `lock_wait` | time queued behind another sync of the same API key |
| `settle` | importing a pending v1 upload first (zero for pure v2 libraries) |
| `prepare` | comparing the upload with the stored items, in a read transaction |
| `write` | storing the result, the only part that holds the database write lock |
| `respond` | building the response |
| `total` | the whole sync, from the moment the service receives the decoded upload; reading and decoding the request body happens before and is not counted |

Durations are milliseconds (fractional). A phase that never ran is `0`. Titles, URLs and the API key are never logged.

What the numbers say:

- A one-chapter delta has `uploaded_items` and `written` in single digits and `total` in milliseconds. If a small sync shows a large `prepare` or `respond`, report it with the line.
- Large `lock_wait` means the same API key had another sync or import running.
- A full sync of a library that has not changed since the last one has `written` at `0`.
- `full: true` with a large `returned_manga` is expected: a full sync returns the whole library.

A sync that fails logs the same fields at `error` level with message `merge failed` and an `error` field, keeping the durations of the phases that ran. A client that disconnected while queued logs the same entry at `debug`, since nothing is wrong on the server.

## SQLite settings

Every SQLite connection is opened with these settings:

| Setting | Value | Why |
|---|---|---|
| `busy_timeout` | 30 s | writers queue for the write lock instead of failing |
| `synchronous` | `NORMAL` (`FULL` without WAL) | one `fsync` per WAL checkpoint instead of one per commit; much cheaper writes |
| `cache_size` | 8 MB per connection | four times SQLite's default of about 2 MB; the pool is not capped, so each concurrent connection can hold this much, which stays modest on a small NAS or Raspberry Pi |
| `journal_size_limit` | 64 MB | the WAL file is truncated back to 64 MB after a checkpoint instead of keeping its peak size |

`synchronous=NORMAL` is safe with WAL: a crash or power loss cannot corrupt the database. If SQLite refuses WAL (see the `SQLite refused WAL mode` warning), the server reopens the database with `synchronous=FULL`, because NORMAL can corrupt a database without WAL on power loss, and every commit is then synced to disk. The trade-off with WAL is durability: after a power loss (not after a process crash) the last few committed syncs can be lost. A client whose cursor is ahead of what the server kept is asked for a full sync. The settings are not configurable.

## Backups

Back up the config directory (SQLite) or take a PostgreSQL dump. Sync payloads are stored as opaque blobs; there is nothing else to preserve.

## Rolling back sync data

Every v1 upload and every rendered backup is kept (up to `syncHistoryLimit`). The full backup is rendered on demand, when a v1 device downloads it or a v2 device fetches a snapshot, and at most every 15 minutes per API key after a change, so a busy v2 library gains at most one entry per 15 minutes rather than one per sync. While a change is waiting for that, the key's details on the *API keys* page say when the next backup is saved; the synced changes themselves are already saved and reach other devices straight away. In the web UI, open the *API keys* page, choose *Show details* on the key and pick *Restore* on an older backup. The restored payload becomes current under a new ETag; each device downloads it on its next sync (a device that tries to upload with a stale `If-Match` gets `412` and re-syncs). Each entry can also be downloaded; entries marked *uploaded by a device* are complete backup files the apps can import directly.

The same view shows which devices have synced with the key, when they were last seen and the last status they reported. Devices appear once they report sync events or send the `X-Device-ID`/`X-Device-Name` headers.

## Web UI password and login protection

- **Change the password** on the *Settings* page. It needs the current password, at least 8 characters, and signs every other browser and device out; the one you used stays signed in.
- **Failed logins are rate limited.** After 5 attempts within 15 minutes (login, or changing the password; a successful one resets the count, and IPv6 clients count per /64) the client address is refused with `429` and a `Retry-After` header until the 15 minutes are over, even with the right password. The counter lives in memory, so a restart clears it, and it is per address on purpose: a per-username lock would let anyone lock you out. The address comes from `True-Client-IP`, `X-Real-IP` or the leftmost `X-Forwarded-For` entry, in that order, so run the server behind a reverse proxy that sets all three itself (see [access-proxy.md](access-proxy.md#forward-the-client-address)). A server exposed directly trusts whatever the client sends, which makes the limit easy to evade.
- **Locked out? Reset the password from the command line**, on the machine or container that has the config directory. The server may keep running; every web UI session is signed out.

  ```bash
  syncyomi reset-password --config /path/to/config
  ```

  In a terminal it asks for the new password twice without echoing it. When stdin is not a terminal it reads one line, which is how to run it in a container:

  ```bash
  printf '%s\n' "$NEW_PASSWORD" | docker exec -i syncyomi syncyomi reset-password --config /config
  ```

  It never takes the password as an argument or environment variable (those end up in shell history and process lists), works for both SQLite and PostgreSQL (it uses the database from `config.toml`), and refuses to run until the account exists. The new password follows the same rules as in the UI (at least 8 characters, at most 1024 bytes), which also apply when the account is first created. This does not send a *Password Changed* notification.
- **Passkeys** let you sign in without typing the password. Set `webauthnOrigin` to the exact address you use (a domain name served over https, or `http://localhost:<port>` for local use) and restart; the sign-in page then shows *Use a passkey*, and the *Settings* page lists your passkeys and lets you add or remove them. Registering a passkey asks for the current password, and the password keeps working. Changing the password keeps passkeys unless you tick *Also remove my passkeys* (or the request sets `revoke_passkeys`). Passkeys are bound to that domain: if the address changes, add them again. They cannot work on a plain `http://IP:port` address, because browsers only offer passkeys on secure origins. A failed passkey sign-in counts towards the same limit as a wrong password. `reset-password` removes every passkey, since a lockout reset may follow a compromise; add `--keep-passkeys` to keep them.
- **Notifications:** the *Password Changed* and *Login Blocked* events can be enabled per notification target. *Login Blocked* is sent once when an address becomes blocked, not on every refused attempt. *Passkey Added* is sent when a passkey is registered.

## Notifications

Notification targets are managed on the *Notifications* page. Each message has a title such as `Sync failed`, one sentence such as `Pixel 9 could not sync to phone.` and, when known, the device, the API key and the app. A completed sync also says how long it took, `Pixel 9 finished syncing to phone in 3.2 s.`, and what it changed, for example `12 chapters read · 2 manga added · 1 category renamed`: the same words as the sync history on the *Keys* page, at most four kinds followed by `and more`, without the history's note that the rest was already here. Devices on the older sync method send neither. The device is shown by the name you gave it in the web UI, otherwise by the name it reports, and as `A device` when it has none.

A failed sync also carries a short cause when the server recognises the app's error (the same causes the *Keys* page shows), next to the app's own message.

*Send a test* sends two samples, a completed and a failed sync, with titles starting `Test: `. The completed one carries a sample duration and changes.

### Quiet delivery

Turn on *Deliver routine syncs quietly* for a target and started, completed and cancelled syncs arrive without sound. Failed syncs, sync errors, updates, and password, passkey and login messages are never quiet. It is off for the targets you already have.

| Service | A quiet message |
|---|---|
| Discord | is posted with the `SUPPRESS_NOTIFICATIONS` flag (`"flags": 4096`), like a message starting with `@silent` |
| Telegram | sets `disable_notification` |
| ntfy | is unchanged: these messages already have priority 2, which ntfy delivers without sound or vibration |
| Notifiarr | has `"quiet": true` in `data` |
| Webhook | has `"quiet": true` |

For Notifiarr and a webhook the flag is information for the receiver. It silences nothing by itself.

### Link back to the web UI

Set `publicUrl` in `config.toml` to the address you open SyncYomi at and restart. Messages then link to the *Keys* page for sync events, *What's new* for updates and *Settings* for password, passkey and login events. Without it no message carries a link.

### What each service receives

| Service | Message |
|---|---|
| Discord | One embed posted as `SyncYomi`: title, sentence and cause, fields *Device*, *Key* and *App*, *Changes* when a completed sync changed something, the app's own message under *Details*, a colour by outcome. Mentions are off, and a name that looks like a link or a mention is shown as code. |
| Telegram | Bold title, sentence, cause, a `Device: … · Key: …` line, `Changes: …` when a completed sync changed something, the app's own message as code and an *Open SyncYomi* link. Link previews are off, and a name that looks like a link, mention or hashtag is shown as code. |
| ntfy | The title and the sentence, cause, changes of a completed sync and app's own message as plain text. Priority 4 for a failed sync, a sync error and a blocked login, 2 for a started, completed or cancelled sync, 3 otherwise. One tag by outcome (`white_check_mark`, `x`, `warning`, `arrows_counterclockwise`, `lock`, `arrow_up`). Tapping the notification opens the link. |
| Notifiarr | The same route and envelope as before (`{"event": …, "data": {…}}`). `data` holds `subject`, `message`, `event`, `timestamp` and the structured objects of the webhook schema below. |
| Webhook | JSON, see below. |

Long text is cut to each service's limit with an ellipsis.

### Delivery

- Requests time out after 30 seconds, and a send still in progress is dropped when the server shuts down.
- When a service answers `429`, SyncYomi waits as long as the service asks, between 1 and 30 seconds, and tries once more. A second `429` is logged as a warning and the message is dropped.
- A failed send is logged as a warning with the service and the status, or the network error and the host. The path and query of the target address, tokens, the message and the service's answer are never logged. *Send a test* reports the status in the UI.
- TLS certificates are verified for every service; before, Discord, Telegram, ntfy and Notifiarr accepted any certificate. For a self-hosted ntfy server or webhook target with a self-signed certificate, either reach it over `http://` or make this computer trust its certificate authority:
  - add the CA certificate to the system store (on Debian or Ubuntu copy it to `/usr/local/share/ca-certificates/` and run `update-ca-certificates`), or
  - set the `SSL_CERT_FILE` environment variable to a PEM bundle that contains it.

  The Docker image is Alpine with `ca-certificates`: mount a bundle that holds the public CAs and yours and point `SSL_CERT_FILE` at it, for example `-v ./ca-bundle.pem:/certs/ca-bundle.pem -e SSL_CERT_FILE=/certs/ca-bundle.pem`.

### Webhook

The *Webhook* type delivers to any HTTP endpoint you control. SyncYomi sends one `POST` per selected event:

```
POST <webhook>
Content-Type: application/json
User-Agent: SyncYomi
Authorization: Bearer <token>        (only when a token is set)

{
  "version": 2,
  "event": "SYNC_FAILED",
  "subject": "Sync failed",
  "message": "Pixel 9 could not sync to phone. The reverse proxy could not reach SyncYomi.",
  "timestamp": "2026-10-10T12:30:00Z",
  "protocol": "v2",
  "key": { "name": "phone" },
  "device": { "id": "0c1f…", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0" },
  "failure": {
    "cause": "The reverse proxy could not reach SyncYomi.",
    "detail": "Failed to sync: 502 Bad Gateway"
  },
  "link": "https://sync.example.com/keys"
}
```

| Field | Sent | Meaning |
|---|---|---|
| `version` | always | schema version, `2`. Bodies without it are the older schema, which had only the next four fields |
| `event` | always | `SYNC_STARTED`, `SYNC_SUCCESS`, `SYNC_FAILED`, `SYNC_ERROR`, `SYNC_CANCELLED`, `SERVER_UPDATE_AVAILABLE`, `PASSWORD_CHANGED`, `PASSKEY_ADDED` or `LOGIN_BLOCKED` |
| `subject` | always | the title, plain text |
| `message` | always | the sentence, followed by the cause when one is known; plain text. It no longer contains `**bold**` markers, and for `SERVER_UPDATE_AVAILABLE` it is a sentence, not the bare version: read `update.new_version` instead |
| `timestamp` | always | RFC 3339 in UTC |
| `protocol` | sync events, when known | `v1` or `v2`, the sync protocol the device last used |
| `key` | sync events, when the key has a name | `name` of the API key |
| `device` | sync events, when the device identified itself | `id`, `name` (the name you gave it, else the name it reports), `app_name`, `app_version`; each left out when unknown |
| `failure` | a failed, errored or cancelled sync that came with a message | `cause` (a short sentence, left out when the error is not recognised) and `detail` (the app's own message, unchanged) |
| `sync` | a sync that ended, when the device uses the current sync method | `duration_ms`; `kind`, `full` or `delta`, left out when the sync ended before uploading anything; `uploaded_items` and `sent_items`, the items the device uploaded and received; `changes`, the counts of the [sync history](api.md) under the same names (`manga_added`, `chapters_read`, `categories_renamed`, …), every key present, zeros included. Sent for every ending, also a failed or cancelled one |
| `quiet` | a started, completed or cancelled sync of a target with quiet delivery on | `true`; for the receiver to act on |
| `update` | `SERVER_UPDATE_AVAILABLE` | `current_version`, `new_version`, `release_url` |
| `login_block` | `LOGIN_BLOCKED` | `address` and `duration_seconds` |
| `passkey` | `PASSKEY_ADDED` | `name` of the new passkey |
| `link` | when `publicUrl` is set | the page of the web UI that belongs to the event |

- Objects that do not apply or are not known are left out, never sent as `null`. New fields may be added; ignore the ones you do not know.
- Any `2xx` response counts as delivered.
- The URL must use `http` or `https` and include a host; anything else is rejected when the target is saved or tested. Private and loopback addresses are allowed on purpose so local automation (Home Assistant, n8n, a script) can receive events.
- Like the Discord and ntfy senders, the webhook target can point at any address the server can reach, and any API-key holder or logged-in user can configure one. Treat notification access as trusted.

## Upgrade notes

### 1.8.0

- Web UI sessions now carry a stamp of the current password, so changing the password signs every other session out. Sessions created before the upgrade have no stamp: everyone signs in once after updating.
- Cross-origin browser requests no longer carry the web UI session cookie unless the page's origin is listed in `corsAllowedOrigins`. Before, any page on the same site (another port, a sibling subdomain) could send credentialed requests to the API; the `SameSite` cookie already kept other sites out. Same-origin use, the sync clients and requests that use an API key are unaffected; if you serve another page on your site that talks to the API with the session cookie, add its origin to the list.
- Passwords are hashed with the RFC 9106 memory-constrained Argon2id profile (3 passes, 64 MiB, 4 lanes), about three times the CPU of before. Existing hashes keep working and are upgraded silently at the next successful login, without signing anyone out. A schema migration adds `users.password_stamp`; as with every migration, an older binary refuses to start on the upgraded database, so back it up before upgrading if you may need to roll back.
- Signing in with passkeys is new and off by default; it only turns on when you set `webauthnOrigin`. It adds a `passkeys` table (another schema migration). `reset-password` now also removes passkeys unless you pass `--keep-passkeys`.

### 1.6.0

- `sessionSecret` is no longer defaulted to the built-in placeholder `secret-session-key`,
  which signed valid web UI session cookies on any instance whose `config.toml` lacked the
  key or kept that value. On start the server now generates a random 64-character secret
  and writes it to `config.toml` when the key is missing or still the placeholder, logging
  `sessionSecret was missing or the placeholder in <file>; generated a new one and saved it`.
  Those instances sign everyone out once. If the config directory is read-only the server
  logs `... could not be saved ...; using a one-off secret` and uses a secret that changes on
  every restart: make `config.toml` writable or set `sessionSecret` yourself. Operator-set
  secrets are not touched.
- The v1 endpoints store and serve client uploads byte-for-byte again, as before 1.3.0:
  `PUT /api/sync/content` keeps the exact bytes and answers at once; the import into the
  item store follows in the background, or when a v2 device next needs it. `GET` echoes
  the bytes until a v2 device writes. v1 ETags return to
  `uuid=…`. Payloads that do not decode are accepted and served unchanged, like 1.1.x.
- A pre-1.3 payload that cannot be decoded is no longer answered with 404 or overwritten by
  a later upload; it is served verbatim until a device pushes a fresh library.
- Equal-version conflicts now fall back to the payloads' `last_modified_at`, so clients that
  never bump `version` (v1-era builds) propagate changes instead of being stuck at their
  first upload forever.
- If a library got stuck while syncing v1 clients through 1.3/1.4: restore a history entry
  uploaded by a device from the key's details on the *API keys* page, or push a
  full library from the device with the most complete state.
- Large libraries: a v1 upload is answered in well under a second whatever its size. In
  1.3–1.5 the import ran inside the request and a library of a few thousand manga exceeded
  the 10 s timeout of Komikku's sync client on every sync (#225). Each import now logs
  `imported v1 upload into the item store` with its duration (`took`) and how long it
  held the database write lock (`locked`).
- Requests no longer wait for their own bookkeeping. Every v1 `GET`/`PUT` and every
  `POST /api/sync/event` updates the device and status rows; those writes queue behind the
  write lock, which a large import holds for seconds, and used to run before the response.
  They now run in the background, in order, and are dropped with a warning if they cannot
  get the lock within 5 s. The web UI may show a device's last activity a few seconds late.
- The background import merges the upload against a read snapshot and only takes the write
  lock to store the result, so a v1 fleet's own `PUT`s wait far less behind it. A v2 merge
  works the same way: it prepares against a read snapshot, holds the write lock only while
  writing and renders its response afterwards, so one user's full sync no longer makes other
  keys' writes fail.
- A merge, deletion or v1 upload that has started still commits when the client hangs up
  before the answer (Tachiyomi clients give up after 30 s); one still queued for its key's lock
  gives up instead. The retry with the old cursor finds the same content
  and returns the same delta, so it converges instead of timing out again.
- SQLite writers now wait up to 30 s for the write lock (was 5 s) before failing with `error
  starting transaction`.
- SQLite logs `SQLite refused WAL mode` when the filesystem cannot provide WAL (network
  mounts, some Docker volume drivers). Without WAL every read waits for the running import;
  keep the database on a local filesystem.
- The HTTP server has timeouts: 15 s to send request headers, 10 min per request, 2 min
  for an idle keep-alive connection. The event stream is exempt.
- Schema: `sync_data` gains `raw_data`/`raw_etag`/`raw_seq`/`raw_pending`, `sync_item`
  gains `modified_at`, `sync_status` gains `last_protocol`. The migration runs
  automatically.
- Web UI: keys with v1 devices are flagged with a banner and *legacy* chips; devices show
  how many merges they are behind; history entries show their origin and can be downloaded;
  stale devices can be forgotten. New admin endpoints `DELETE …/devices/{id}` and
  `GET …/history/{id}/download`.

### 1.3.1

- Sync timestamps are now stored in UTC. On Postgres, servers running with a non-UTC `TZ` used to store the local wall clock in the timezone-less `TIMESTAMP` columns, so the web UI showed times shifted by the host offset. Device and status rows correct themselves on the next sync event; older history entries keep the skewed time until they roll off `syncHistoryLimit`.

### 1.3.0

- New tables `sync_state` and `sync_item`; `sync_device` gains `last_cursor` and `protocol`, `sync_data` gains `rendered_seq`. The migration runs automatically.
- Existing sync payloads are imported into the item store the first time their API key syncs; the log shows `imported legacy sync payload`. A payload that cannot be decoded keeps being served to v1 clients unchanged and is logged as an error.
- ETags change from `uuid=…` to `seq=…`; clients simply re-download once.
- Protocol v1 is deprecated (`Deprecation` header, a daily warning per device in the log, *legacy* badge in the web UI) but fully supported. See [clients.md](clients.md) for the compatibility matrix.
- *Restore* in the web UI now rebuilds the item store from the chosen version; all devices receive the restored library on their next sync.
- Large libraries: an upload of a full library with tens of thousands of chapters takes well under a second on SQLite; the first sync after the upgrade may take a little longer while the payload is imported.

### 1.2.0

- New tables `sync_data_history`, `sync_device`, `sync_status` (migration runs automatically).
- New config keys `syncMaxBodySizeMB` (default 64) and `syncHistoryLimit` (default 10). Set `syncMaxBodySizeMB = 0` if you have unusually large libraries and see `413` responses.
- Deleting an API key now also removes its sync data, history, devices and status (previously the payload row was left behind on SQLite).
- `PUT /api/sync/content` accepts `Content-Encoding: gzip`; `GET` answers with gzip when the client accepts it.
- The `/api/sync/admin/*` endpoints are only reachable with a web UI session, not with an API key.
- `OpenAPI.yaml` now describes the endpoints that exist; the old `/device` and `/sync/{apiKey}` entries were never implemented and have been removed.
