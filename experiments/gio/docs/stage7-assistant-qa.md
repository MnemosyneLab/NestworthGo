# Stage 7 desktop assistant — capability and acceptance record

## Reference and scope

Reference baseline: `15216c35` (merged #310; #311 removes the separate Darwin
build job). The production Wails executable actually opens the desktop runtime
in `cmd/nestworth/assistant_runtime.go` and binds `internal/wailsapi/airuntime`.
The old closed capability-status adapter (`internal/wailsapi/assistant`) is not
proof that the current desktop assistant is disabled as a product feature. The
mobile page guide is still deliberately separate and has no household-wide model
runtime binding. The reference UI is `frontend/src/features/assistant`, its
`Settings → Agent → Built-in AI credentials` entry, and the contracts in
[built-in AI runtime](../../../docs/architecture/builtin-ai-runtime.md),
[voice input](../../../docs/architecture/ai-voice-input.md), [model selection](../../../docs/architecture/ai-model-selection.md)
and [usage](../../../docs/architecture/ai-usage.md).

| Reference entry / contract | Gio candidate | Evidence and limitation |
| --- | --- | --- |
| Normal desktop startup / host binding | `internal/assistantdesktop.Open` is now the shared Wails and Gio owner. Canonical database path plus household identity binds the private sidecar. SQLite configuration credentials, usage store, engine, lease validation and fixed provider are unchanged. Missing household stays unavailable until restart. | Existing Wails host startup test remains applicable; shared runtime tests cover the authority. No real provider or account was contacted. |
| Header → Assistant | Localized trigger, wide right dock, narrower modal sheet using the existing Gio sheet, expand/collapse, close and focus restoration. Composer stays available independently of history scroll and follows theme; the draft survives dock/sheet transitions. | Synthetic Gio frame test opens the actual header entry and Open AI Settings link. Initial run passed. Native window width, dock composition and focus need Saul's candidate run. |
| Setup, disabled, model removed / settings jump | Status is the shared runtime snapshot; no model calls at startup, open, poll or reopen. Settings Agent link selects the real Settings section and clears a departing credential draft. Configuration and write-only credential edits are implemented in `settings_ai.go`. | Initial native-frame simulated header/link test passed; settings-side credential tests are recorded separately. |
| Chat, selection, history | Create, choose, rename, confirm/delete a conversation, explicit Send, cancellation, inspect, paged earlier turns. Shared `SelectModel`, reasoning catalogue and configuration revision fence. Error refresh reconciles persistent state without replaying a question. A UUID names each explicit submission. Conversation and latest-run usage use the same shared Usage query/report formatter as Settings. | Initial fake-engine chat/cancel/reopen and draft-preservation frame tests passed. Final changes and new permission/capture tests require consolidated candidate rerun. Live entitlement, pricing reconciliation and provider responses are not verified. |
| Read-only / Read & Write | Runtime `SetFullAccess` with current epoch/revision. Visible household-wide financial-write disclosure; model tools use the exact existing closed-world read or shared ReadWrite registry, never a second ledger writer or external MCP token. A mode/configuration/key change revokes capability sessions. Startup restores Read-only. | Shared runtime tests are the business authority tests. Added candidate frame test selects permission, checks the actual run context, and verifies Read-only after reopening. |
| External effects and refresh | Shared in-process session callbacks relay completed general or reconciliation changes into the same frame-owned refresh events as other integrations, including hidden page read retirement. No MCP setting or credential is modified. | Shared registry/receipt tests plus consolidated Gio workspace invalidation tests. Native cross-page UI after a locally simulated AI write still needs a candidate run. |
| Page context and navigation | Runtime selection hint for Overview/Accounts and account detail, optional current lease on Send; consume the one-shot intent only for the unchanged source visit and workspace version. Exact typed page/Return trend target, dates, valuation, scope, cash and display mapped to existing native navigation; check destination before reporting opened. | No shell/browser automation or user-supplied route IDs. Original Wails/runtime navigation tests and candidate Gio frame checks. |
| `inspect_page` | Capture the actual laid-out business subtree via the existing Gio semantic/control bindings, not screenshots or guessed labels. Independent semantic router does not replay event handling or alter native accessibility ownership. Stable snapshot ID for unchanged visible content (route/visit, workspace version, bounded nodes); no editor values, drafts, masked keys, Settings, assistant conversation, hidden confirmation or protected surfaces. Only current mounted, enabled controls have opaque refs. | Candidate capture-redaction test; backend checks size, freshness, epoch/revision and key taint. The observation is intentionally bounded (256 visible elements, ≤80 choices per picker, aggregate byte budget); inactive/off-screen content is not presented as captured. |
| `operate_page` presentation | Audited Return/Asset tabs; analysis scope/target, valuation, cash, account/currency/class/member/instrument filters and civil-date inputs; date presets and period stepping; more/reset/clear/remove filters; Return trend display and Contribution grouping/sort; asset category; Wealth History capture mode, comparison date/swap, trend/load and lenses; read-only Accounts, Overview allocation/category/account links and Wealth allocation drilldown. Explicit owner registration dispatches the **same** current control callback/direct page method synchronously, not arbitrary clicks. Choice refs come from the current picker; dates reuse `DateOptions.permits`. Existing shared page-host lease/claim checks, no delayed event replay. Compact obscured business controls are not advertised. | Tests cover the typed page host contract and the actual localized Return trend tab operation. Native support of the whole presentation slice is not yet verified. |
| `operate_page` Full draft slice | Ordinary unlinked Ledger money-added/removed record entry, corresponding draft type, account/currency/reason choices, amount/note and allowed date, Cancel and Preview. These are explicitly marked Full (not presentation), require current revision and an actually open ordinary draft, and expose no draft when the sheet is busy, linked, uncertain, posting or another editor is active. The existing review remains visible and its financial confirmation is human-owned. No raw key/event injection, financial formulas or persistence changes are in this bridge. | Supported native **subset**, not complete Wails generic business-control parity. Transfers, debt, Holdings, investments, managed products, corrections/reversal, reconciliation, directory/catalog writers and maintenance write confirmations remain manual in Gio's displayed UI; the shared Full registry remains available for its existing preview/commit contracts. Security, access, credentials and restore never gain assistant UI operation targets. |
| Transcript and receipts | Chronological prompt/reply, common Markdown headings, ordered and unordered lists, quotations, fenced code, paired inline markup and financial tables (stacked header/value rows at compact widths) in shared Gio typography; inert external links/HTML; expandable bounded tool input/output and truncation labels, localized operation outcomes, unknown outcome warning. Runtime/registry remain authoritative for success and retry. | Inline markup is normalized to clean text rather than styled across a line; nested/complex Markdown and interactive link/HTML behavior differ. Links/HTML remain exact inert text to avoid dispatching provider-authored destinations or content. Raw response/evidence remains preserved in history; diagnostic tool identity is retained. Native reading/scrolling ergonomics still unverified. |
| Microphone → draft | macOS AVFoundation permission prompt and memory-only 16 kHz mono PCM WAV (≤120 s, ≤8 MiB), permission deadline, stop releases input before calling shared `Runtime.Transcribe`; cancellation never auto-sends. Epoch/revision/conversation change, close/minimize/restore/shutdown discard late recordings/results; a cancelled recorder must drain before a new one can begin. The four `.lproj` permission descriptions are included in the existing Gio development bundle, not a separate identity. Unsupported platforms disclose unavailability; no Linux voice specialist work. | Fake recorder/transcriber test verified append-to-current-edited-draft, no chat send, and close-before-stop cancellation. Actual AVFoundation build, OS prompt, audio quality/permissions and native mic indicator have not been exercised here. |
| Restore and shutdown | Recovery calls the same `FenceForRestore` under the exclusive restore gate (nonblocking revoke and namespace purge), and runtime close drains outside it before closing the database. UI workers cancel/join; configuration and Full authority fail closed after restore. | Shared lifecycle tests, existing Wails host reopen test, synthetic Gio reopen. Native restore and quit coordination recorded with startup QA. |

