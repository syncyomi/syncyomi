# Data model

```mermaid
erDiagram
    api_key ||--o| sync_state : "seq per key"
    api_key ||--o{ sync_item : "merged items"
    api_key ||--o| sync_data : "rendered backup (v1 cache)"
    api_key ||--o{ sync_data_history : "previous renders"
    api_key ||--o{ sync_device : "devices, cursors"
    api_key ||--o| sync_status : "last event"
    api_key ||--o{ sync_log : "what each sync changed"

    sync_state {
        text user_api_key PK
        bigint seq
    }
    sync_item {
        text user_api_key PK
        text kind PK
        text key PK
        text parent_key
        text name
        bigint version
        boolean deleted
        text refs
        bytes payload
        bigint seq
        text origin_device
    }
    sync_data {
        text user_api_key
        bytes data
        text data_etag
        bigint rendered_seq
    }
    sync_device {
        text device_id
        text device_name
        text display_name
        text app_name
        text app_version
        bigint last_cursor
        text protocol
    }
```

## sync_item

One row per merged item. `kind` is one of `manga`, `chapter`, `history`, `category`, `source`,
`app_pref`, `source_pref`, `ext_store`, `saved_search`, `extra`, or the name a client chose for its
own record type (see [client-defined items](sync-protocol-v2.md#client-defined-items); the column
is plain `TEXT`, so they need no schema change).

| Column | Meaning |
|---|---|
| `key` | `source\|url` for manga, `<manga key>\x1f<url>` for chapters and history entries, `uid:<uid>` / `name:<name>` for categories, natural keys for settings, whatever the client chose for a client-defined kind |
| `parent_key` | manga key for chapters and history entries, source key for source preferences |
| `name` | category name (used for the uid-less fallback match) |
| `version` | the client's counter; higher wins |
| `deleted` | tombstone |
| `refs` | manga → category keys, `\x1f`-separated |
| `payload` | the item's protobuf message (a manga payload carries neither chapters, history nor category numbers); the opaque `BackupSyncItem.payload` bytes for a client-defined kind |
| `seq` | the key's `sync_state.seq` at the last change of this row |
| `origin_device` | device that made the last change (`legacy`, `migration`, `restore` for server-side writes) |
| `modified_at` | the payload's `last_modified_at`, the tiebreaker for equal-version conflicts; `last_read` for history entries; `BackupSyncItem.modified_at` for a client-defined kind |

The server never parses the payload beyond what the merge keys need, which is what will let
end-to-end encryption reuse the same store.

## sync_device

One row per device a key has seen, unique on (`user_api_key`, `device_id`).

| Column | Meaning |
|---|---|
| `device_name` | the name the device reports (`X-Device-Name`); a non-empty value replaces the stored one |
| `display_name` | the name a user set in the web UI; empty by default and written only by the rename endpoint, never by a sync request |
| `app_name`, `app_version` | the client app from `X-App-Name` and `X-App-Version`, sanitised and at most 64 characters; a non-empty value replaces the stored one, an empty one keeps it |
| `last_cursor`, `protocol` | the last `seq` the device received and the protocol (`v1` or `v2`) it last used |

## sync_log

One row per finished v2 sync, the newest 200 per key (pruned on insert), removed with the key.
Rows are written after the sync ended, off the request path, and nothing in the sync protocol
reads them: the table is observation only.

| Column | Meaning |
|---|---|
| `device_id`, `device_name` | the device and the name it reported at the time |
| `protocol` | `v2`; empty when the device only reported an event |
| `kind` | `full` when any request of the sync was a full sync or a part, else `delta` |
| `status` | `success`, `failed`, `error`, `cancelled`, or `unreported` when the device never reported the end |
| `message` | the device's message for `failed` and `error`, at most 500 characters |
| `started_at`, `finished_at`, `duration_ms` | first and last moment of the sync as the server saw it |
| `uploaded_items`, `sent_items`, `bytes_received` | items in the merge bodies, items sent back, and bytes of the merge bodies |
| `changes` | JSON object of the change counts (see [API](api.md#sync-history)); `{}` when nothing changed |

## seq and cursors

`sync_state.seq` increases by one for every request that writes something. All rows touched
by that request carry the new `seq`. A client's cursor is the `seq` it last saw; the delta it
receives is `seq > cursor` (plus all categories). `sync_device.last_cursor` records it per
device for the web UI.

## Raw blob, render cache and history

`sync_data` carries two payloads per key. `raw_data`/`raw_etag`/`raw_seq` hold the last v1
client upload byte-for-byte: while `raw_seq` still equals `sync_state.seq` (no other device
has written since), a v1 `GET` echoes exactly those bytes under their `uuid=` etag, so v1
fleets keep the pre-1.3 semantics where the client-side merge is authoritative.
`raw_pending` marks an upload that has not been merged into `sync_item` yet: a v1 `PUT`
only stores the bytes and answers, and the import runs about 20 s later in the background
or on the first v2 merge, snapshot or render that needs the store, whichever comes first.
Every path that advances `sync_state.seq` imports first, so a stale raw blob is always an
imported one.
`data`/`data_etag`/`rendered_seq` hold the last full backup rendered from the item store; it
serves the v2 snapshot endpoint, and v1 clients only when the raw blob is stale. A merge
never renders: `rendered_seq` falls behind `sync_state.seq` and the next v1 `GET` or v2
snapshot renders the full backup on demand. After a merge or deletion that changed the store
a background snapshot also renders it, at most once every 15 minutes per key, so history
keeps growing for a fleet that only syncs through v2 merges.

Both v1 uploads and renders land in `sync_data_history` (`syncHistoryLimit` entries), one
entry per render: `uuid=` entries are device uploads, `seq=` entries are server renders. A
render is therefore a point in time that a read or the 15 minute snapshot reached, not one
entry per merge. *Restore*
in the web UI rebuilds the item store from an entry and installs its bytes as the raw blob,
so v1 devices receive it verbatim.

A `sync_data` row with `rendered_seq = NULL` and no raw blob is a payload written by a
pre-1.3 server. On the first request for that key after the upgrade it is promoted to the
raw blob (keeping its original `uuid=` etag) with `raw_pending` set and imported into
`sync_item` like any other upload; if it cannot be decoded it keeps being served to v1
clients verbatim, is never overwritten by renders, and the item store starts empty.
