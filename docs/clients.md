# Client guide

What a client (TachiyomiSY, Komikku, Suwayomi-Server, …) has to do to use SyncYomi, and how
the combinations behave.

## Compatibility

| Client                                | Server < 1.3                                | Server ≥ 1.6                                        |
| ------------------------------------- | ------------------------------------------- | --------------------------------------------------- |
| v1 client (`GET`/`PUT /sync/content`) | works, client-side merge                    | works, client-side merge (blob echo), deprecated    |
| v2 client                             | falls back to v1 (capabilities returns 404) | v2                                                  |

> **Deprecated: protocol v1.** The v1 endpoints (`GET`/`PUT /sync/content`) are deprecated in
> SyncYomi 1.9.0 and will be removed in 2.0. The web UI tells people to update apps that still
> use them, and sync history and live sync progress need v2.

A library can be shared by v1 and v2 clients at the same time. Between v1 clients the server
echoes the uploaded bytes verbatim, so their client-side merge behaves exactly as on old
servers; only when a v2 device writes on the same key does a v1 `GET` receive a
server-rendered backup — that is the one case where the zero-default warning below matters.

## Implementing v2

1. **Probe once**: `GET /api/sync/v2/capabilities` with `X-API-Token`. 200 → use v2; 404 →
   keep using v1. Re-probe when the host changes.
2. **Identify the device**: generate a UUID once and send it as `X-Device-ID` on every
   request; send a human-readable `X-Device-Name` too. Also send `X-App-Name` and
   `X-App-Version` (optional) so the web UI can show which app the device runs, for example
   `X-App-Name: TachiyomiSY` and `X-App-Version: 1.12.0`. The server trims them, drops control
   characters and keeps at most 64 characters; leave them out when unknown. The device's
   display name in the web UI is set by the user and is never overwritten by these headers.
3. **Build the upload**: the same backup you already produce for v1, restricted to
   - manga modified since your last successful upload (their own `last_modified_at` or
     `version` — your own clock is reliable for your own writes), each with only the chapters
     modified since then,
   - all categories,
   - settings sections only when they changed (or always; they are small).

   Send the whole library with `X-Sync-Full: true` on the first sync, when your cursor is 0,
   when the last response carried `X-Sync-Full-Requested`, and occasionally (once a day) as a
   safety net.

   Stream the upload rather than encoding the whole backup into one buffer: write each manga
   as its own `backup_manga` field record, then the rest of the backup, gzip the stream and
   send it chunked with `Content-Encoding: gzip`. Encoding a large library into a single byte
   array is what runs Android clients out of memory.