## Cloud evidence

Linux cloud, Go 1.27.4, shared module/build cache. The workspace-local Gio
native development headers were extracted for checks; neither the system nor
CI infrastructure was modified. All assistant fixtures use a temporary
synthetic SQLite configuration repository and private assistant sidecar, a
synthetic credential string, and deterministic engine/transcriber callbacks.
No model account, production credential, real ledger, network provider request,
or actual audio recording was used.

The cloud focused frame suite ran against the shared local runtime with
no live credential or model request:

```sh
go -C experiments/gio test -mod=readonly ./internal/desktop \
  -run '^(TestGioAssistant|TestAssistantMarkdown)' -count=1 -v
```

- `TestGioAssistantHeaderSettingsAndChatReopen`: passed (0.52 s), no implicit
  provider call, Settings action, explicit request once, response and
  conversation reopened under a fresh epoch.
- `TestGioAssistantCancelAndCompactDraft`: passed (0.37 s), compact close/reopen,
  draft preserved, active fake engine cancelled and no replay.
- `TestGioAssistantVoiceAppendsDraftWithoutSending`: passed (0.15 s), edited
  draft preserved, one fake transcription and zero chat calls; closing a
  second recording generated no new transcription.
- `TestGioAssistantAuditedPageTabOperation`: passed (1.31 s), actual localized
  Return trend tab operated through the current presentation lease.
