# Stage 7 native macOS menus, dialogs and quit acceptance

## Entry inventory

The source baseline is `15216c35` (#310 with #311 preserved). The earlier
[paired macOS reports](../../../docs/qa/gio-analysis-maintenance-parity-2026-11-30/report.md)
cover ordinary Gio close/reopen, native select cancellation and the Settings
About page. They are not evidence of the new native menu and picker adapter.

| Entry | Baseline finding and Wails reference | Candidate behavior |
| --- | --- | --- |
| Application menu → About | Gio only had the About card in Settings and the toolkit's Hide/Quit menu. Wails uses the native AppKit About role as well as its Settings card. | Native About panel exposes the fixed **Nestworth Gio** name, shared version/build and localized description/license. Settings → About remains unchanged. |
| App → Hide, Hide Others, Show All, Services; File → Close; Window → Minimize, Zoom, Bring All to Front; View → Full Screen | Gio toolkit default application menu offered Hide/Quit only. Wails has the standard native roles. | Native AppKit selectors and standard key equivalents, localized from the same effective language as Gio's sidebar/Settings. File Close preserves the standard front-window behavior. |
| Edit → Undo/Redo, Cut/Copy/Paste/Delete, Select All | Wails uses the WebView/native first responder. Gio's focused editor already supports the commands through Gio keyboard events, but had no corresponding menu items. | The Mac menu sends the equivalent key event directly to the local focused Gio view, not to other applications or the system. Native sheet fields retain native first-responder actions; Paste and Match Style uses the same plain-text paste in Gio. Speech entries use AppKit's responder chain; assistive-technology and speech specialist acceptance are not established here. |
| View Reload, Force Reload, WebView zoom, developer tools; Help → Learn More | These Wails roles concern the WebView/toolkit, not additional personal-finance workflows. | Do not add framework reload/zoom/devtools that would destroy active Gio drafts or imitate a WebView. Native View exposes Full Screen. Help's Learn More opens Nestworth's project documentation in the browser rather than replacing the ledger window with the Wails website. |
| Settings → Data → Backup/Export; normal or blocked Restore | Wails shared data/recovery adapters call platform SaveFile, OpenFile and ConfirmReplace. Gio lacked pickers and a blocked restore selection. | Native AppKit save/open sheets choose a single file, use the appropriate extension and shared Wails title/button translations, and forward only a selected absolute path to the existing services. Return/Escape on replacement confirmation choose Cancel. Unavailable pickers return an error, not a fictitious cancellation. |
| Cmd-Q, App → Quit, Dock Quit; Cmd-W/traffic light | The stock Gio application's default Quit calls AppKit terminate directly; its Go window-cleanup defer may not execute. | Install an application-delegate forwarding guard before database startup, preserve the original Gio callbacks, cancel any open native sheet, route normal termination to the owned window's close path, and retain the guard until the Go owner finishes cleanup. No direct AppKit exit. |

Sources: [Wails menu](../../../cmd/nestworth/menu_native.go),
[Wails dialogs](../../../cmd/nestworth/dialogs.go),
[shared platform contract](../../../internal/wailsapi/native/dialogs.go),
[Gio adapter](../internal/desktop/native_menu_darwin.m),
[Gio dialog adapter](../internal/desktop/native_dialogs.go).
The titlebar's existing native AppKit attachment is independent of this
application-level menu/quit guard.

## Cloud checks (not native Mac evidence)

The focused Go checks exercise the shared translations, native dialog request
construction in four languages, exact extension/filename selection, cancellation
even if a cancelled backend returned a path, failure vs cancellation, rejection
of unsupported filters and relative selections, menu labels and preview identity,
and selection of safe ordinary HTTP(S) addresses for the pairing browser
opener. A source guard checks that the termination hook is registered before the
database owner starts. No actual browser or file panel is invoked by these
tests. The shared Wails data/recovery package tests also pass on isolated
synthetic inputs. At the time of the focused run, concurrent feature edits
prevented compiling the entire Gio desktop package, so the adapter tests ran
as an explicit Go file list with the non-Darwin platform implementation.
The final full nested Gio suite and vet subsequently passed, as did the
stock fixed Linux preview's isolated actual launch/duplicate/close/reopen
smoke; see the [consolidated evidence](stage7-parity-acceptance.md#automated-commands-and-disposition).

```sh
go test -mod=readonly ./internal/wailsapi/{native,data,recovery}
go -C experiments/gio test -mod=readonly -count=1 ./internal/i18n ./internal/pilot \
  -run 'Test(NativeMenuCatalogCoverage|NativeBrowserURLKeepsPairingAddressAndRejectsOtherTargets)$'
cd experiments/gio
go test -mod=readonly -count=1 \
  ./internal/desktop/native_dialogs.go ./internal/desktop/native_dialogs_other.go \
  ./internal/desktop/native_menu.go ./internal/desktop/native_menu_other.go \
  ./internal/desktop/native_dialogs_test.go
go test -mod=readonly -count=1 native_quit_test.go \
  -run '^TestNativeQuitGuardPrecedesStartup$'
```

The Linux-specific/non-Darwin picker returns an explicit unsupported error;
Linux/Wayland specialist work is outside this pass. AppKit Objective-C
compilation, native key-equivalent routing, actual sheets, About panel and
Dock Quit have **not** been exercised on a Mac by the cloud run. They are
separate candidate gates, not claimed native passes.

## Native follow-up: initial PR #313 candidate

On `66f43aaa01d01589e8fc166533a492bb76a5628d` Saul reported Mac mini
arm64, macOS/SDK 27.2, Go 1.27.4, a successful isolated development build
and launch, App/File/Edit/View/Window/Help and About opening, and Escape
closing both Data backup and export save sheets with correct return focus.
The backup's default Save As was
`Nestworth Backup 2026-11-30 15-23.nestworth-backup.nestworth-backup`,
including an extension in the selected text. Export displayed
`Nestworth.nestworth.json` without duplicated `.json`. Actual native
file save/restore was not established by this observation. A subsequent
partially captured navigation through Cmd+Shift+G followed by Return left
the UI Working after the chooser disappeared, with Data operations disabled,
no visible backup output and Cmd+Q not exiting. This is an open native
finding, not a confirmed picker or business-service root cause. The
follow-up candidate's exact SHA and remaining native checks are tracked in
[consolidated acceptance](stage7-parity-acceptance.md#native-follow-up-on-pr-313-2026-11-30).

On a second isolated native run with `aa2f5ee3` combined with
main `eca68d3`, Saul reported successful backup file creation and Verified
UI, successful restore review/typed confirmation, replacement and old-copy
installation (`state=replacement-installed`). However, the QA process
remained alive and AX requests timed out. Normal quit and the subsequent
clean restart/readback therefore remain open. File installation alone is
not proof of process lifecycle success.

## Native candidate procedure

Use [isolated native development QA](../../../docs/development/local-workflow.md#isolated-native-development-qa)
and the [stock pair](stage6-desktop-qa.md#stock-macos-pair-on-synthetic-data).
Record the exact candidate SHA, dirty status, macOS/SDK, toolchain, locale,
theme and logical size. Build both development bundles from that source.
Do **not** use release signing/notarization or a real ledger. Quit existing QA
bundles before rebuilding and verify the actual bundle plists
(`Nestworth.app` / `com.nestworth.dev`; `Nestworth Gio.app` /
`com.nestworth.gio`). Use the established QA launch paths, verified
`NESTWORTH_DATABASE_PATH` and `NESTWORTH_SETTINGS_PATH` for separate
synthetic copies from a closed fixture, and confirm the synthetic marker before
launch. Retain the source readback unchanged.

```sh
git rev-parse HEAD
git status --short
go -C experiments/gio test -mod=readonly -count=1 ./internal/desktop \
  -run '^TestNative(FileDialogRequestAndCancellation|DialogFailureIsNotCancellation)$'
sh experiments/gio/preview-macos.sh --build-only
wails3 task build
```

1. On a normal Gio ledger copy, inspect the App, File, Edit, View, Window
   and Help menus. Open native About; confirm the fixed development identity
   and version/build (compare the Settings About card), then close only
   About using Cmd-W. Confirm main-window state is retained. Toggle Hidden,
   Minimize, Zoom and Full Screen and return; titlebar controls and the
   next reopen dimensions must remain correct.
2. Save each of English, Simplified Chinese, Traditional Chinese and
   Japanese through the existing Settings or sidebar entry, without quit.
   Verify the menu titles, About, Quit and file dialog labels update along
   with the app; switch away and back. Reopen one persisted language.
3. In a disposable uncommitted text field (not a credential), type
   distinctive synthetic Unicode text. Exercise Select All, Copy, Cut,
   Paste, Paste and Match Style, Delete, Undo and Redo from both native
   menu clicks and keyboard equivalents, comparing the existing editor
   behavior. Cancel the form; ensure no ledger write. Repeat with a native
   save-panel filename field. Check that focus returns to the initiating
   control after sheet cancellation. No VoiceOver or specialist IME
   acceptance is requested here.
4. In Settings → Data, open Backup and Export in a fresh isolated copy.
   Check the suggested name (backup has exactly one `.nestworth-backup`,
   export remains `Nestworth.nestworth.json`; filename stem selection must
   not trigger a duplicated suffix). Cancel the sheet, confirm zero output
   changes and return focus. On a new copy, save a default-named backup
   and export using a temporary directory; verify actual output names and
   readback. Repeat navigation to a verified isolated directory using
   Cmd+Shift+G; observe the inner location chooser, Return back into the
   outer Save sheet, explicitly click Save, and record each distinct
   step rather than inferring Save from disappearance. Verify Data
   becomes usable after cancellation/error/success. If the outer sheet
   unexpectedly disappears, record UI status and any redacted
   `native dialog detached without a completion` warning; do not supply
   a real path or retry a destructive operation until its outcome is known. The shared service adds the
   expected suffix when necessary. Select the same target again; follow any
   native overwrite prompt to the shared replacement confirmation, press
   Return then attempt again and press Escape, verify both cancel and
   original file hash stays unchanged. Confirm replacement once in a
   separate intended test. Repeat cancellation and open of a backup via
   normal Restore and blocked startup; the picker must allow a
   `.nestworth-backup` file. Inspect a bad backup renamed with that suffix
   and verify shared rejection (not a successful restoration).
5. Open a native save/open sheet, then invoke Dock Quit. Repeat from the
   nested Cmd+Shift+G location chooser without confirming a destination.
   Verify child and outer sheets cancel, no file is created, the primary
   window closes, the process exits, and another
   process using that same isolated profile can acquire the instance lock.
   Repeat App → Quit, Cmd-Q, Cmd-W with the primary window active, and
   traffic-light Close. With a local test provider or an outstanding
   integration worker, quit and check that the owning service drains/fences
   writes before database close; follow the integration-specific lifecycle
   tests. During a restore-triggered restart, verify the selected restored
   preference classes survive instead of being overwritten by the outgoing
   window-size flush. For each normal, first-launch and blocked recovery
   entry record the verified restore confirmation, file swap and retained
   old copy, process exit (not merely disappearance of the review), lock
   release, and reopening the same synthetic QA profile. Confirm the
   restored authoritative rows separately from permissible derived state.
   If a process remains alive after installed replacement, keep the
   lifecycle gate open; collect event/process diagnostics before any
   manual remediation, without using a forced exit as a passing result.
   Previous `ccfe6de7` Mac evidence established actual ClosingEvent
   followed by native window detachment but no Gio DestroyEvent. The
   new owner-scoped WillClose handoff must release the application
   owner without relying on deallocation while driver events drain.
   Exercise both ordinary close and restore-triggered quit, including
   when an AX inspection client is connected. Closing an About or
   canceled file panel must not terminate the main-window owner. Verify
   normal process disappearance and lock reacquisition, not merely
   a closed window; watch for accidental new windows or duplicated
   cleanup. The native result for the new SHA remains open.
6. Run the compact/native light-dark variants with keyboard traversal.
   Repeat the affected controls side by side with Wails. Keep actual
   screenshots, status, safe file hashes and WAL-aware readbacks under the
   disposable QA run. Record observations against the candidate SHA; if
   AppKit compile or an interactive step fails, keep that gate open.

Do not claim release distribution, a signed/notarized production bundle,
production data activation or default-shell cutover from these checks.
