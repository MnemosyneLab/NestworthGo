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

Final integrated candidate: `go -C experiments/gio test -mod=readonly
-count=1 -p 2 ./...` passed every package (desktop 128.766 s, History
5.071 s, Pilot 5.957 s, i18n 0.174 s). This includes the original compact
portfolio, layout, correction and cross-page regression assertions,
new assistant Markdown and final lifecycle tests. `go -C experiments/gio
vet -mod=readonly ./...` passed. The stock development preview build and
isolated actual window smoke above passed. Native reports must record
their actual reviewed candidate SHA (PR head).

Full release signing/notarization, distribution, default-shell selection,
real-dataset migration, release/cutover drill and specialist platform work
remain explicitly deferred. A green Go suite cannot close a native UI gate.