- `TestGioAssistantPermissionSelectionAndReopen` and
  `TestGioAssistantCaptureOmitsEditableValues`: passed (0.65 s and <0.01 s),
  scoped capability and startup Read-only, no editable values in capture.
- `TestGioAssistantFullLedgerDraftPreviewAndCancel`: passed (5.19 s), actual
  synthetic Ledger entry, Read-only could not obtain draft operation, Full
  selected account/amount and reached Preview; human confirmation remained
  unadvertised and Cancel wrote zero activities.

- `TestAssistantMarkdownFinancialBlocks`: passed (<0.01 s), exact decimal
  text, escaped separators, identifiers and inert external links/HTML, safe
  common table/list/quote/code rendering.

These focused results include the final shared-column and Markdown
refinements. See the
[consolidated evidence](stage7-parity-acceptance.md#automated-commands-and-disposition)
for the exact final integrated result and the four-language catalogue guard.
An earlier test found ambiguous duplicate static/control names; the probe
now checks the actually advertised action and opaque ref, while checking all
same-name nodes for unavailable Read-only and final-confirm operations.
A passing frame harness is not a Mac interaction or AVFoundation result.

## Saul's reproducible native checks (candidate PR SHA)

Use the [existing isolated native QA rules](../../../docs/development/local-workflow.md#isolated-native-development-qa)
and [paired synthetic exporter](stage6-desktop-qa.md#stock-macos-pair-on-synthetic-data).
Record the tested commit SHA, platform/SDK, Go version, locale/theme/window
size and the synthetic fixture name; build only the established development
Gio app (`Nestworth Gio.app`, `com.nestworth.gio`). Do not replace the shipping
app, sign/notarize a distributable, or copy the real ledger/settings/Keychain.
Verify `NESTWORTH_DATABASE_PATH`, `NESTWORTH_SETTINGS_PATH` and the synthetic
household marker on every launch. Use `preview-macos.sh --build-only` and the
existing isolated launcher. The fixed bundle must contain the four localized
`NSMicrophoneUsageDescription` resources and no new application identity.

1. From a fresh disposable fixture open the normal AI header. Verify the setup
   notice and keyboard Open AI Settings entry. Cancel a credential edit and
   check zero configuration writes. Use a synthetic-only credential/config to
   inspect the Enabled/Disabled state, model and reasoning picker, Read-only
   default, Read & Write disclosure, disabling/restarting and stale model
   notice. Do **not** press Send against the real provider. Verify the key is
   never rendered back and a discarded draft does not survive leaving Settings.
2. Test wide (≥1280 dp) dock, expansion, compact 665×480 sheet, theme/language
   (en, ja, zh-CN, zh-TW), Tab traversal, picker focus, Escape and return focus
   to the header; ensure existing page confirmation blocks opening the panel.
   Exercise draft create/rename/delete-confirm and cancel (no provider needed);
   reopen the isolated sidecar and verify the intended conversation changes.
3. Run the candidate fake-engine/frame tests on the Mac as well. These exercise
   deterministic Send, Stop, permission context, typed page read/operation and
   synthetic transcription without a third-party account; distinguish them
   from the native GUI checks above. The live model entitlement/response and
   native simultaneous autonomous operation sequence are not verified by a fake.
4. With the configured **synthetic-only** credential, use the stock native
   microphone button to exercise OS permission allow/deny/revoke, permission
   cancellation, Record then Cancel, panel close, minimize, and normal quit.
   The actual microphone indicator must go out and no audio should be sent.
   Do **not** Stop a recording against the live provider. End-to-end native
   Stop/upload/append needs a controlled local test-provider build or approved
   deterministic native test seam; record it separately from the stock build.
   For automated tests use the fake recorder/transcriber. Actual provider
   processing/retention and real microphone waveform quality remain unverified.
5. For Full draft/page actions, repeat the fake current-frame tests on the
   candidate and use native ordinary Ledger manually to check the corresponding
   controls: no confirmation or financial posting from merely opening, editing,
   cancelling or previewing. The visible confirmation is still required for a
   manual UI posting. Do not experiment with actual financial data, external
   credentials or unauthorized providers. Native operation sequences using the
   live provider are outside this isolated run.
