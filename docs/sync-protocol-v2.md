# Sync protocol v2

Protocol v2 moves the merge to the server. Clients no longer download, merge and re-upload
the whole library; they send what changed and receive what they lack. Protocol v1
(`GET`/`PUT /api/sync/content`) keeps working on top of the same data and is deprecated.

## Why

With v1 every client decided on its own that an item missing from the other side had been
deleted, by comparing the item's modification time with the client's own last-sync time.
That inference breaks with two or more devices:

```mermaid
sequenceDiagram
    participant A as Device A
    participant S as Server (v1)
    participant B as Device B
    A->>A: adds manga M (T1)
    B->>S: sync (T2 > T1), M not on server yet
    A->>S: upload with M (T3)
    B->>S: sync: M is "remote only" and older than B's last sync
    B->>B: drops M as "deleted elsewhere"
    B->>S: upload without M
    A->>S: sync: M is "local only" and older than A's last sync
    A->>A: drops M from the upload
    Note over A,B: M never syncs until something bumps its modification time
```

Only the server knows when an item first arrived. In v2 absence never means deletion; the
only deletions are explicit tombstones.

## Round trip

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server (v2)
    C->>S: GET /api/sync/v2/capabilities
    S-->>C: 200 (404 on an old server: fall back to v1)
    C->>S: POST /api/sync/v2/deletions<br/>X-Device-ID, body: {"items":[{"kind":…,"key":…,"at":…}]}<br/>(only when there are pending deletions)
    S->>S: tombstone each key (idempotent)
    S-->>C: 200 {"acknowledged":n,"applied":m} — 404 on an old server: keep them pending
    C->>S: POST /api/sync/v2/merge<br/>X-Device-ID, X-Sync-Cursor, [X-Sync-Full], [X-Sync-Deleted-Categories]<br/>body: backup with changed items (or everything)
    S->>S: merge item by item, assign seq
    S-->>C: 200 backup with missing items<br/>X-Sync-Cursor, X-Sync-Changed, [X-Sync-Full-Requested]
    C->>C: restore the response (upsert), store the cursor
    C->>S: POST /api/sync/event
```

## Request

| Header | Meaning |
|---|---|
| `X-Device-ID` (required) | stable identifier of the device |
| `X-Device-Name` | shown in the web UI |
| `X-Sync-Cursor` | cursor from the previous response; 0 or absent on the first sync |
| `X-Sync-Full` | `true` when the body holds the complete library |
| `X-Sync-Part` | `<index>/<count>`, only with `X-Sync-Full: true`: the body holds the complete content of one part of the library, see [Full sync in parts](#full-sync-in-parts) |
| `X-Sync-Deleted-Categories` | comma-separated category uids deleted on the client since the last sync |
| `X-Sync-Known-Fields` | the fields of a manga, chapter and history entry this client models, see [Fields a client does not model](#fields-a-client-does-not-model) |
| `X-Sync-Known-Trackers` | the tracker ids this client can store, see [Trackers a client does not know](#trackers-a-client-does-not-know) |
| `Content-Encoding: gzip` | optional |

Body: a Tachiyomi backup (protobuf), the same bytes the client already produces for v1.
For a delta the client includes only manga changed since its last successful upload (with
only their changed chapters), **all** categories (the server needs them to map category
numbers), settings only when they changed, and the
[client-defined items](#client-defined-items) that changed. A manga without chapters in the body
means "nothing to say about chapters", never "no chapters".

The body may be sent with chunked transfer encoding, and repeated fields may arrive as
separate records: a client can write each `backup_manga` element as its own field record and
the rest of the backup after them, and protobuf merges the records into one message. This is
how the Android clients stream a large library without ever holding the encoded backup in
memory. A connection dropped mid-body fails the chunked read and the request is rejected with
400, so a partial upload is never merged.

## Response

Body: a backup with everything the client is missing:

- all live categories (so the client can map category numbers and delete categories that
  vanished),
- manga changed since the cursor by other devices (each with its complete chapter list and
  history, also when only one chapter or history entry changed), settings and
  [client-defined items](#client-defined-items) changed since the cursor, and any item where the
  server copy won over the client's,
- every tombstone in that set, listed explicitly in `deletions`,
- with `X-Sync-Cursor: 0` or `X-Sync-Full: true`: the complete library, unless the request
  carries `X-Sync-Part`: then what the client lacks in that part. A tombstone that won over an
  item of the upload is listed in `deletions` here too, so the client drops its stale copy.

| Header | Meaning |
|---|---|
| `X-Sync-Cursor` | send it back next time |
| `X-Sync-Changed` | `false` when the body carries nothing new; the client can skip the restore |
| `X-Sync-Part` | echo of the request's `X-Sync-Part`, present exactly when the server answered in part mode |
| `X-Sync-Full-Requested` | `true` when the server wants a full library next time: sent in answer to a delta with cursor 0 on a key that holds a v1 upload or a restored backup (a retry gets the same answer), or when the client's cursor is ahead of the server's `seq`. A tombstone is never a reason — it travels in `deletions` |
| `ETag` | `seq=<cursor>`, the same value v1 clients see |

Clients apply the response with their normal restore (upsert). Deleted categories are
detected by their absence from the response's category list, which is complete. Deleted
chapters are detected the same way: the manga arrives with its complete (remaining) chapter
list, so a client can drop the chapters it no longer sees.

### The deletions list

A chapter, category or history tombstone is also visible through those complete lists. A
deleted manga or section item is not: the delta renders no live item for it and no child
list reveals its absence, so a client could keep its stale copy forever. The delta therefore
carries every tombstone of its item set explicitly:

```proto
message BackupDeletedItem {
  string kind = 1;
  string key  = 2;
  int64  seq  = 3;
  int64  at   = 4;
}