4. **Track deletions**: when the user deletes a category, remember its `uid` and send the
   pending uids in `X-Sync-Deleted-Categories`; clear them after a 200.
   When a source drops chapters, report the chapter keys (see
   [sync-protocol-v2.md](sync-protocol-v2.md)) to `POST /api/sync/v2/deletions` before the merge
   and clear the keys you sent after a 200. Only call it when there are pending keys: an older
   server answers 404, which must **keep** the keys pending so they are applied once the server
   is upgraded — never clear them on a failure. A capabilities response that lists `deletions`
   confirms the route, so a client can call it directly instead of relying on the 404.
   Send each deletion's action time as `at` (Unix seconds): without it the server stamps the
   receipt time, so a delete made before another device's later write can still beat it.
   A client with record types of its own (TachiyomiSY's source categories, say) can sync them as
   [client-defined items](sync-protocol-v2.md#client-defined-items) in `Backup.items`, one entry
   per record under a kind name it chooses (namespaced with a dot, such as `sy.source_category`;
   keys up to 1024 bytes), once the capabilities list
   `items` in `features`. Report their deletions to `POST /api/sync/v2/deletions` with the same
   `kind` and `key`, send the records in part 0 of a full sync in parts, and give a record that is
   created again after a deletion a `version` above every one it sent before.

5. **`POST /api/sync/v2/merge`** with `X-Sync-Cursor` = the cursor from the last response.
   Do **not** run a local merge on the response.
   A client that handles only some fields of a manga, chapter or history entry (Suwayomi, for
   example) also sends `X-Sync-Known-Fields` with the field numbers it handles, on every merge
   and every part. The server then keeps the other fields of the stored copy instead of erasing
   them, see [Fields a client does not model](sync-protocol-v2.md#fields-a-client-does-not-model).
   Send it once the capabilities list `known-fields` in `features`, and only for the kinds in
   `knownFields.kinds`: another kind is answered with `400`. List a field only if you keep it
   complete. The header is not needed by a client that reads and writes every field of these
   messages, and returns the ones it does not recognise unchanged.
   A client that syncs tracking sends `X-Sync-Known-Trackers` with the tracker ids it can
   store, once the capabilities list `tracker-unlinks`, see
   [Trackers a client does not know](sync-protocol-v2.md#trackers-a-client-does-not-know). With
   this header:
   - Leaving a tracker out of an uploaded manga never removes it. The server keeps every stored
     tracker the upload does not carry, so you do not need the server's complete tracking
     before you upload.
   - When the user unlinks a tracker, remember the manga key and tracker id and report it to
     `POST /api/sync/v2/deletions` as kind `tracking`, key `<manga key>` + `0x1f` +
     `<tracker id>`, with the time as `at`. Keep it pending until a 200, like any deletion.
     Do not merge while an unlink is pending, or apply your pending unlinks again after you
     restore an answer: otherwise the restore adds the tracker back and your next upload links
     it for every device.
   - When an answer lists a deletion of kind `tracking`, remove your local entry for that
     tracker on that manga, then apply the manga from the same answer. Split the key at the
     last `0x1f`, ignore a manga you do not hold, and do not compare `at` with anything.
   - List a tracker only if you store every entry you receive for it. The server sends a manga
     back when it holds a listed tracker your upload left out. Apply its tracking also when the
     version equals yours.
   The header cannot be empty. A client that stores no trackers, or has tracking sync off, does
   not send it. This header only concerns tracking. To keep other fields you do not model, also
   send `X-Sync-Known-Fields`.
   A manga uploaded without categories keeps the categories the server holds, and one uploaded
   without tracking keeps the stored tracking, once the capabilities list
   `keeps-unstated-lists`: see
   [Lists an upload does not state](sync-protocol-v2.md#lists-an-upload-does-not-state). So a
   device with category or tracking sync turned off simply leaves the list out. To remove a manga
   from every category, send `X-Sync-Known-Fields` listing 17 and upload the manga without
   categories. To remove a tracker, send `X-Sync-Known-Trackers` and report an explicit unlink;
   a client that does not send that header removes all tracking by listing 18 in
   `X-Sync-Known-Fields` and uploading the manga without tracking. Without these headers
   neither removal reaches the server, and the server does not say that it kept the list. A
   server without the feature clears the list instead, so check the feature before you rely on
   either.
6. **Apply the response**: if `X-Sync-Changed` is `false`, record success and stop. Otherwise
   apply the `deletions` list (delete the local row for each `kind`/`key` unless it is newer
   than the tombstone's `at`; a manga takes its chapters and history with it), restore the
   response with your normal upsert restore, delete local categories that are absent from the
   response's category list, and store the new `X-Sync-Cursor`.
7. **Report** `POST /api/sync/event` as before.

Keep the v1 code path for old servers; it is unchanged.

A source you have no name for (no extension installed, or an entry the server sent without a
name) can be uploaded as it is or left out: the server ignores a source with an empty name and
keeps the name another device stored.

Give every scalar field of our backup models a default (`0`, `""`, `false`): protobuf
omits zero values, and other clients (Suwayomi) never send them, so a model that requires
them fails to decode a library that originated elsewhere.

### TachiyomiSY specifics

- `SyncPreferences`: add `syncCursor` (Long), `serverSupportsV2` (unknown/yes/no, reset when
  the host changes), `pendingDeletedCategoryUids` (String set), `lastPushedAt` (Long).
- Category deletion (`DeleteCategory` interactor): add the `uid` to
  `pendingDeletedCategoryUids` when sync is enabled.
- `SyncYomiSyncService.doSync`: probe, then either the existing v1 flow or the v2 request; in
  v2 skip `mergeSyncData`.
- `SyncManager.syncData`: on v2 skip the "first sync, don't restore" branch and the "no data
  found on remote server" check; skip the restore when `X-Sync-Changed` is `false`; keep
  `filterFavoritesAndNonFavorites`, `updateNonFavorites` and the category delete-by-absence.
- Send `X-Device-ID`/`X-Device-Name` (and optionally `X-App-Name`/`X-App-Version`) on v1 requests as well; the web UI then shows the device.

### Suwayomi-Server specifics

Same shape as TachiyomiSY: `global/impl/sync/SyncYomiSyncService.kt` (probe, v2 request,
skip `mergeSyncData`), `global/impl/sync/SyncManager.kt` (skip restore when unchanged, drop
the first-sync branch), `Category.removeCategory` (remember the uid), preferences in the
`sync` `SharedPreferences` (`sync_cursor`, `server_supports_v2`,
`pending_deleted_category_uids`, `device_id`, `last_pushed_at`).
