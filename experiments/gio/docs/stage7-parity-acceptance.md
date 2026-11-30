# Gio stage 7 — supported macOS workflows and acceptance

## Scope and baseline

This is the opt-in Gio development candidate, not a shipping-shell change.
Start at `15216c35e5be5293beaf6340a4a87acad1f84057` (origin/main: #310 and
#311). Wails remains the shipping desktop and interaction reference; the shared
Go application and infrastructure remain the authority for business writes,
authorization, persistence, recovery and financial results.

The [stage 1–6 paired reports](#stage-1-6-evidence-reconciliation) are evidence for
their own build SHAs, not checks executed on this new candidate. The prior
[implementation plan](remaining-parity-implementation-plan.md) is a historical
execution plan. Its starting labels and previous Stage 7 pause are not current
missing-feature determinations.

In this round, use only independent synthetic ledgers, presentation settings
and application-local sidecars. No real ledger, credential or cloud account is
needed. Keep the fixed `Nestworth Gio.app` / `com.nestworth.gio` and Wails
`Nestworth.app` / `com.nestworth.dev` development identities; do not change the
release app, data directory, default shell, package/signing/notarization,
publication, or release/rollback rehearsal. Linux/Wayland and VoiceOver
specialist acceptance are out of scope. Existing Gio Linux unit CI stays;
the removed Darwin job stays removed.

## Entry-by-entry coverage

Status terminology: **baseline** means the feature was already reachable in
the pinned Wails/Gio source; **candidate implementation** means the actual
Gio caller is connected to the existing Go contract, not native acceptance.
Each detailed section records its own automated or native evidence. A Mac
build or its interactive result must be recorded separately.

| Wails entry (reference) | Gio at baseline | Candidate entry and owner | Evidence / remaining acceptance |
| --- | --- | --- | --- |
| App launch with current schema and existing household, first launch, another instance; startup recovery and supported schema upgrade | Existing shared lock, startup reconcile, schema migration and normal ledger/onboarding. On a blocked open the lock was released; no file recovery UI. | Retained lock only for the permitted recovery owner; no writable session on failed open or second instance. Blocked diagnostics and Choose backup. Onboarding → existing backup. | [Startup and recovery](stage7-startup-recovery.md). Native launch, close and duplicate-process checks pending. |
| Settings → Data → local backup, restore, export JSON, status; rebuild derived data | Rebuild existed; file selection, package creation, inspection/confirmation and restart missing. | Data → local backup and export, last status, shared package and recovery adapter; typed confirmation, acknowledgement and selected presentation classes. | [Startup and recovery](stage7-startup-recovery.md); native file/presentation, failure, restart/receipt readback pending. |
| Settings → Data → continuous backup; blocked startup → Cloud recovery | Missing. | Same continuousbackup manager, private configuration sidecar, paired masked credentials, explicit save/test/backup-now, redacted status. Page of recovery points, preview through the shared verified staging contract, shared recovery review and quit. | Local config + simulated remote adapter and shared backup manager tests below. Real Cloudflare R2 is intentionally not contacted; native compact/focus and controlled local equivalent pending. |
| Data → History retention | Missing. | 30/90-day selection, enable acknowledgement, preview and protected streams/bytes, exact token confirmation, stop, failure and status. Background work blocks conflicting Data actions but not navigation. | Shared manager owns protected survivors, cancellation, stale/expired tokens and actual deletion; Gio review tests below. Real cloud deletion is not tested. |
| Settings Appearance, Market data / provider key, Diagnostics, About | Existing three general/market/diagnostic tab workflows and provider key; Data rebuild. | Same Wails tab order, four languages and existing save/discard/reset; integration tabs, credential retirement, cross-operation locks. | [Settings and credentials](stage7-settings-qa.md), #310 D2. Native compact/theme/focus pending. |
| Settings → AI / MCP → AI credentials & configuration & usage | Missing. | Shared desktop AI runtime, provider-key status and independent save/remove, model and effort settings, activation/billing acknowledgment, usage filters and cost/provenance. | [Settings and credentials](stage7-settings-qa.md). No real provider API call. |
| Settings → AI / MCP → MCP local runtime | Missing. | Shared loopback protocol, explicit access mode and enable/apply, configuration/copy/rotate, recent operation metadata, disable; runtime resume/close/restore revoke. | [MCP](stage7-mcp-qa.md). Native clipboard and focus pending. |
| MCP / mobile / AI external changes → current and hidden business pages | Version polling covered only a subset; no integration event subscriptions. | Shared post-commit callbacks wired to the Gio window and scoped data/query invalidations, preserve financial draft and navigation filters. | [MCP](stage7-mcp-qa.md), [mobile](stage7-mobile-qa.md), [assistant](stage7-assistant-qa.md). |
| Settings → Mobile Access → local pairing, connection QR, access details, revoke | Missing. | Same device configuration, authenticated shared mobile server and current React mobile entry assets; resume/disable, rotation, restore fence. macOS preview builds shared assets; source-only build fails closed if assets absent. | [Mobile](stage7-mobile-qa.md); phone camera/LAN/macOS local-network permission pending. |
| Global built-in assistant; conversation history, request access mode, selected model/effort, local page context, cancel, navigation and voice | Missing (prior agent evidence in Market Data is not the chat runtime). | Shared desktop host/runtime; Gio assistant surface with bounded native page evidence, navigation and native recording adapter. | [Assistant](stage7-assistant-qa.md); explicit native voice/privacy and any unsupported host controls described there. |
| macOS application/file/edit/view/window/help menu; About; Save/Open dialogs; Close/Quit | Prior native titlebar only; ordinary Gio default menu. | Localized native menu and file dialog adapters, About, standard shortcuts and lifecycle shutdown. | [Native QA](stage7-native-qa.md); Linux source/adapter checks are not AppKit results. |
| Ledger → Record change (ordinary cash, value, debt, investment), eligible row Fix/Undo | Earlier Ledger picker and ordinary cash amendments were narrower than Wails. | Reuse account/reconciliation forms, ordinary reasons and notes, value/asset/debt/liability and trade/dividend entry; existing generic replacement and guarded replay for new eligible source kinds. | [Paired ordinary amendment QA](stage7-ordinary-amendment-qa.md) and entry regressions; retain archive/product/linked refusals and disclose any remaining editor limitation. |
| History / account / reconciliation FX or ordinary trade draft → latest saved quote → Calculate | Cross-account transfer calculator only. | Same current quote service and minor-unit half-even draft suggestion also for in-account conversion and trade; existing reviewed Go commands still own settlement. | Focused synthetic tests below; native keyboard, compact layout and quote help pending. |

The existing [normal Wails data/IPC contracts](../../../docs/architecture/data-and-ipc-contracts.md),
[continuous backup manager](../../../internal/infrastructure/continuousbackup),
[desktop assistant runtime contract](../../../docs/architecture/builtin-ai-runtime.md)
and [mobile server](../../../internal/mobileapi) remain the common implementation.
No second finance, credentials, restore or HTTP permission implementation is
introduced in Gio.

## Stage 1-6 evidence reconciliation

| Entry group | Source and prior acceptance | Disposition at this round |
| --- | --- | --- |
| Tasks → due deposit; renewal; Available Funds → account product / reserve / release | [A1–A4 paired native and reopened SQLite](../../../docs/qa/gio-products-parity-2026-11-30/report.md). | Already implemented: normal workflows, exact decimals/date, cancellation, linked operation, grouped undo and readback. Wails-specific lost focus in A1 is not a Gio gap. |
| Accounts → create / manual-value / liability / archive / restore; card manual reconciliation | [B1–B2 paired native](../../../docs/qa/gio-accounts-parity-2026-11-30/report.md). | Already supported; Wails discovery found no statement-file import in native entry/menu/services. The owner explicitly excluded adding file import. Manual card reconciliation, links and reopen remain in regression scope. |
| Investments → catalog / detail / holdings / provenance; Ledger → corrections, reversal and linked records | [B3–B4 paired native](../../../docs/qa/gio-investment-ledger-parity-2026-11-30/report.md). | Already implemented dated ordinary buys/sells and custody/position operations, metal conversion evidence, archived-trade guards, exact receipts and linked-original refusal. Retain these guards; additional ordinary draft calculators and amendment coverage are this round's code work. |
| Wealth history, Return Analysis, Asset Changes, Data maintenance / health | [C1–C4 paired native, exact service readbacks and controlled races](../../../docs/qa/gio-analysis-maintenance-parity-2026-11-30/report.md). | Previously listed missing-price/FX Wealth History, residual Ledger, partial provider refresh / retry and navigation evidence are already addressed by #310. Retain exact selection, no stale result and Back focus. |
| Onboarding, preferences, directory, shell, review rules and attention | [D1–D3 paired native](../../../docs/qa/gio-analysis-maintenance-parity-2026-11-30/report.md). | Already implemented current onboarding with atomic History creation and local civil day, all four locales, shared preference draft and provider credentials, directory group context, review rule pause/re-enable, attention count refresh. Historic no-History workflows are not new product gaps. |
| D4 Pinyin, large Ledger, Sway Wayland, native measurements | [Specialist report](../../../docs/qa/gio-stage6-specialist-2026-11-30/report.md). | Preserve recorded paired 2,001-row evidence and Gio Pinyin. New Linux/Wayland/VoiceOver specialist checks deferred at owner's direction; Wails-only issues are out of scope. |

Overview uses the same date presets and previous/next range control as
Wails' `NetWorthTrendCard` / `DateRangeControl`; the current Wails Overview
does not expose independently typed custom start/end dates. No feature is
invented on that basis. The other analysis destinations retain their actual
custom date controls. Credit-card statement-file import is out of scope, not
an unfinished Gio implementation.

## Candidate test evidence and native handoff

See the linked entry-specific QA records for test names, controlled fixtures,
failure and cancellation paths. Cloud Linux is not macOS. Use Saul's candidate
SHA, and run the stock Mac development preview with the established
[isolated native development QA](../../../docs/development/local-workflow.md#isolated-native-development-qa)
procedure. The same source must be used for Wails and Gio, independent closed
copies for each write branch, including interruption or rejected recovery.
Record actual bundle identifiers, isolated resolved database and settings,
synthetic markers, SHA, architecture/OS/SDK, language, appearance, window size,
ledger timezone and date. Redact secrets, avoid logging tokens, and never
connect a live provider account.

- [Startup/backup/recovery](stage7-startup-recovery.md)
- [Native menus/dialogs/quit](stage7-native-qa.md)
- [Advanced settings/credentials](stage7-settings-qa.md)
- [MCP](stage7-mcp-qa.md)
- [Mobile pairing and assets](stage7-mobile-qa.md)
- [Built-in assistant](stage7-assistant-qa.md)
- [Ordinary Ledger amendments](stage7-ordinary-amendment-qa.md)

### Cloud backup and retention procedure

Use a fresh, isolated synthetic ledger and backup configuration, leaving
replication disabled on stock builds. Verify default Off, no saved keys;
enter only half a pair and check no save; cancel without a durable change.
Use an invented account ID matching the format, invented bucket and key pair
with backup still disabled. Verify invalid target refusal, retry, saved
configured status without secret readback, and removal/disabled state after
quit and reopen. Avoid real R2 addresses or credentials. For the controlled
remote equivalent use the manager's existing local backend fixtures in
`internal/infrastructure/continuousbackup`; verify paged recovery and
download-stage inspection, insufficient protected survivors, explicit
retention enable/cleanup, cancellation, retry and reopen. Do not enable or
delete remote history on a real service. Confirm local recovery verifies
candidate/current household and counts, requires acknowledgment and RESTORE,
does not apply presentation classes for cloud copies, and quits; reopen the
same isolated profile. Native UI must separately verify compact review,
Escape/Cancel/no write, and focus returning to the exact recovery point.
The generic failure message never includes provider response or credentials.
Gio removes the stored R2 pair against the saved target, rather than applying
unrelated unsaved target edits; removal is an explicit local disable and never
deletes remote history. That separation prevents a credential-removal action
from committing a different destination. Wails' older locale copy said
schema 15; Gio describes the actual shared supported-schema verifier instead
of carrying that stale number forward.

### Ordinary Ledger entry and replacement

Use the independent synthetic fixture for account/position writes, including
two active brokerages, an archived control, a nonliability manual-value
account, an ordinary bank account and a card. From **Ledger activity →
Record change**, walk money added/removed with reason and note, transfer
(both directions for the manual-value asset), FX conversion, value update,
debt draw/payment and investment buy/sell/dividend. Gio reuses the established
separate Buy/Sell actions and review wording instead of a combined Trade
kind plus side selector. The dividend entry disambiguates account and
instrument before review. For a new instrument, the shared catalog editor is
an explicitly separate directory write; cancelling the trade after creating
the instrument keeps that created directory record and writes no activity.

On each independent copy, set an earlier ledger-local instant, review exact
amounts and cancellation with zero authoritative writes, then confirm and
reopen. For supported date/effect shapes, compare the immutable original,
replacement and linked inverse to the Wails reference. Verify wrong
endpoints, archived holdings, product-context and reconciliation-linked
originals remain refused or route to their owner. Check exact persisted
money, quantities, reason, note, effective date, IDs and current balance.
The new current-price/reference calculators fill only the draft; update
quote is a separate explicit market-data operation, not a financial commit.
An explicit Update for a pair with no prior source may persist provider
routing before fetching (the same Wails behavior); review/Cancel of the
financial draft itself never writes an activity. Manual/Agent sources never
trigger a provider request.

### Automated commands and disposition

Run from the repository root, using the existing writable Go module/build
cache and installed native prerequisites. The Gio nested module has a separate
Linux CI test. Do not restore the removed Darwin CI job.

```sh
go -C experiments/gio test -mod=readonly -count=1 ./...
go -C experiments/gio vet -mod=readonly ./...
sh experiments/gio/preview-linux.sh --build-only
go test -mod=readonly -count=1 ./internal/infrastructure/{backup,continuousbackup} \
  ./internal/wailsapi/{data,recovery,continuousbackup,native,airuntime} \
  ./internal/mobileapi ./internal/mcpserver
git diff --check
```

Cloud evidence (2026-11-30, Linux amd64, Go 1.27.4; shared Go build
and module caches, workspace-local native development prerequisites):

- Full shared application tests passed (182.179 s), along with domain
  tests. Full affected packages passed: local backup, continuous backup,
  AI credentials, Wails data/recovery/continuous-backup/native/AI adapters,
  mobile API, MCP server, assistant, and built-in AI. The shared Wails
  Linux server-tag build compiled; this is not a native Wails Mac launch.
- Current Wails frontend build (including embedded mobile entry and generated
  bindings), lint, typecheck and full frontend suite passed: **206 test
  files, 2,322 tests**. Four packaging/unit tests passed. No real R2/model
  account was contacted; backup and model provider failures are injected
  locally, and the HTTP permissions were exercised against loopback services.
- An initial Gio integrated diagnostic caught an invalid shell lifecycle
  assumption (closed session path), stale selector/test fixtures, a genuine
  value-reason popover origin issue, an ordinary-cash default regression
  after expanding the account picker, and violations of existing shared
  layout guards. These are addressed without weakening the original checks.
  In a separate isolated archive of the baseline SHA, the old
  `TestPortfolioCatalogActionsTrailAt900x600ShellViewport` and
  `TestPortfolioMyHoldingsGroupedAmountsAndCompactNavigation` reproduced
  **the identical** first-viewport geometry failures on the same Linux
  metrics. The candidate changes only the compact root portfolio's
  redundant top gutter (26 → existing 12 dp token), along with top-alignment
  of the differently sized quote/evidence labels on the same line.
  Both old assertions, row hit targets, contents and wide/detail layout
  remain intact. Native Mac compact verification remains necessary.
- Consolidated focused tests exercised backup bad-format rejection, first
  launch restore, blocked startup no settings write, credential persistence
  and retry, cloud draft/review, MCP default/access/restart/post and
  operation retirement, mobile token/port retry and external cross-page
  refresh, exact trade/calculator drafts, ordinary investment/undo and
  built-in assistant lifecycle. See the linked records above for fixture
  and readback details.

The stock Linux development packaging command succeeded, using the fixed
`bin/gio/linux-amd64/Nestworth Gio` package (no release artifact). For a
separate actual launch smoke, export a fresh synthetic fixture with
`NESTWORTH_GIO_TITLEBAR_FIXTURE_DIR` and
`TestExportIntegratedTitlebarFixture`. Set both database and settings
overrides to that closed fixture, then open the packaged executable in a
private authenticated X11 display with no listening TCP socket. On the
verified Harbor Sample Household, first window 1100×720 appeared; a second
process using the same paths explicitly reported another instance already
using this database. Close both via the ordinary window-close event; reopen
the original path, confirm the window appears and close normally again.
Read SQLite with mode=ro before launch, after close and after reopen:
households 1, accounts 1, values 7, holdings 0, instruments 0, activities 6,
activity effects 6; the ordered authoritative-row digest was identical
(SHA-256
`5863819e054dd396fdf7a2e31fe1f7ae32673b41bb2e5e7b77dae9e9495eb80e`).
The workspace-local signed Debian libraries resolved absent GLES and the
test used actual named windows and ordinary WM_DELETE_WINDOW events (not
forced termination). This passing smoke is not a Linux/Wayland specialist
suite or a native Mac result.

Initial PR #313 candidate `66f43aaa01d01589e8fc166533a492bb76a5628d`: `go -C experiments/gio test -mod=readonly
-count=1 -p 2 ./...` passed every package (desktop 128.766 s, History
5.071 s, Pilot 5.957 s, i18n 0.174 s). This includes the original compact
portfolio, layout, correction and cross-page regression assertions,
new assistant Markdown and final lifecycle tests. `go -C experiments/gio
vet -mod=readonly ./...` passed. The stock development preview build and
isolated actual window smoke above passed.

### Native follow-up on PR #313 (2026-11-30)

Saul reported a successful **development preview build** of
`66f43aaa01d01589e8fc166533a492bb76a5628d` on a Mac mini (arm64,
macOS 27.2, macOS SDK 27.2, Go 1.27.4). That establishes native
compilation/packaging for that SHA only. The full native Gio Go suite
did **not** pass: `TestAccountPositionsFilterAndScopedInstrumentHistory`
and `TestPortfolioCatalogActionsTrailAt900x600ShellViewport` each failed,
including three isolated re-runs of each. The former is the active-holding
action's exact Account + Instrument History filter check, not a confirmed
data-service failure. The latter reported third-row action y=571–603 in
a 600px viewport. Saul also reported successful launch with an isolated
synthetic ledger, opening App/File/Edit/View/Window/Help and About, and
Escape cancelling both backup and export save panels with focus returning
to their triggers. The backup panel's default filename
`Nestworth Backup 2026-11-30 15-23.nestworth-backup.nestworth-backup`
had a duplicated suffix, whereas export `Nestworth.nestworth.json` did not.
Later the backup chooser disappeared after a partially captured
Cmd+Shift+G / attempted QA directory navigation / Return sequence. The UI
remained Working with Data operations disabled for several minutes, no
backup was visible in Documents or the QA directory, and Cmd+Q left the
process running. The isolated launch wrapper changed signing/launch only
(the Go build ID matched the original development binary). The exact stage
of the operation and cause are unconfirmed; neither the wrapper nor
application/file service is presumed responsible. Actual native file save,
backup verification/restoration and remaining interaction gates are open.
Native build, native Go automation, paired interactive acceptance, and
formal cutover are distinct gates.

The baseline `15216c35e5be5293beaf6340a4a87acad1f84057` was extracted
into an independent cloud scratch tree and ran the original
`TestAccountPositionsFilterAndScopedInstrumentHistory` three times successfully
(0.33, 0.33, 0.48 s). The relevant Accounts holding row, test, scoped
navigation and History Filters model were unchanged between the baseline and
the first PR candidate. This is evidence about source and Linux behavior;
it does not establish whether the baseline failed on the Mac.

The follow-up candidate retains full filter equality and Back-focus checks
and explicitly records the intended and actual Account, Instrument,
Kind/Kinds and From/To values, holding selector identity and callback, route
and focus identity, including actual pointer bounds/list position when
the click does not dispatch the intended callback. Inspection also found that
account holding rows did not register their exact toggle and instrument-link
row indices with the existing detail focus/reveal mechanism. Returning
to an account after a window/row-metric change could therefore fall back
to the page heading when the holding was outside the virtualized list.
The candidate registers those stable per-holding actions for currently
filtered, expanded group rows, and tests the actual pointer action at
1.5× density and Back after shrinking to 700×600 dp. It does not presume
this was the exact cause of the reported Mac History filter mismatch;
the diagnostic distinguishes an untriggered or wrong-row callback from
navigation and filter application on the next native run. A controlled
Go overlay substituting only the old account-position row source on the
new regression failed its compact Back focus assertion (actual target
not focused); the new row registration passed the focused run. This is
evidence of a real focus defect, not reproduction of the initial native
filter mismatch.

The compact catalog uses the existing 8 dp vertical
spacing token in compact catalog rows only (previously 12 dp on each side),
with unchanged 32 dp action hit height and wide/catalog or Market-only layout.
In a three-row stack that removes 20 dp before the third action's baseline.
The original viewport/action/alignment/evidence assertions are retained,
with new 8 dp bottom reserve and shared 32 dp action-height checks.

The Gio Save panel receives only the default filename stem after setting
the required AppKit content type. Strip exactly one case-insensitive
matching final extension in the suggestion, not the user's picked path:
`Nestworth.nestworth.json` retains the `.nestworth` stem. The shared data
adapter still owns missing-suffix normalization, verification and output.
Portable fake-picker checks assert the stem and type and accepted path;
the shared data test writes six independent synthetic destinations and
checks the single exact filename (already present/missing/uppercase
required suffix for backup and export).

For the reported Working/quit concern, source tracing found that the latest
refresh worker closes its own completion channel before publishing its
buffered result; the shared refresh gate releases its mutex before waiting;
the backup uses the shared exclusive permit and takes the change mutex only
around the actual snapshot. Backup-worker result publication does not
require another frame. No inherent deadlock in this chain was identified
on cloud. A lost AppKit completion could still leave the dialog worker
waiting and therefore the quit's backup wait unresolved. The candidate
adds an owner/token-scoped end-sheet fallback: if the original sheet has
actually detached and disappeared and no native completion arrives after
a bounded grace, report a redacted picker error rather than a selection.
Do not time out live sheets or infer acceptance. On explicit Quit cancel
nested sheets inside-out, await outer detachment if necessary, and use
the original normal window-close path. The fallback never supplies a
file path; a genuinely accepted durable backup remains governed by the
shared service. This hardens a concrete unbounded-completion weakness,
not a proof of the reported event's root cause.

The actual Settings/Data backup entry is also tested with a delayed
fake native completion and refresh gate: cancelled or failed picker
does not refresh/write, reopens controls, can retry, and the worker can
settle independently of the next UI frame; a successfully accepted retry
produces a verified synthetic archive only after release of the drain.
There is no production account, real data or forced close.

#### Follow-up cloud evidence and native re-test

Final focused Linux Go tests passed three consecutive repetitions of all
ten selected test functions, including the original account scope and
compact catalog/holdings cases, the new exact pointer action after the
compact Back, portable native filename/callback checks, invalid backup
and settings round trip, and the new backup-worker drain regression
(7.871 s total). Actual catalog semantic rectangles on the 900×600
English/light and dark frames were third-row Details y=495–527 and
Edit y=495–527 (73px bottom reserve); Simplified Chinese/light and dark
were y=543–575 (25px reserve). All 32px action heights and original
assertions passed. The full shared data adapter suite, including six
single-file suffix cases, passed (0.565 s).

The follow-up's Gio vet and fixed Linux development preview build also
passed. Its actual isolated package launch, duplicate-instance refusal,
ordinary window close and reopen smoke passed again on a fresh
Harbor Sample Household. The read-only authoritative counts (1 household,
1 account, 7 values, 0 holdings, 0 instruments, 6 activities, 6 effects)
and ordered-row SHA-256
`12a5ddc2a61e2b6bba90b1c7e02e125b20707f75f2fbb2da7ff49b3d497a90a3`
were identical before/after/reopen. This exercise did not invoke AppKit,
a Mac save panel or specialist Linux/Wayland behavior. The final whole
nested Gio suite (`go -C experiments/gio test -mod=readonly -count=1 -p 2 ./...`)
passed every package: desktop 123.723 s, History 3.244 s, Pilot 5.826 s,
i18n 0.212 s. New native Objective-C compilation remains a Mac gate.

#### Saul's subsequent native evidence: aa2f5ee3 + main eca68d3

Saul built a clean three-way combination of the unpublished follow-up
`aa2f5ee326635aa0760958955289ba1d5fe99fe2` and main
`eca68d3ac9bb1b735d6e91e2f94aa6017332c768` on the same Mac mini.
Native packaging passed. The 900×600 catalog and default filename/output
Go tests passed three times each. These facts are not an interactive Mac
backup/restore or Quit pass.

The original Accounts filter test still failed 3/3, consistently:
`calls=0`, requested filter empty, `route=accounts`, Ledger filters retained the
previous **closed** holding's instrument ID, `correctFocus=false`.
The semantic rectangle for **View instrument history** was
`(264,1368)-(418,1400)` and the actual list position was
`{BeforeEnd:true First:0 Offset:0 OffsetLast:-16 Count:13 Length:1562}`.
This narrows the failure to the action being clicked before any navigation or
filter application. The shell reserves a 16 dp bottom content inset at this
scale, so its list clip ends no later than y=1384 and the old semantic
rectangle's midpoint was exactly y=1384, outside the half-open clip.
Gio records extra invisible list children for focus traversal: their semantic
bounds are not evidence that a mouse click is reachable. The old test helper
treated `Max.Y == window height` as visible and did not scroll.

The next follow-up develops on the exact `aa2f5ee3` parent without
rewriting either previous commit or merging main. Only the account test's
interaction helper changes: it sends real pointer Scroll events inside
the current account list, reacquires the enabled named button after
virtualization, and requires its entire rectangle and top/centre/bottom
hit-test points to be owned by the intended semantic button (or its
children), with stable consecutive frames, before physical click.
No product menu, navigation, filtering or business logic is changed.

A platform-independent clipped-target regression dynamically positions
the old click on the list's exclusive bottom edge. On all three cloud runs
the clipped button bounds were `(264,1365)-(423,1397)`, list
`First:0 Offset:0 OffsetLast:-16 Count:13 Length:1556`, window height 1397,
clip bottom 1381. Intentionally clicking the old midpoint correctly
produced **zero** callbacks, left the requested scope empty, Accounts
active, and retained the previous full closed-holding Ledger filter.
A real 100px wheel event moved the button to `(264,1265)-(423,1297)` with
list `First:0 Offset:100 OffsetLast:-28 Count:15 Length:1577`.
Then the actual pointer clicked the reachable button, exact callback/focus
and complete Account/Instrument/Kind/Kinds/From/To equality passed,
and Back restored the original holding. High-density and compact repeats
with actual clicks also passed. This independently reproduces the reported
Mac failure mechanism; there is no evidence of an unreachable product
menu or a wrong scope after a reachable click. The earlier independently
reproduced Back-focus fix stays in place.

Three consecutive runs of the enhanced scope test, exact holding dividend,
900×600 catalog, and native Save filename test passed (3.007 s total).
Before the subsequent restore-exit change, the complete Gio suite passed
(desktop 115.871 s) and vet was clean. The final combined candidate has
separate test results below; Mac-specific rerun of its exact SHA is required.

#### Subsequent native restore-exit finding (same source combination)

Saul reported isolated native GUI backup actually wrote the file and Data
showed Verified. Restore correctly opened the preview; after acknowledgment
and typing RESTORE, Replace and quit wrote the replacement and retained
old-database copy, with `state=replacement-installed` in recovery logs.
The QA process remained alive, AX calls timed out, and the normal exit gate
did not pass. These are separate data-file and process-state observations,
not native restore/quit/restart acceptance.

Static tracing of the pinned Gio 0.10.3 event loop found the two restore UI
owners supplied a callback directly invoking `Window.Perform(ActionClose)`.
The successful result is polled in frame layout (as is the explicit Quit
button on blocked startup). `Window.Perform` synchronously uses
`Window.Run`; the driver's delivery loop can service that call while the
current FrameEvent is still awaiting `Frame`. The Darwin driver calls
AppKit `performClose:` synchronously, triggering Closing/Destroy processing
that can retire the GPU and driver before the pending frame completes.
The nested FlushEvents guard also prevents immediate normal event delivery
in that state. Installation precedes this close request; the source does
not show an inherent post-install shared recovery/write lock cycle.
This is a concrete unsafe ordering, consistent with the observation; no
native hang stack was provided, so do not treat it as a proven sole cause.

The combined follow-up replaces in-layout native closure with a one-shot
frame-owned close intent. Successful confirmed restore, explicit Quit
after a fenced failed restore and the ordinary blocked-startup Quit
record the intent, without requesting native close in layout. Both window
owners submit/acknowledge Frame, publish accessibility and (in the main
window) finish titlebar publication, then dispatch the pending intent
once. Darwin queues the normal sheet-aware owner close on AppKit's main
queue, verifies the live window/token, rechecks ownership through
detachment and calls the existing `performClose:` route; the Go owner
continues Event polling for Closing/Destroy. No terminate/force/timeout
kill or new recovery writes are introduced. The replacement/restart fence
and skipped outgoing preference flush remain intact.

`TestRestoreCloseWaitsForAcknowledgedFrame` models a driver with
an outstanding Frame: normal and blocked successful restores, failed
restore requiring an explicit Quit on both hosts, and ordinary blocked
Quit all enqueue ClosingEvent then DestroyEvent only after acknowledgment
and the required native publication. Duplicate frames/requests do not
dispatch another close. `TestNativeProgrammaticCloseQueuesOwnedWindow`
is a source contract guard on async owner-scoped Darwin dispatch. The
actual Settings and first-launch restore frame regressions still verify
synthetic replacement and reopening. These are Go driver/event and
source checks, not native shutdown evidence.

Final combined focused checks ran ten selected functions three times,
including both new driver/source regressions, real synthetic backup/
restore and first launch, Accounts hit testing, catalog, native filename,
and pending-worker drain; all passed (9.056 s).
The final combined whole Gio module suite (`go -C experiments/gio test -mod=readonly -count=1 -p 2 ./...`) passed every package (desktop 120.295 s, History 3.468 s, Pilot 5.280 s, i18n 0.216 s); the full Gio vet passed. The Go source/driver checks do not establish new native AppKit compilation or normal native restore exit.

#### Native ClosingEvent without DestroyEvent

Saul's actual Mac mini 27.2/arm64/SDK 27.2 run of `ccfe6de74680` with
main `eca68d3` passed native packaging, both targeted regressions three
times, and the full Mac Gio suite. Backup wrote and verified the
synthetic file. The confirmed replacement was installed, but the process
again did not exit. The prior after-frame asynchronous close was
necessary for safe frame ordering, but did not resolve this liveness
failure.

The native process sample (2,498 samples) showed the AppKit main thread
idle in NSApplication.run's event wait, not in performClose or a
synchronous delegate callback. The Go goroutine dump showed the UI owner
parked in Gio eventLoop.Event with no restore worker or cleanup wait.
Saul's additional isolated diagnostic build traced successful
RestartRequired, the consumed result, close intent and frame completion,
native token/owner matching, no attached sheet, performClose, and Gio
ClosingEvent, followed by the view no longer having an owning window.
There was still no DestroyEvent. This excludes the proposed lost-frame,
missing-close, token/sheet and Go teardown explanations. Pinned Gio
v0.10.3 emits its DestroyEvent from GioView.dealloc; which AppKit or AX
reference delayed deallocation was not established.

The new fix observes NSWindowWillClose for the actual main window (weak
observer owner, token/attachment-generation check) and delivers an
exactly-once Go close-completion channel. A ClosingEvent alone is not
terminal, picker/About closures and view detachment are not terminal, and
normal Gio DestroyEvent/error is still handled. In both normal and
blocked hosts a single requested-event reader preserves the live
frame/flush ordering. On confirmed native closure the UI owner returns
through its existing shutdown defers; the reader drains driver-only
events (including empty-frame acknowledgment), stopping at a real
DestroyEvent or ordinary process exit. There is no timer, forced window
release, fabricated DestroyEvent, forced process termination or new
database operation. Non-Darwin retains direct driver Event polling.
Tests model missing/delayed Destroy, aborted/not-yet-confirmed closure,
frame ownership, real Destroy errors and late/duplicate owner callbacks.
The portable close-event/worker regressions passed 20 runs (0.479 s);
the combined native source-contract, driver, worker, synthetic backup/
restore/first-launch, and prior Accounts/catalog focused tests passed
three runs in the Linux Gio environment (6.645 s).
Native clean exit is still **unverified** until Saul tests the exact next
candidate combined with current main `6a5aec60`.

For Saul, fetch and check out the **exact new PR head**, record its SHA,
then use the established Mac development QA environment and repeat these
focused tests with verbose output (including the full requested/actual
filter and route diagnostic if any failure occurs):

```sh
go -C experiments/gio test -mod=readonly -count=3 -v ./internal/desktop \
  -run '^(TestAccountPositionsFilterAndScopedInstrumentHistory|TestPortfolioCatalogActionsTrailAt900x600ShellViewport|TestRestoreCloseWaitsForAcknowledgedFrame|TestNativeWindowClosure.*|TestWindowEventReaderPreservesFrameOwnerAndRealDestroy|TestNativeWindowCloseSignalCorrelatesOwner|TestNativeWindowCloseObservesOnlyActualOwningWindow)$'
go -C experiments/gio test -mod=readonly -count=1 ./...
go -C experiments/gio vet -mod=readonly ./...
sh experiments/gio/preview-macos.sh --build-only
```

Use the same existing app identity, isolated synthetic ledger and settings
and the stepwise [native interaction procedure](stage7-native-qa.md).
Record panel visibility, filenames, selection, observed path/file counts,
return focus and/or redacted error at each step. Include both direct
navigation and the Cmd+Shift+G location chooser, then cancel/confirm/quit
as separate independent copies. Never assume a disappeared panel equals
successful Save. Interactive paired QA and formal cutover are **not**
accepted by this cloud evidence.

Full release signing/notarization, distribution, default-shell selection,
real-dataset migration, release/cutover drill and specialist platform work
remain explicitly deferred. A green Go suite cannot close a native UI gate.