message Backup {
  // existing fields unchanged
  repeated BackupDeletedItem deletions = 11000;
}
```

| Field | Meaning |
|---|---|
| `kind` | the sync item kind: `manga`, `chapter`, `history`, `category`, `source`, `app_pref`, `source_pref`, `ext_store`, `saved_search`, `extra` or `tracking` (a [tracker unlink](#unlinking)), or the name of a [client-defined kind](#client-defined-items) |
| `key` | the item's merge key, the same one `/v2/deletions` accepts: `source\|url`, `<manga key>\x1f<url>`, `uid:<uid>`, natural keys for settings, and `<manga key>\x1f<tracker id>` for `tracking` |
| `seq` | the `seq` of the deletion, so a client can tell it from a newer resurrection |
| `at` | when the deletion happened, in Unix seconds: the action time the client sent, or the server's receipt time when it sent none (`0` for a tombstone stored before the field existed). A client skips a tombstone whose `at` is older than its own copy, which is how a read newer than the deletion survives |

- A client applies the list by deleting its local row for `kind`/`key` (a manga takes its
  chapters and history with it), in the same pass as the restore, before or after it does not
  matter as long as both are applied.
- Every tombstone of the delta's item set appears exactly once, sorted by `kind` then `key`.
  It is this delta's tombstones, not the key's whole deletion history: an unchanged delta
  carries none.
- The snapshot, the render cache and the v1 payload never carry the list; absence there already
  conveys the deletion, and v1 clients would drop the unknown field anyway. Every merge answer
  can carry it, whether it is a delta, a full answer or a part: it lists the tombstones that won
  over an item of the upload, so a device that uploads a stale copy learns of the deletion, and in
  a delta also the deletions other devices made since the cursor.
- Field number 11000 is in the root-envelope band SyncYomi reserves for itself, 11000–11099.
  No fork borrows it: Aniyomi uses 500+, TachiyomiSY 600+, Komikku 610+ (620–632 nested),
  Chimahon 700+, TachiyomiJ2K 800+ (nested fields only), Suwayomi 9000+, and komi-kun
  10000–10999 (`BackupManga` 10000–10099, root `Backup` 10500–10599). The number is therefore
  free across Mihon, TachiyomiSY, Komikku, komi-kun, chimahon, TachiyomiJ2K, Aniyomi and
  Suwayomi, and their parsers keep it as an unknown field instead of misreading it.

## Full sync in parts

A full sync of a large library (20,000 manga, 380,000 chapters) is one request of around 100 MB
in each direction. A client that sends `X-Sync-Part` splits it into independent requests of a
bounded size instead. A request without the header behaves exactly as described above: the
complete library comes back, and existing clients that delete local favourites missing from a
full answer keep working.

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server
    C->>S: GET /api/sync/v2/capabilities
    S-->>C: features ["parts"], fullSync {"parts": 39}
    loop index 0 .. count-1
        C->>S: POST /api/sync/v2/merge<br/>X-Sync-Full: true, X-Sync-Part: index/count<br/>X-Sync-Cursor: the cursor held before the run<br/>body: the client's complete content of that part
        S-->>C: what the client lacks in that part<br/>X-Sync-Part: index/count, X-Sync-Cursor
    end
    C->>C: store the smallest cursor returned by any part
```

### Request

| Header | Meaning |
|---|---|
| `X-Sync-Full: true` | required |
| `X-Sync-Part: <index>/<count>` | two base-10 integers, `0 <= index < count`, `1 <= count <= 1024` |

A malformed value, an index outside the count, a count outside 1 to 1024, or the header without
`X-Sync-Full: true` is answered with `400` naming the header and nothing is merged.

The body is the client's complete content for part `index` of `count`:

- A manga belongs to part `crc32.ChecksumIEEE(mangaKey) % count` (IEEE polynomial, the key's
  UTF-8 bytes), where `mangaKey` is the server's stored manga key, `<source id>|<manga url>`,
  the same key `/v2/deletions` accepts. Its chapters and history entries belong to the same
  part and travel inside the manga, as in any backup.
- Every manga in the body must belong to the declared part. A manga outside it answers `400`
  and nothing is written, so a client bug cannot spread a library over the wrong parts.
