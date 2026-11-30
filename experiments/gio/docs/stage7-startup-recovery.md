# Gio Stage 7 startup, local data protection and recovery acceptance

Wails remains the supported shipping shell and its Go contracts are the
reference. Tests use only disposable synthetic ledgers. This report covers
implemented Gio paths, not distribution, real-ledger activation, or Mac GUI
acceptance.

## Entry-point inventory and contract

| Reference entry | Gio baseline | Candidate path and evidence |
| --- | --- | --- |
| App launch, first household, supported schemas | Gio already used the shared canonical instance lock, startup journal reconciliation, SQLite schema verification and migration. Onboarding used the shared atomic setup command. | Retained. `pilot.OpenStartup` owns the lock before every recovery or ledger handle. Synthetic 21 and 22 upgrade tests preserve the verified original read-only recovery copy and the household/row counts. |
| Second launch (same ledger, including path alias) | Already refused with the shared lock. | Retained. No restore capability is available without the lock. Both an ordinary and a blocked profile refuse a competing writer until the first session quits. |
| Blocked startup (unsupported schema, newer schema, damaged database, interrupted restore) | Gio showed the localized reason and Quit only. | A lock-holding blocked window now exposes local backup selection, verified backup review and typed acknowledgment; the schema status includes found/supported versions when available. The window reads saved standalone presentation preferences without opening the database or writing settings, falling back to system defaults when unavailable. No business connection or page is constructed. A duplicate process still offers Quit only and reads no profile settings. Cloud recovery shares the same verified restore review. |
| First launch, already have a backup | Wails offers a backup chooser without first creating a household. Gio was missing it. | Gio onboarding offers Restore from backup next to Create. At compact heights both actions stay in the existing form footer rather than adding a second long card. No onboarding write precedes inspection. |
| Settings → Data → Back up data / Last backup | Gio showed only the derived-data rebuild. | The shared Wails data adapter selects a native destination, confirms replacement, includes presentation settings and calls the application backup runtime. The last verified backup status re-reads after success. Picker dismissal performs neither backup nor provider cancellation. |
| Settings → Data → Export data | Missing. | Shared JSON export adapter preserves the format, exact values, atomic file writing and replacement confirmation. Error/cancel/success feedback remains in Settings. |
| Settings → Data → Restore from backup | Missing. | Verified preview compares current and backup household/currency/counts; optional appearance and formatting choices follow Wails. Require acknowledgment and the same shared case-insensitive, trimmed `RESTORE` predicate. Cancel discards the staged candidate and returns to the initiating control. A successful restore quits; reopen reconciles the journal. |
| Interrupted recovery and normal Quit | Gio already joined page workers before checkpoint and lock release. | Retained shared startup journal and cash-receipt safeguards. All local/cloud restores cancel provider jobs, fence external services, stop and join ordinary UI readers before the verified handle is closed, and prevent post-close frame reads. Normal exit closes/drains MCP transport before the final provider-job join, so a previously admitted repair cannot start another job after final cancellation. The candidate only releases the instance lock after service shutdown. Failure before quiescence shows a retryable error; if quiescence or close was attempted, show a blocking Quit/reopen failure instead of allowing further business work. This difference from immediate Wails exit preserves visible failure guidance. |

Local backup and restore use `internal/wailsapi/data` and
`application.Recovery`/the existing backup infrastructure. Presentation
owns only selection, review, focus and restart state. Cloud restore candidates
from the shared continuous-backup service use the same review and confirmation,
without the local presentation-options toggles. No financial/storage rules
or restore journal algorithm are reimplemented.

## Cloud-hosted evidence

Run the focused tests against the candidate using the existing Go caches and
ordinary synthetic fixtures:

```sh
go -C experiments/gio test -mod=readonly -count=1 ./internal/pilot \
  -run 'TestBlockedStartup|TestProfileReconcilesAnInterruptedWailsRestore|TestFirstLaunch|TestDefaultProfile|TestCashReceipt|TestStartupMigratesSupportedSchemasWithRecoveryCopies'
go -C experiments/gio test -mod=readonly -count=1 ./internal/desktop \
  -run '^Test(SettingsLocalBackupExportAndRestoreRoundTrip|FirstLaunchRestoreBeforeHousehold|BlockedStartupPresentationNeverWritesSettings)$'
go -C experiments/gio test -mod=readonly -count=1 ./internal/i18n
```

The pilot tests passed on the Linux cloud in the Gio test module: both
migration subcases, lock conflicts through path aliases, opening a copied
Wails-format fixture, rejection of empty/corrupt/unsupported schema files
without reseeding, interrupted Wails restore reconciliation, and the new
blocked-startup workflow. The latter rejected a malformed backup without
altering the damaged file, cancelled a verified preview without replacing
it, refused a second process before and after installation, then reopened
the restored household/counts and finalized the journal. Existing stale
cash-receipt tests passed after an earlier same-household backup was
installed. These tests use real shared SQLite and backup implementations.

The Settings frame regression also passed (1.620s package time, using
injected local file-dialog selections; **not** AppKit dialogs). It entered
Settings through the sidebar, cancelled a backup picker before refresh
cancellation, created a verified backup and reread status, declined replacing
an existing JSON export, induced a filesystem destination failure and
retried. It rejected a malformed archive, previewed a valid backup and
cancelled with the newer bank balance of USD 99.50 and extra institution
intact, restored focus, rejected an intentionally expired confirmation,
and reselected the backup. It then entered the typed confirmation and
acknowledgment, selected both optional presentation classes, requested Quit
once and reopened the actual database under the same lock. Original exact
balance USD 1,734.13, household/entity counts, institution inventory, dark
appearance and day-first date format were restored. The test used the real
shared data and recovery adapters and a fake native picker.

Focused root-module Wails adapter and backup regressions also passed
(`internal/wailsapi/recovery`, 6.784s; `internal/wailsapi/data`, 1.192s;
`internal/infrastructure/backup` startup rename/rollback boundaries, 12.579s).
The Gio Linux executable built during integration development. Linux
compilation and frame/synthetic SQLite evidence neither certify the native
Mac file picker nor AppKit quit behavior; the final candidate receives the
coordinator's integrated test results separately.

The shared shutdown write-gate tests also passed: new writes are rejected
while existing admitted writers finish, and shutdown does not deadlock when
restore retains its exclusive permit and ledger mutex. The MCP generation
fence and assistant cancellation deliberately do not wait for in-flight
operations while Recovery owns those locks (same Wails contract);
normal terminal cleanup then closes/drains the transports. The existing
MCP HTTP close cancels active request contexts and drains writes, but does
not explicitly join every read handler. Concurrent external read teardown
under restore/quit has not been stress-certified; do not infer that from
these tests. The first-launch and saved blocked-presentation frame
regressions were added for the coordinator's consolidated run.

The final lifecycle review tightened the close path: cancel context-bound
integration work and active scheduled retention cleanup before joining
the preference worker group, then persist
only the final normal-quit geometry using the latest saved settings. A
restore commit skips that final geometry write. The regression
`TestWindowShutdownCancelsIntegrationBeforeJoiningPreferenceWorkers` is
part of the consolidated Gio suite.

## Native macOS verification for Saul

