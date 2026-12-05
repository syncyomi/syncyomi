# SyncYomi E2E suite

End-to-end tests for sync protocol v2 across real clients: two Android
TachiyomiSY apps on headless emulators, and Suwayomi-Server, all talking to a
real SyncYomi server booted from this repo.

## Requirements

- Linux with KVM (`/dev/kvm` accessible)
- Android SDK at `~/Android/Sdk` (or `$ANDROID_SDK_ROOT`) with cmdline-tools
- Go, JDK 17+ (Maestro), `adb` on PATH
- A TachiyomiSY debug APK (`./gradlew :app:assembleDebug` in that repo)
  - JitPack no longer serves `FlexibleAdapter:c8013533`; on a cold Gradle cache add
    `--init-script <syncyomi>/e2e/gradle/fallback-repo.init.gradle.kts` with
    `SYNCYOMI_M2_FALLBACK=<syncyomi>/e2e/gradle/m2` (what CI does)
- For S31–S32, a TachiyomiSY build that carries the history tombstone's action time
  (jobobby04/TachiyomiSY#1691): `E2E_TACHIYOMI_REF` — and the `tachiyomi_ref` dispatch input — must
  point at a ref with it. S30 needs only the server.
- For S33–S34 to run rather than skip: TachiyomiSY and Suwayomi-Server builds with full sync in
  parts (and, for Suwayomi, the server's `deletions` list), see the dispatch command under
  [Full sync in parts](#full-sync-in-parts-s33-s34)
- For Suwayomi scenarios: a Suwayomi-Server shadowJar (`./gradlew :server:shadowJar`)

## Setup (once)

```sh
e2e/scripts/setup-env.sh   # emulator + system image + AVDs + Maestro
e2e/scripts/doctor.sh      # verify everything
```

## Run

```sh
e2e/scripts/run-e2e.sh                          # whole suite
e2e/scripts/run-e2e.sh -run TestS1              # one scenario
e2e/scripts/run-e2e.sh -run 'TestS1_|TestS2_'   # a subset (one CI shard, say)
```

Env vars:

| Var | Default | Meaning |
|---|---|---|
| `E2E_TACHIYOMI_APK` | `~/projects/TachiyomiSY/app/build/outputs/apk/debug/app-x86_64-debug.apk` | APK under test |
| `E2E_SUWAYOMI_JAR` | unset | Suwayomi shadowJar (Suwayomi scenarios skip without it) |
| `E2E_REQUIRE_PARTS` | unset | `1` fails S33–S35 instead of skipping them when the client sends no parts; S35 also fails when the server suggests fewer than two parts for the uploaded library |
| `E2E_REQUIRE_ITEMS` | unset | `1` fails S36 instead of skipping it when the client uploads no items. In CI the dispatch input `require_items` or the repository variable of the same name sets it |
| `E2E_REAL_BACKUP` | unset | Path of a private `.tachibk`; S35 syncs it and skips without it |
| `E2E_EMULATOR_PORT_A`, `E2E_EMULATOR_PORT_B` | `5554`, `5556` | Console ports of `syncE2E-a` and `syncE2E-b` (serials `emulator-<port>`); even, 5554–5682, different from each other. Set them when another emulator already holds a default |
| `E2E_KEEP` | unset | `1` leaves emulators running after the suite for debugging |

## How it works

- `harness/` — Go orchestration: boots the server (fresh data dir, HTTP
  onboarding, generated API key), two AVDs (`syncE2E-a/b`, headless), installs
  the APK, seeds sync settings by writing the app's SharedPreferences via
  `adb run-as` (host is `http://10.0.2.2:<port>`, the emulator's alias for the host's
  loopback; the SyncYomi server and Suwayomi listen on `127.0.0.1` only, so nothing else on
  the network can reach them), and asserts on three oracles: the decoded `/api/sync/v2/snapshot`
  protobuf, the pulled `tachiyomi.db`, and Suwayomi's GraphQL API.
- Library seeding goes **through the sync protocol**: a `SyntheticClient` in the
  harness pushes a generated fixture backup to the server via `/api/sync/v2/merge`,
  and the device pulls it on its first sync. Divergent per-device state (for merge
  scenarios) is staged against throwaway servers on ports 8791/8792 before the
  devices are re-pointed at the main server. In-app backup restore is covered by
  S28 only: `PushBackup` stages the file in the app's cache, since scoped storage
  denies the app a `file://` path on shared storage.
- A deletion may carry the client's action time as `at`, in Unix seconds. The server applies it only
  to a row it is not older than (an equal second applies, a newer row is left alone) and answers `200`
  with `applied: 0` when it declines one — a decline is still an acknowledgement, so the client clears
  its queue instead of retrying. A delta reports that action time for the tombstones it carries, or the
  server's receipt time when the client sent none. S31 gates on the removal's row appearing in the
  device's `pending_history_deletion` table, which the client writes in the same transaction as the
  removal, and reads the action time from its `removed_at_ms` column.
- The client's own "keep a local read that is newer than the tombstone's second" branch is **not**
  covered end to end yet: no scenario produces a tombstone older than a read the device already holds
  (the device cannot originate a history read without the reader, and the server declines a tombstone
  older than its own row, so nothing reaches a device). It would be built on the in-app restore path
  S28 already drives (`PushBackup` stages a file and the restore writes history rows); until then it
  stays covered by the client's `HistoryDeletionTest`, and the E2E suite covers the equal-second rule
  (S32) and the server's decline (S30, S32).
- Sync triggers: the debug-only `SyncTriggerReceiver` broadcast
  (`<pkg>.TRIGGER_SYNC`, debug source set of TachiyomiSY) for most scenarios;
  S1 exercises the real "Sync now" settings UI via Maestro once per run.
- `flows/` — the few Maestro UI flows that can't be replaced by adb.
- `scenarios/` — the tests (`//go:build e2e`), one fresh server per test,
  emulators booted once per run.
- `scenarios/v1/` — the v1 protocol suite (`//go:build e2e_v1`): server only, no
  emulators, run with `scripts/run-e2e-v1.sh`. Its clients carry the forks' 10 s timeout.
- Before every device sync the harness asks the device to fetch the server's
  `/api/healthz/liveness` over `nc` on `10.0.2.2`. If the guest has lost its
  route to the host it waits, then toggles Wi-Fi, then airplane mode, logging
  each step; a refused connection fails at once, since only the server is
  missing. The app swallows a failed sync (it posts "Syncing library failed"
  and the job reports success), so the harness also watches that notification:
  a `Failed to connect to …` means the request never reached the server, so
  the sync is retried (force-stop, check the host again, trigger again, three
  attempts in all). Any other failure is fatal, since the merge may have landed.
- Each emulator streams its whole logcat, from boot, into
  `artifacts/<run>/emulator-<avd>-logcat.txt`. With `E2E_REAL_BACKUP` set it captures no
  logcat at all. Failures also dump logcat,
  prefs, the device's network state (`network-<avd>.txt`: addresses, rules,
  routes, Wi-Fi and connectivity state), server snapshot/devices, the host adb
  server log and `adb devices -l` into `artifacts/<run>/<test>/`.
- Maestro output lands in `artifacts/<run>/maestro/<flow>-<avd>/attempt-N/`
  (transcript in `maestro.log`, per-step status, screenshots and hierarchies
  under `.maestro/`). The verdict is read from Maestro's `commands.json`, not
  the exit status. A failure at or before `launchApp` is retried up to three
  times once the device answers again; a failure after `launchApp` is never
  retried.
- Every `launchApp` in `flows/` carries `permissions: {}`. Maestro's default
  (`all: allow`) pulls the installed APK off the device over adb `sync:` to read
  its manifest, and that pull kills the emulator's adb transport about half the
  time ("device offline" on the next command). The APK is installed with `-g`
  and the harness grants what the flows need, so there is nothing for Maestro
  to grant.

## Scenarios

| Test | What it proves |
|---|---|
| S1 pairing (UI) | Two devices pair with a seeded server through the real "Sync now" settings UI |
| S2 bidirectional merge | Disjoint libraries staged on separate servers converge to the union |
| S3 read progress | Mark-as-read via the real UI reaches the server and the other device, and re-syncs don't regress it |
| S4 category tombstone | `X-Sync-Deleted-Categories` removes the category everywhere with no resurrection |
| S5 conflict | Concurrent chapter-read (device) and category-move (remote, higher version) both survive |
| S6 stale cursor | A device several generations behind converges without duplicates |
| S7 Android⇄Suwayomi | Both directions through the server, asserted via Suwayomi GraphQL |
| S8 soak (skipped with `-short`) | The scrubbed real-library fixture stays byte-stable across repeated syncs |
| S10 category rename (UI) | A rename keeps the category uid, doesn't duplicate, and reaches the other device |
| S11 category reorder | A remote position swap lands on the device and survives its next push |
| S12 create + assign (UI) | A category created and populated through the real UI reaches server and peer |
| S13 device tombstone (UI) | Deleting a category on-device sends `X-Sync-Deleted-Categories`; no resurrection |
| S14 Suwayomi core convergence | Suwayomi applies read progress, category rename/membership and tombstones, and pushes its own edits back |
| S15 cross-platform deep sync | Android UI edits (read + category assign) reach Suwayomi; Suwayomi edits come back to Android |
| S16 category identity | Independent restores with divergent UIDs merge by category name with no duplication and preserve manga category assignments |
| S17 restore echo | Applying server data is not re-uploaded as a local change: a sync with no user changes writes nothing to the server and stamps no rows |
| S18 one change, one write | One user change costs exactly one server write; the peer's follow-up syncs write nothing and skip the restore pass |
| S19 Suwayomi restore echo | The same contract across Suwayomi and Android, in both directions |
| S20 streamed large library | 3600 manga × 60 chapters sent as a chunked, gzipped stream of one manga record at a time (v2 merge and v1 PUT) land intact, and a streamed delta adds no duplicates |
| S21 device large library first push | A device holding the scrubbed real library pushes all of it to an empty server on its first sync |
| S22 Suwayomi large library first push | Suwayomi, running under a small heap, imports a large library and pushes all of it to an empty server on its first sync |
| S23 Suwayomi large library restore | Suwayomi, running under a small heap, restores a large library from a seeded server |
| S24 history without manga change | Reading history sent with an unchanged manga reaches the server and both devices |
| S25 library removal (UI) | Removing a manga on-device reaches the server and the peer, and a stale full upload does not bring it back |
| S26 unread (UI) | Marking read chapters unread on-device reaches the server and the peer |
| S27 Suwayomi library removal | Removing a manga in Suwayomi reaches the server and Android |
| S28 Mihon backup restore | A backup with only Mihon fields restores twice through the in-app restore without duplicates, keeping read state, history and non-library entries out of the library |
| S29 unified tombstones | Canonical /api/sync/v2/deletions for chapter, manga, category and section kinds plus the legacy chapter shape, validation/no-op seq, the explicit deletions list a delta carries, and kind-specific resurrection |
| S30 tombstone action time | A deletion's `at` decides whether it applies: older than the row it names it is declined, at the row's own second it applies, and the delta reports that action time |
| S31 history tombstone (UI) | Clearing history on-device queues a `history` tombstone stamped with the removal's own second, reaches the server, and the peer loses the entry — with no resurrection, no unmarking of read chapters and the queue cleared on the acknowledgement |
| S32 second granularity | The client applies a history tombstone on whole seconds, so a read 900 ms inside the tombstone's second goes; a deletion older than a newer read is declined by the server, so no device is ever told and the read survives on the server and on both devices |
| S33 devices, full sync in parts | A device holding 12,000 chapters pushes its first sync to an empty server as at least two `X-Sync-Part` merges covering every index, so the server holds the whole library; a second, empty device pulls it in the part count the server suggests |
| S34 Suwayomi, full sync in parts | Suwayomi pulls the same library in the suggested part count and converges to it; then a manga removed from the library and a category deleted on the device reach the server's delta (its `deletions` list carries the category) and Suwayomi |
| S35 real backup (opt-in) | A real user backup restored on a device syncs to a fresh server in parts, a second empty device and Suwayomi receive the same library, and a sync with no changes is a delta |
| S36 source categories as items (UI) | TachiyomiSY source categories sync as client-defined items between two devices: create, assign a source, rename, reorder and delete each reach the peer, the server holds the `sy.source_category` items and the deletion, nothing comes back, and two devices that create the same name end with one |

v1 suite (`scenarios/v1/`, server only):

| Test | What it proves |
|---|---|
| V1 echo round trip | A v1 push comes back byte-identical with a `uuid=` etag; If-None-Match 304s; gzip uploads land |
| V1 two devices | Two v1 devices exchange state through the blob; If-Match rejects a stale upload |
| V1 legacy upgrade | A pre-1.3 `sync_data` row is served verbatim after upgrade, decodable or not |
| V1 mixed fleet | A v2 write invalidates the echo (v1 gets a render with both sides); the next v1 upload resumes it |
| V1 garbage tolerated | An undecodable upload is accepted and echoed, and a later valid one replaces it |
| V1 large library | 3600 manga × 60 chapters: PUT, GET, second PUT and the post-v2 render all answer inside 10 s |
| V1 responsive while locked | With the write lock held for 8 s, v1 GET/304/event answer within 2 s; their bookkeeping lands afterwards |
| V1 responsive during import | While a v2 full merge imports the pending upload, v1 GET and event answer within 3 s every round |

### Full sync in parts (S33, S34)

The server logs one `merged` line per merge, with `part` and `parts` fields when the request
carried `X-Sync-Part`. The harness reads those lines from the server's log
(`SyncServer.PartMerges`), keeps the ones of the device that synced (`PartMergesOf`, the device id
comes back from the sync) and `PartCoverage` checks that they used one count and merged every
index at least once, since a part may be retried; `SyncServer.Capabilities` reads the features and
the suggested part count.

The library is `E2E Parts`: 400 manga with 30 chapters, 12,000 in all. A client sends more than
one part only when the server suggests it or its own library holds more than 10,000 chapters to
sync, so the fixture stays just above that line. S33 builds it on a device the way S21 does
(staging server, device restore, repoint to the main server). S34 seeds the main server with the
synthetic client and has Suwayomi pull it first. The `remove_from_library` flow long-presses a
title Maestro must find on screen, and the device lists this library by title as text, last
first, so S34 removes the title that sorts last (`E2E Parts 99`, which comes after `400`); manga
01 is the last of the 400.

When a client sent no part merge, a scenario skips with a message, so the suite stays green on
the default repository variables. With `E2E_REQUIRE_PARTS=1` it fails instead: the dispatch
input `require_parts`, or the repository variable `E2E_REQUIRE_PARTS` (`true` or `1`), sets it
in CI, so a dispatch aimed at the fork branches cannot pass by skipping. A client that sends
parts but gets one wrong fails either way. The skip cannot be decided before S33's staging
restore, because only a sync shows whether the client sends parts.

What S34 proves about `deletions`: the server's delta from the cursor before the device's removals
carries the category tombstone (`uid:<uid>`), and the removed manga arrives either un-favourited
or as a manga tombstone, since the client has both ways to report a library removal and either is
accepted. A category tombstone is also visible through the complete category list, so Suwayomi
losing the category does not isolate its handling of `deletions`. Only a manga tombstone (or a
setting tombstone such as a saved search) is visible through that list alone, and no Maestro flow
can choose which form the client sends, so S34 shows Suwayomi converging on the device's removals
and pins the list only when the client sends the manga tombstone.

To run the suite against the clients that carry the feature:

```sh
gh workflow run e2e.yml --ref <syncyomi branch> \
  -f tachiyomi_repo=syncyomi/TachiyomiSY -f tachiyomi_ref=feat/syncyomi-full-sync-parts \
  -f suwayomi_repo=syncyomi/Suwayomi-Server -f suwayomi_ref=feat/syncyomi-full-sync-parts \
  -f require_parts=true
```

### A real backup (S35)

S35 syncs your own backup, to show that a real library gets through a full sync in parts on
every client. It skips unless `E2E_REAL_BACKUP` names a `.tachibk` file, so it costs nothing in
CI, which never sets it; it sits in the `categories` shard only because `shards.sh` wants every
scenario in one.

A backup carries the app's settings, including the sync host and API key, and restoring one
overwrites the settings the harness seeded. So the scenario restores a stripped copy: only the
manga with their chapters and history, the categories and the sources survive. App preferences,
source preferences, extension stores, saved searches, deletions and every field the harness
does not model are dropped, at any depth. The copy also carries no cover URLs, so the apps
fetch no covers for it from third-party sites. Device A starts with sync off and no host, and the
sync settings for the test server are written only after the restore has completed.

Two guards back that up. Every device sync in every scenario first reads the device's
preferences and refuses to run unless `sync_client_host` is exactly the address of the server the
sync is meant for (`http://10.0.2.2:<port>`) and `sync_service` is SyncYomi. And the failure
artifacts keep the device preferences with `sync_client_api_key` redacted.

What S35 leaves on disk, exactly:

- Everything it creates on the host lives in the test's temp directory or in a private temp
  directory: the stripped backup, the server's data and log, Suwayomi's data and log, the device
  database copies and Maestro's output (including the logcat it captures). With
  `E2E_REAL_BACKUP` set the harness writes the emulators' own output logs there instead of
  `e2e/artifacts`, and captures no emulator logcat at all. Nothing of the real library goes to
  `e2e/artifacts`.
- On a failure S35 saves only the redacted preferences under `e2e/artifacts`, read before the
  app is cleared: no logcat, no server snapshot, no database.
- The staged copy is deleted from the emulator right after the restore and again on exit, and
  the app is cleared on both emulators on exit, so the restored library does not stay on them.
  S35 also clears each emulator's log buffer on exit.

That cleanup runs on pass, on fail, on `t.Fatal` and on a panic. A panic, like Ctrl-C and the
`go test` timeout, still kills the process before the harness stops the emulators or removes
`e2e-emulator-logs-*`, so the emulators keep running and that directory stays. After one of
those, clean up by hand:

- remove the leftover directories in your temp directory: the test's own (named after
  `TestS35_RealBackupFullSyncInParts`, which Ctrl-C and the timeout leave behind) and
  `e2e-emulator-logs-*`;
- run `adb -s emulator-5554 shell pm clear eu.kanade.tachiyomi.sy.debug` and the same for
  `emulator-5556`;
- delete `/data/local/tmp/library.tachibk` on both emulators;
- then stop both emulators (`adb -s emulator-5554 emu kill` and the same for `emulator-5556`),
  last, because the two steps before need them running.

Maestro may also keep its own state outside the debug output (for example under `~/.maestro`);
check it if that matters to you.

Never commit a backup, and the scenario logs counts only, never a title or a URL.

```sh
E2E_REAL_BACKUP=/path/file.tachibk E2E_REQUIRE_PARTS=1 e2e/scripts/run-e2e.sh -run TestS35_
```

Add `E2E_SUWAYOMI_JAR` to include Suwayomi. The scenario has a 55 minute budget; the script's
`go test` timeout is 60 minutes, and a later `-timeout` argument overrides it.

1. Device A restores the stripped copy through the in-app restore, as S28 does. The scenario
   waits for the app's "Restore completed" notification and for the device's library counts to
   stop changing. A restore keeps what a restore keeps, so it logs the device's library manga,
   library chapters and history entries beside the backup's.
2. Device A syncs to a fresh server. The scenario logs the wall time, the part merges the server
   logged for that device and the slowest single merge (the `total` of its `merged` line, which
   leaves out the network; `n/a` when the server does not log it). Once the library is on the
   server, its part suggestion (`fullSync.parts` of the capabilities) says whether parts are
   expected. When it suggests two or more, device A must have used at least that many and
   `E2E_REQUIRE_PARTS=1` makes a client that sent none fail instead of skipping; with the
   variable set, a suggestion below two fails the run.
3. The server snapshot must hold the library manga and chapters device A holds.
4. Device B, empty, syncs with the same key and must reach the same counts, using the part
   count the server suggests.
5. Suwayomi syncs with the same key, using the suggested part count, and must hold the same
   manga count and the same sorted list of per-manga chapter counts as the snapshot. The
   comparison is by count, not manga by manga. Without `E2E_SUWAYOMI_JAR` that part skips.
6. A second sync on device A with no changes must add exactly one `merged` line for that
   device, with `full=false`.

Every timing is logged with `t.Logf`, so `-v` output reads as a report. What cannot be known
without a run: how long the restore of a large backup takes on the emulator, and whether the
sync fits the 20 minute wait for each sync.

Device-originated *drag* reorder is a known gap: the drag handle has no
accessibility label, so Maestro can't grip it; S11 covers reorder propagation
from the server side instead.

v1-fallback (S9) is not covered: this server always speaks v2, so the 404-probe
path needs an old server build — test it manually when touching the fallback code.

## CI

`.github/workflows/e2e.yml` runs the suite on GitHub-hosted runners
(KVM-accelerated emulators): nightly, on demand via *Run workflow* (with
overridable TachiyomiSY and Suwayomi repositories and refs), and on every PR. A `changes` job decides
from the changed paths (`internal/`, `proto/`, `e2e/`, `main.go`, `go.mod`)
whether the suite runs; otherwise the jobs skip and still report, so the `e2e`
check can be required by the branch ruleset.

The APK and shadowJar are cached by the upstream commit they were built from
(`build-apk`/`build-suwayomi` resolve their ref with `git ls-remote` and only
run Gradle on a cache miss). The `tachiyomi_repo`, `tachiyomi_ref`, `suwayomi_repo` and
`suwayomi_ref` dispatch inputs take precedence over `E2E_TACHIYOMI_REPO`, `E2E_TACHIYOMI_REF`,
`E2E_SUWAYOMI_REPO` and `E2E_SUWAYOMI_REF`, and a blank input falls through to the variable. A
repository given as an input must be `syncyomi/*`, `Suwayomi/Suwayomi-Server` or
`jobobby04/TachiyomiSY`, since CI builds and runs it; a variable is not restricted. The
workflow's token is `contents: read`, and no checkout keeps it. PRs from forks get no
repository variables, so the fallbacks in `e2e.yml` must match them. The
scenarios run in three parallel shards defined in `e2e/scripts/shards.sh` —
`devices` (13 scenarios, by far the heaviest: S31 alone measures ~187 s, S13
~135 s, S32 ~47 s), `categories` and `suwayomi` — and a roll-up job named `e2e`
is the required check. `shards.sh` fails the run if a scenario is not in exactly
one shard, so a new `TestSnn_` must be added there. S33 runs in `categories` beside S21, which
builds the same kind of device library, and S34 in `suwayomi`, so no shard takes both device
restores. The last nine-scenario
selection covering the tombstone and history work (S13, S24–S26, S29–S32, S4)
ran in ~639 s wall with one emulator boot.
The system image and Maestro are cached between runs; the AVDs are recreated
on every run. The emulator is pinned in `scripts/setup-env.sh` (version, build
and sha1) and installed from that zip on every run, replacing whatever the
runner image ships, so a runner image update can't swap it; `setup-env.sh`
also writes the `package.xml` that `avdmanager` needs before it will create an
AVD, and `doctor.sh` fails when it is missing. On CI the emulator's Wi-Fi goes
through a single `netsimd` shared by both emulators. On failure each shard
uploads `e2e/artifacts/` (logcat, network state, Maestro debug output, server
logs, the adb server log with transport tracing, and the `netsimd` logs) as
`e2e-failure-artifacts-<shard>`. Expect ~12 min warm.

## Ports

8790 (SyncYomi server), 4568 (Suwayomi), 5554/5556 (emulators, see `E2E_EMULATOR_PORT_A`/`_B`). The doctor
warns if any are taken.