- Every part that carries manga MUST include the complete category list, exactly as a delta
  does. The server maps a manga's category numbers through that list, so a part with manga but
  without it cannot place them: those manga then count as uploaded without categories, see
  [Lists an upload does not state](#lists-an-upload-does-not-state). Categories are merged as
  usual in every part.
- Settings (sources, preferences, source preferences, extension repositories, saved searches and
  the unknown-field extra) and [client-defined items](#client-defined-items) are merged in whatever
  part they arrive in; a client sends them in part 0, because the server only returns missing
  settings and client-defined items in part 0.
- The merge itself is unchanged: what is written, tombstones, `seq`, the device cursor and the
  snapshot scheduling behave as for any other merge request.

Test vectors for the bucket function:

| Manga key | crc32 | count | part |
|---|---|---|---|
| `2499283573021220255\|/manga/one-piece` | 125998435 | 4 | 3 |
| `1\|/m` | 354940004 | 7 | 6 |

### Answer

The answer is a backup built like a delta, with the same rendering: a manga comes with its complete
chapter and history lists, and `deletions` lists every tombstone of the answer. Instead of the
complete library it holds only what the client lacks in this part:

1. all live categories;
2. every item where the server copy won over the uploaded one, including a tombstone that beats
   an uploaded manga, chapter, history entry or category (it appears in `deletions`; the
   categories ride every part, so a beaten category tombstone is returned in every part);
3. every manga stored on the server, in this part, that the body did not contain, when it is a
   live favourite or when it or any of its chapters or history entries changed after the
   request's `X-Sync-Cursor` (with cursor 0 every live manga qualifies); a tombstoned manga the
   client did not upload is not listed;
4. every manga the body did contain for which the server holds a live chapter or history entry
   the body did not contain, with its complete lists;
5. in part 0 only: every live settings item and every live client-defined item whose key the body
   did not contain, and every settings or client-defined tombstone another device made after the
   request's `X-Sync-Cursor`, listed in `deletions` even when the body uploaded the item again
   unchanged.

Items written by this very request are not returned. An in-sync client therefore receives
the category list and nothing else.

`X-Sync-Changed` is `false` when the answer carries nothing beyond the category list and no
category changed for this client, otherwise `true`. `X-Sync-Cursor` is the store `seq` after the
merge, as for any merge. `X-Sync-Full-Requested` keeps its meaning. The response echoes
`X-Sync-Part: <index>/<count>` exactly when the server answered in part mode.

### Running the parts

- A client sends the cursor it held **before** the run in every part, so each part is judged
  against the same baseline, and after the run stores the **smallest** cursor returned by any
  part, which is the first part's when the parts run in order. A larger cursor is newer than
  changes other devices may have made to parts already answered; storing it would skip them.
  Keeping the smallest can only make the next sync return a little more.
- A part is independent of the others and idempotent: the same body sent again finds its
  content stored, writes nothing, leaves the cursor where it is and gets the same answer. A
  failed part is retried on its own, and parts may run in any order or concurrently, the server
  serializing them per API key.
- The server keeps no state between parts. The sync history in the web UI adds up what the
  parts of one sync changed, but only observes: no request reads it and a part is answered the
  same without it.
- Cost: a part request does work proportional to its part, not to the library. The only
  library-wide read is the list of live manga keys with their `seq`, without payloads. Payloads
  are read for the part's items, the categories, and in part 0 the settings; the merge's lookup
  of a kind scans the whole kind once the body names more than 500 keys of it and the key stores
  at most twice as many, so that read is bounded by about twice the part.

### Choosing the count

`GET /api/sync/v2/capabilities` carries `"features": ["parts"]` and `"fullSync": {"parts": n}`,
where `n` is ceil(stored chapters of the key, tombstones included, / 10000), at least 1 and at most 1024, and 1 when the
key holds nothing. A client may use another count within 1 to 1024.

### Compatibility

- A server without this feature ignores `X-Sync-Part`, answers with the complete library and
  does not echo the header, and its capabilities carry no `features`. A client must therefore
  read the capabilities before sending the header, and may also treat a missing echo as "not in
  part mode".
- A client without this feature sends no header and gets the complete library, as before.

## Deletions

`POST /api/sync/v2/deletions` tombstones items a client deleted since its last sync, before
the client's merge. The canonical body is `{"items": [{"kind": "<kind>", "key": "<key>", "at":
<unix seconds>}, ...]}` and accepts all eleven built-in kinds: `manga`, `chapter`, `history`,
`category`, `source`, `app_pref`, `source_pref`, `ext_store`, `saved_search`, `extra` and
`tracking` (a tracker unlink, see [Unlinking](#unlinking)), and any valid
[client-defined kind](#client-defined-items) name. The legacy shapes
`{"deletedChapters": [...]}` and `{"deletedCategories": [uid, ...]}` are still accepted and map
to `chapter` and `category` tombstones. Keys are the server's stored keys: manga
`<source id>|<manga url>`, chapters and history entries `<manga key>` + `0x1f` + `<url>`,
categories `uid:<uid>`, and the natural key for settings. A body has no header size limits, so
a batch of thousands is fine.

`at` is the user's deletion time in Unix seconds and is optional: absent or `0` means "stamp the
receipt time", as clients did before the field existed. A timed tombstone only applies when the
stored row is not newer than `at`, so a delete made at t1 but synced at t4 no longer beats a
write made at t2. The value is divided by 1000 when it is plainly in milliseconds, clamped to the
server clock (a future stamp would block the row's resurrection), and a negative one applies to
nothing. Only kinds whose live row carries a `modified_at` — manga, chapters, history,
categories and client-defined items — can supersede a deletion; the six section kinds are stored
with `modified_at = 0`, so a deletion of one still applies unconditionally. A `tracking`
deletion is not compared with any time either, see [Unlinking](#unlinking).

The submission is one transaction. A `200` means every input entry was processed, so a client
can clear the whole batch it sent: an entry whose kind is neither built-in nor a valid
client-defined name, or whose key is empty, contains a NUL byte or is longer than the kind's limit
(4096 bytes, 1024 for a client-defined kind) is acknowledged but not applied, and unknown,
already-deleted or superseded keys are no-ops, so a retry is safe. A superseded key is acknowledged but not applied:
nothing changes, it is absent from deltas (the item stays live) and it does not count in
`applied`. `acknowledged` counts every input entry before dedupe and `applied` counts only rows
that actually changed. The only `400` answers are a body that is not JSON and a missing or
invalid `X-Device-ID`, so a newer client can always clear its queue.

A tombstone is never rendered as a live item: it is listed in the delta's `deletions` instead
(the manga is still returned, with its remaining chapters), so a chapter a source removed stops
reappearing on the other devices.

Older servers have no such route and answer `404`. Clients therefore only call it when they have
pending deletions and keep a deletion pending until the call succeeds: an older server queues
it, and it is applied as soon as the server is upgraded.

## Client-defined items

A client can sync records of its own, such as TachiyomiSY's source categories, without the server
knowing the type. The server merges and tombstones them per record and never reads the payload.
Unknown top-level backup fields keep going into the single opaque `extra` item, where the last
uploader wins; a record type that needs per-record merging and deletion uses this instead.

```proto
message Backup {
  // existing fields unchanged
  repeated BackupSyncItem items = 11001;
}