Run from the exact candidate SHA and record build SHA, OS, architecture,
toolchain, locale, light/dark, window dimensions and the observations below.
Use the fixed development identities per
[isolated native QA](../../../docs/development/local-workflow.md#isolated-native-development-qa).
Do not open production apps or production profiles. Quit both development
apps before updating either bundle. A local development preview build is
not signing/notarization/distribution acceptance.

```sh
qa=$(mktemp -d "${TMPDIR:-/tmp}/nestworth-stage7-protection.XXXXXX")
NESTWORTH_GIO_TITLEBAR_FIXTURE_DIR="$qa" go -C experiments/gio test \
  -mod=readonly -count=1 -run '^TestExportIntegratedTitlebarFixture$' -v ./internal/desktop
test "$(sqlite3 -readonly "$qa/nestworth.db" 'SELECT name FROM households;')" = "Harbor Sample Household" || exit 1
test -f "$qa/settings.json" || exit 1
sh experiments/gio/preview-macos.sh --build-only
gio_bundle="$PWD/bin/gio/Nestworth Gio.app"
test "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$gio_bundle/Contents/Info.plist")" = com.nestworth.gio || exit 1
mkdir "$qa/gio" "$qa/wails" "$qa/blocked" "$qa/first-launch"
cp "$qa/nestworth.db" "$qa/settings.json" "$qa/gio/"
cp "$qa/nestworth.db" "$qa/settings.json" "$qa/wails/"
printf '%s' 'Invalid synthetic database' > "$qa/blocked/nestworth.db"
cp "$qa/settings.json" "$qa/blocked/settings.json"
```

Build Wails with the [stock macOS pair instructions](stage6-desktop-qa.md#stock-macos-pair-on-synthetic-data)
using `Nestworth.app` (`com.nestworth.dev`). Verify the application identity
and the resolved disposable database/settings paths before every launch.
For Gio use the bundled executable or the maintained override-preserving
QA launcher; do not use Finder to reopen without the verified overrides.
Use the fixture household marker above for each populated copy, and the
literal invalid synthetic marker for the blocked branch. First-launch uses
a new empty directory (verify neither database nor settings exists).
Preserve the closed source; make fresh independent copies for destructive
alternatives.

1. Normal Settings → Data: cancel native save panel. Verify zero destination
   file and unchanged authoritative ledger. Choose an isolated protected
   location; create one backup, verify status and reopen. Attempt replacement
   of an existing archive and cancel; compare its bytes. Export readable
   JSON and inspect format/version, data counts and exact decimals. Cancel
   the replace prompt, force a destination failure on a disposable path,
   then retry successfully. Keep Wails output and Gio output separate.
2. Add a distinguishable valid ledger record through the normal form; quit
   and reopen to verify it. Select a malformed backup (a small separate
   text file). It must fail without modifying the database. Select the
   original verified archive, compare current/backup summaries, cancel,
   and verify original added record persists after reopen. Reselect,
   toggle the desired presentation class, acknowledge, type RESTORE,
   confirm once and observe successful quit. Reopen with the same paths;
   check original financial amounts, activities and selected preferences,
   preserved safety copy and finalized journal. Check the existing runtime
   rules: cloud replication and assistant activation are fenced, mobile
   device sessions revoked, and external MCP generation retired before
   replacement. A previously saved enabled MCP or mobile listener config
   may resume on a new process, as in Wails; the current-process generation
   fence or mobile-session revocation is not a durable rotation of the
   separately configured listener/pairing credential. Repeat with a controlled
   failure if desired; after quiescence the only valid next operation is
   Quit/reopen.
3. On the separate invalid synthetic profile launch Gio; verify the
   blocked reason and no financial pages. Start a second process using
   the very same paths and verify this process has no Restore action and
   cannot write. Quit only the second process. In the first window select
   a malformed backup, verify refusal, then choose the verified file.
   Cancel and compare the damaged file bytes; reselect and confirm.
   Verify quit, reopen, valid household/readback and retained safety copy.
4. On the separate empty first-launch profile verify Restore from backup
   can proceed before creating a household. Cancel at both file selection
   and review; confirm a valid backup and reopen into the restored
   household rather than a newly created one.
5. Exercise actual native file open/save dialogs, replacement alerts, Quit
   via menu/keyboard/close, and the locked window at wide and compact sizes
   with keyboard focus, Escape dismissal and return to the originating
   control. Check all four languages and light/dark. This covers Mac
   native interactions only; no Linux/Wayland/VoiceOver specialist pass or
   release cutover is included.

Do not use real third-party cloud accounts or production credentials for
these checks. Continuous-backup cloud integration evidence must be labeled
as local fake/test data. Report unavailable native Mac interactions and
any failure separately rather than treating cloud-hosted tests as native
acceptance.