message BackupSyncItem {
  string kind        = 1;
  string key         = 2;
  int64  version     = 3;
  int64  modified_at = 4;
  bytes  payload     = 5;
}
```

| Field | Meaning |
|---|---|
| `kind` | the client's name for the record type, 1 to 64 characters of `[a-z0-9._-]`, starting with a letter, and never one of the eleven built-in kind names (`manga`, `chapter`, `history`, `category`, `source`, `app_pref`, `source_pref`, `ext_store`, `saved_search`, `extra`, `tracking`) |
| `key` | unique within the kind: not empty, no NUL byte, at most 1024 bytes. It is also what `/v2/deletions` takes |
| `version` | the client's counter for the record; higher wins |
| `modified_at` | Unix seconds (a millisecond value is divided by 1000, as everywhere), the tiebreaker for equal versions |
| `payload` | opaque bytes the clients that share the kind understand; may be empty |

Namespace a kind name with a dot, for example `sy.source_category`. SyncYomi will never add a
built-in kind whose name contains a dot, so a namespaced kind can never collide with a future
built-in one. The server does not require the dot.

A request with an invalid item fails as a whole with `400` and merges nothing. The body of the
answer is `{"message": ...}` and says which problem it is without repeating the key or the payload:
a kind that is not a valid name or is one of the built-in names, an empty key, a key with a NUL
byte, a key over 1024 bytes. The message names the kind only when it consists of letters, digits,
`.`, `_` and `-`; otherwise it says `invalid kind`. The number of distinct kinds is not limited:
the server looks records up by kind and key in batches, so a request costs queries in proportion to
its keys, not to its kinds. A v1 upload or a history entry restored from the dashboard that holds
invalid items is not rejected, since there is nobody to answer: the invalid items are dropped, a
warning with their number is logged, and the rest is imported.

A key repeated in one body keeps its higher `version`, then its newer `modified_at`. The field sits
in the SyncYomi band (11000-11099) next to `deletions = 11000`, so no fork's parser reads it as
anything else. It is a known field, so it never lands in `extra`: a field 11000 or 11001 that arrives
with another wire type is dropped instead of being kept as an unknown field. Apart from the limits
above, items have no limit of their own: they count toward the request body limit and, one record
each, toward the record budget derived from it like every other repeated field.

### Merge rule

The rule for categories without the name fallback, applied per `kind` and `key`:

- unknown key: stored;
- stored copy live: the higher `version` wins; on equal `version` the newer `modified_at` wins, and
  an upload whose payload equals the stored one changes nothing; on a full tie with a different
  payload the stored copy is kept. The loser is returned to the uploading client, so the uploader
  converges on the stored copy even on a full tie;
- stored copy a tombstone: the upload wins only with a strictly higher `version` than the
  tombstoned copy. A newer `modified_at` alone, or an equal or lower `version`, leaves the tombstone
  and answers the upload with it in `deletions`. A client that deletes a record and later creates
  the same key again therefore sends a `version` above any it sent for that key before.

Client-defined kinds are not section kinds: there is no "client wins", and one device's item never
replaces another's of a different key.

### Deletions

`POST /api/sync/v2/deletions` takes a client-defined kind in `items[].kind` exactly like a built-in
kind, with the same `at` semantics as the kinds that carry a `modified_at`: a deletion applies only
when the stored copy is not newer than `at`. A key the server never stored is a no-op, and so is a
key over 1024 bytes, which is acknowledged but not applied. A tombstone
reaches the other devices in the answer's `deletions` list with the kind's name, in the delta that
follows it, and in the answer to a stale re-upload. A response without an item never means that it
was deleted.

### What an answer returns

- **Delta** (`X-Sync-Cursor` > 0, no `X-Sync-Full`): every item written after the cursor by another
  device, every tombstone of that set in `deletions`, and any item where the server copy beat the
  uploaded one. The items this device wrote are not returned, and unchanged items do not ride
  every delta (unlike categories); `X-Sync-Changed` is `true` when the answer carries one.
- **Full answer** (cursor 0 or `X-Sync-Full: true` without `X-Sync-Part`) and the snapshot: every
  live item of every client-defined kind. The full answer also lists in `deletions` each tombstone
  that won over an item of the upload, as a delta does, so a device that uploads a stale copy of a
  deleted record learns of the deletion; the snapshot has no upload and lists none.
- **Full sync in parts**: items are merged in whatever part they arrive in and a client sends them in
  part 0, like settings. Only part 0 returns the live items the body lacked and the tombstones other
  devices made after the cursor; an item or tombstone that won over an uploaded item is returned in
  the part that carried the uploaded copy.

### Capability

`GET /api/sync/v2/capabilities` lists `"items"` in `features` on a server that implements this. A
server without it keeps every unknown field in `extra` and ignores `items`, so a client checks the
feature before it sends `items` instead of its own `extra` field.

### Example: source categories

TachiyomiSY maps each source category to kind `sy.source_category` and key `uid:<uid>`, with its
own encoding of the name and the sources as `payload`. The order of the list is one more item, kind
`sy.source_category_order` and key `list`, whose payload lists the uids in display order, so a
reorder changes one record instead of every category:

```
Backup {
  items { kind: "sy.source_category"        key: "uid:7"  version: 3  modified_at: 1760000000  payload: <bytes> }
  items { kind: "sy.source_category_order"  key: "list"   version: 2  modified_at: 1760000050  payload: <bytes> }
}
```

The order item is only sent once the order differs from ascending uid, so a server can hold source
categories and no order item. The `version` of an item counts the synced changes of that
record. It is not a counter of the database row, which a reorder would also raise on rows
whose content did not change.

Deleting it on this device:

```http
POST /api/sync/v2/deletions
{"items":[{"kind":"sy.source_category","key":"uid:7","at":1760000100}]}
```

Another device's next merge answer then carries

```
Backup {
  deletions { kind: "sy.source_category"  key: "uid:7"  seq: 42  at: 1760000100 }
}
```

and it deletes its local source category 7. The server has already weighed the tombstone against
whatever the device uploaded in that request, so the device applies it without comparing times.

## Fields a client does not model

A manga, chapter or history entry that wins the merge replaces the stored one whole, except for
the two lists of a manga described in
[Lists an upload does not state](#lists-an-upload-does-not-state). A client that models only
some of the fields would so erase the others for every device. Such a client names the fields it
models, and the server keeps the rest.

```
X-Sync-Known-Fields: manga=1-9,13,14,16-18,100,101,103-106,109,111,112;chapter=1-13;history=1,2
```

- One entry per kind, separated by `;`. The kinds are `manga`, `chapter` and `history`. Send
  only kinds the server lists in its capabilities, see below: an unknown kind is a `400`.
- Each entry lists the top-level field numbers of `BackupManga`, `BackupChapter` or
  `BackupHistory` the client reads and writes: single numbers and `first-last` ranges, separated
  by `,`. Numbers run from 1 to 536870911. Spaces around the separators are allowed.
- An entry must list the fields the server reads, because the server decides by these which
  copy wins: for `manga` 1 (source), 2 (url), 106 (lastModifiedAt) and 109 (version), for
  `chapter` 1 (url), 11 (lastModifiedAt) and 12 (version), for `history` 1 (url) and
  2 (lastRead).
- Send the header on every merge request, also on each part of a full sync in parts.

The rule, for each uploaded item of a listed kind that has a stored copy which is not deleted:

- A field the header lists is taken from the upload. When the upload leaves it out, it is cleared.
- A field the header does not list is taken from the upload when the upload carries it, and
  otherwise kept from the stored copy, byte for byte.
- The categories of a manga (field 17) follow the same rule: a client that does not list 17 and
  sends none keeps the stored ones. A client that lists 17 and sends none clears them. This is
  the only way to remove a manga from every category.

The merge then runs as usual on the completed item, so the version and time rules are unchanged.
An upload at the stored version that differs from the stored copy only in fields the client did
not list counts as unchanged and is not written. This applies to manga and chapter.

A completed item larger than 1 MiB is not completed: its fields are stored as sent. The categories
of a manga are still kept.

Nothing is kept from a deleted item, and a deletion still deletes. A new item is stored as
uploaded. For a kind the header leaves out, and in a request without the header, an upload
replaces the stored copy whole, except that a manga uploaded with no categories or no tracking
keeps the stored ones, see [Lists an upload does not state](#lists-an-upload-does-not-state).

A header the server cannot read is answered with `400` and a message that names the problem,
and nothing is merged. This includes an unknown kind, a kind listed twice, an empty entry, a
number out of range, a range that runs backwards, a missing required field and the header sent
twice.

`GET /api/sync/v2/capabilities` lists `"known-fields"` in `features` on a server that implements
this, and the kinds it accepts in `"knownFields": {"kinds": ["manga", "chapter", "history"]}`. A
client sends only the kinds listed there and leaves the others out of the header.

A server without the feature ignores the header, so it is harmless to send, but that server
still replaces each item whole, lists included. A client that needs the other fields kept checks
the feature first.

What the header cannot fix: a field the client lists but models only in part. A repeated field
from which it drops entries, or a timestamp it stores with less precision, is still written in
the poorer form, because the client declared the field as its own.

## Trackers a client does not know

The tracking of a manga (field 18) is a list with one entry per tracker, identified by the
tracker id in `syncId`. Tracking has no version of its own: it travels inside the manga. From
a client without `X-Sync-Known-Trackers`, an upload that wins replaces the whole list, so a
device that has not yet received another device's new link, or that supports only some
trackers, removes links for everyone. A client that sends the header gets two rules instead:
leaving a tracker out of an upload never removes it, and an unlink is a deletion the client
states.

```
X-Sync-Known-Trackers: 1-5,7,11
```

- The tracker ids this client can store: single ids and `first-last` ranges, separated by `,`.
  Ids run from 1 to 536870911. Spaces around the separators are allowed.
- Send the header on every merge request, also on each part of a full sync in parts.
- List an id only if you store every entry you receive for it, whether or not the user is
  signed in to that tracker. The server sends a manga back to you when it holds a listed
  tracker your upload left out, on every such upload. Apply the tracking of a manga the server
  sends back, also when its version equals yours.
- The header cannot be empty: an empty value is answered with `400`. A client that stores no
  trackers, or has tracking sync off, does not send it.
- This header only concerns tracking. To keep other fields you do not model, also send
  `X-Sync-Known-Fields`. Whether that header lists 18 makes no difference once this one is sent.

### Adding and changing

For each uploaded manga that has a stored copy which is not deleted, the tracking of the
completed manga is:

- every entry the upload carries, and
- every stored entry whose tracker the upload does not carry, byte for byte, listed or not.

So an upload adds a tracker or replaces its entry, and never removes one by leaving it out. A
manga uploaded without any tracking keeps all of it. A device that uploads a manga before it has
received another device's link can no longer remove that link.

When the stored copy holds a tracker you list and your upload left it out, the answer carries
that manga so you receive the entry. Entries keep their stored order and new ones follow, so a
client that sends back the trackers it received, in any order, produces the stored list again.
The merge then runs as usual on the completed manga: an upload at the stored version that
differs only by trackers it left out, or only by the order of the list, counts as unchanged and
is not written.

Two devices that change the same tracker's entry are not merged field by field. The manga copy
that wins the merge carries its entry for each tracker it uploads.

### Unlinking

A client that unlinks a tracker reports it to `POST /api/sync/v2/deletions`, before its merge,
like any other deletion. The order matters. If the deletions call fails and the client merges
anyway, the answer sends the manga back with the tracker and a restore adds it again; the
unlinking device is exempt from the stale check, so its next upload links the tracker for
every device. Do not merge while an unlink is pending, or apply your pending unlinks again
after you restore an answer.

```json
{"items": [{"kind": "tracking", "key": "<manga key>\u001f<tracker id>", "at": 1700000000}]}
```

The key is the manga key (`<source id>|<manga url>`), the byte `0x1f`, and the tracker id in
decimal without a sign or leading zeros. `at` is when the user unlinked, in Unix seconds; the
server uses its own clock when it is missing, zero or negative.

- The server removes that tracker's entries from the stored manga and keeps the deletion.
- Nothing happens when the manga is not stored or is deleted, when it holds no entry for that
  tracker, or when the key is not of this form. Such an entry is acknowledged and not applied.
  A key can only name a manga of the API key the request is made with.
- Every other device receives the deletion in the `deletions` list of its next answer, with
  kind `tracking`, the same key and `at`. It removes its local entry for that tracker, then
  applies the manga from the same answer. A delta lists the deletions made since the cursor. A
  full sync and a part list the deletion when the upload carried the unlinked entry, which is
  the only case in which the device still holds it.
- A deletion is not listed for a tracker the stored manga holds again. The device then gets
  the manga with the new entry instead.
- A client splits the key at the last `0x1f`, and ignores a `tracking` deletion for a manga it
  does not hold.
- A client that does not know the kind `tracking` must skip it, as it must skip the deletion
  of a client-defined kind it does not know. It keeps its entry, and if it sends
  `X-Sync-Known-Trackers` without handling unlinks it will link the tracker again with its next
  upload. Do not send the header without handling `tracking` deletions.

### Linking again

An unlink does not block the tracker for ever. The server decides by the cursor of the request
whether an uploaded entry for an unlinked tracker is a stale copy or a new link:

- The upload's `X-Sync-Cursor` is older than the unlink: the device has not received it, so
  the entry is a stale copy. It is dropped from the upload and the deletion is listed in the
  answer. A newer manga version or modified time does not change this. A cursor ahead of the
  server counts as 0.
- The cursor is at or past the unlink: the device has received it, so the entry is a new link.
  It is stored and reaches the other devices with the manga.
- The device that reported the unlink can always link again, whatever its cursor.

### Limits

Tracker entries carry no time, so these cases remain:

- An unlink removes the tracker whatever the age of the link. `at` is stored and delivered but
  not compared, so a late unlink removes a newer link made on another device. The rule clients
  use for other kinds, "skip the deletion when the local row is newer than `at`", does not
  apply to `tracking`.
- A device that syncs with cursor 0 (a first sync, a reinstall, a full resync) has every
  tracker that was unlinked and not linked again dropped from its upload, and is told so in
  the answer. Its user may link again. The same holds once for a device whose user links a
  tracker that another device unlinked before this device has synced.
- An unlink that finds nothing leaves no deletion behind. A device that still holds the entry
  links it for everyone with its next upload.
- A device past the unlink that still holds the entry, because it failed to apply the deletion
  or skips the kind, links the tracker again when it uploads the manga at a higher version.
- The device that unlinked links the tracker again when it is restored from a local backup made
  before the unlink.
- A client that does not send `X-Sync-Known-Trackers` is not checked against unlinks. Its
  uploaded list replaces the stored one, so it can bring an unlinked tracker back.

### Edge cases

- An entry without a tracker id, or with id 0 or a negative id, belongs to a tracker no client
  can list or unlink. A stored one is kept unless the upload carries an entry with the same id.
- Entries that share a tracker id are never merged into one and never multiplied. The upload's
  are all stored, placed together. Stored ones are all kept when the upload leaves the tracker
  out and all replaced when it carries that tracker. An unlink removes all of them.
- A stored or uploaded manga whose tracking cannot be read is not completed: the upload is
  stored as sent. The same holds for a completed manga larger than 1 MiB.

Nothing is kept from a deleted manga, a deletion still deletes, and a new manga is stored as
uploaded. A header the server cannot read is answered with `400` and a message that names the
problem, and nothing is merged; this includes the header sent twice.

### Capability

`GET /api/sync/v2/capabilities` lists `"tracker-unlinks"` in `features` on a server that does
all of the above. Send `X-Sync-Known-Trackers`, upload tracking and report unlinks only when the
feature is listed. A server without it ignores the header and replaces the list whole, and it
does not apply a `tracking` deletion. On such a server a client that supports only some
trackers names `manga` without 18 in `X-Sync-Known-Fields` and uploads no tracking, which needs
a server that lists `known-fields` or `keeps-unstated-lists`.

What this cannot fix: a client that stores a tracker but not every field of its entry still
writes its poorer entry for that tracker, a stale score for example. The client fixes that by
adopting the entry it receives before it uploads its own.

## Lists an upload does not state

A manga has two lists: its categories (field 17) and its tracking (field 18). Protobuf cannot
tell an empty list from one that was left out, so a manga uploaded without categories could mean
"this manga has none" or "this client says nothing about categories". A device with category or
tracking sync turned off, an older build and a v1 upload all send the second and do not mean the
first. The server therefore reads a missing list as "not stated" unless the client claims it.

For an uploaded manga that has a stored copy which is not deleted:

- An upload that carries categories replaces the stored ones. The same holds for tracking.
- An upload that carries no categories keeps the stored ones, unless `X-Sync-Known-Fields` lists
  17 for `manga`. Then they are cleared.
- An upload that carries no tracking keeps the stored tracking, unless `X-Sync-Known-Fields`
  lists 18 for `manga` and the request carries no `X-Sync-Known-Trackers`. Then it is cleared.
  With `X-Sync-Known-Trackers` it is always kept, see
  [Trackers a client does not know](#trackers-a-client-does-not-know).

So without `X-Sync-Known-Fields`, an upload replaces the stored copy whole, except that a manga
uploaded with no categories or no tracking keeps the stored ones. To remove a manga from every
category, send `X-Sync-Known-Fields` listing 17. To remove a tracker, report an unlink, see
[Unlinking](#unlinking).

A client without the header can therefore no longer remove a manga from every category or
unlink its last tracker. The server does not tell the uploader that it kept a list: the stored
list comes back with the next full sync, or when another device changes that manga. A completed
manga larger than 1 MiB, or one whose stored copy cannot be read, is stored as sent.

Every other field is unaffected: a scalar the upload leaves out is cleared, as it must be for a
client that models everything. A new manga and one that replaces a deleted copy are stored as
uploaded. The rule holds in a delta, a full sync, a full sync in parts and for a v1 upload when
the server imports it. A restored backup replaces the library and is stored as it is.

`GET /api/sync/v2/capabilities` lists `"keeps-unstated-lists"` in `features` on a server that
does this. A server without it clears the categories and tracking of a manga uploaded without
them. A client that starts treating "no categories" from the server as a removal, or that
uploads manga with a list left out on purpose, checks the feature first.

## Merge rules

```mermaid
flowchart TD
    I[item in request] --> K{known on server?}
    K -- no --> INS[insert]
    K -- yes --> V{client version vs server version}
    V -- higher --> W[client copy wins]
    V -- equal --> KEEP[server keeps, nothing returned]
    V -- lower --> R[server copy returned to client]
    T[category uid in X-Sync-Deleted-Categories] --> TB[tombstone]
    C[chapter key in /v2/deletions] --> TB
    TB --> RES{client copy newer?}
    RES -- yes --> RESURRECT[resurrect]
    RES -- no --> STAY[stays deleted, dropped from responses]
```

- Manga are keyed by `source|url`, chapters by their url within the manga, categories by
  `uid` (falling back to name for uid-less categories). Category membership is stored as
  references to categories, so it survives different category orders on different devices.
- A chapter key is `<source id>|<manga url>` + `0x1f` + `<chapter url>`, sent to
  `POST /api/sync/v2/deletions` as a raw string (JSON-escaped). A chapter tombstone is dropped
  from every response (the manga is still returned, with its remaining chapters), so a chapter a
  source removed stops reappearing on the other devices.
- A tombstone records its deletion time, and only yields to a genuinely newer copy: a higher
  `version` (an edit after the delete), or, for manga, chapters and history entries, a timestamp
  in seconds after that time. A manga or chapter the source drops and later re-adds comes back
  this way: the client re-inserts it at `version = 1` and stamps `last_modified_at`, which beats
  the tombstone. A history entry has no version, only `last_read`.
- A category tombstone only yields to a higher `version`: categories ride every upload, so a
  device that has not applied the delete yet resends its copy unchanged.
- `version` is only ever set by the clients (their SQL triggers bump it on meaningful
  changes); the server stores the winning copy and never bumps it.
- Reading history is merged per chapter, apart from its manga: reading never bumps the manga's
  `version`, so history inside the manga would be dropped as an unchanged copy. Entries have no
  version; the later `last_read` wins.
- Un-favouriting is a normal versioned change (`favorite=false` inside the manga), not a
  deletion.
- Client-defined items follow the category rule without the name fallback, except that on a full
  tie with a different payload the server copy is returned, see
  [Client-defined items](#client-defined-items).
- Settings (sources, preferences, source preferences, extension repos, saved searches) have
  no version: the client copy wins. A deleted setting comes back only when the client sends a
  different payload; a byte-identical upload from a stale device stays deleted.
- A source uploaded with an empty or blank name is never stored: it neither adds a source nor
  replaces a named one. An answer lists an unnamed source for every manga source the server has
  no name for, and a client that sends that entry back, or has no extension for the source,
  cannot erase the name another device stored. A client that uploads an unnamed source in a
  part is not sent the stored name in that part's answer; it gets it from a sync without parts.
- Every write gets the key's next `seq`; the cursor is the current `seq`. "Changed since
  cursor" is a single indexed query.

## Idempotency and concurrency

- Retrying a request is safe: identical items produce no writes and the cursor does not move,
  and `/v2/deletions` tombstones are idempotent.
- A request waits for its API key's lock only while the client is connected. Once it has
  started, a merge, deletion or v1 upload whose client disconnected (clients give up after 30
  s) still commits: the server finishes the write after the connection is gone, bounded by a
  10 minute timeout. A request whose client left while it was queued gives up without writing. The client never sees that response, so it retries with its old cursor. The
  server finds the same content already stored and answers with the same delta and cursor.
- Merges for one API key run one at a time (in-process lock plus a row lock on Postgres).
  A merge reads and merges against a read snapshot, takes the database write lock only to
  write the result and builds its response from a read after the commit, so a large full
  sync does not block other keys' writes. If another instance wrote in between (Postgres), the
  merge is computed again inside the write transaction.
- A cursor ahead of the server's (database restored from an older backup) is treated as 0
  and `X-Sync-Full-Requested` is returned.

## Protocol v1 on a v2 server

> **Deprecated: protocol v1.** `GET`/`PUT /api/sync/content` is deprecated in SyncYomi 1.9.0
> and will be removed in 2.0. Sync history and live sync progress need v2: syncs made with v1
> are not recorded.

`PUT /api/sync/content` stores the uploaded bytes verbatim as the key's raw blob and imports
them into the item store on a best-effort basis (as a full request from a device called
`legacy`; a payload that does not decode is stored and served anyway). `GET` echoes the raw
blob byte-for-byte under its `uuid=` etag while no other device has written since, and only
then falls back to a render of the item store (`seq=` etag). `If-Match`/`If-None-Match`
keep working across both etag forms.

Consequences for v1 clients:

- Two v1 devices exchange exactly the bytes they upload, like on a pre-1.3 server: their
  client-side merge stays authoritative between them.
- Once a v2 device writes on the same key, the next v1 `GET` receives a server render
  containing both sides; the following v1 upload resumes the echo. A merge does not render
  that backup: it is produced when the `GET` (or a v2 snapshot) asks for it, and by a
  background snapshot at most every 15 minutes per key after a change, and each render
  adds a history entry.
- Category deletions made on a v1 client propagate to other v1 clients through the blob but
  not into the item store (no tombstone); deleting the category on a v2 client does.
- Every v1 response carries `Deprecation: true`; the web UI marks such devices as *legacy*.
