# Stage 7 — local MCP integration and external refresh QA

## Entry-point inventory

Reference: Wails
[`AgentSection.tsx`](../../../frontend/src/features/settings/AgentSection.tsx),
[`queries/agent.ts`](../../../frontend/src/queries/agent.ts),
[`cmd/nestworth/main.go`](../../../cmd/nestworth/main.go) and the shared
[`mcpserver.Service`](../../../internal/mcpserver/service.go). The baseline is
`15216c35` (#310, including #311). The Stage 6 evidence for ordinary
financial workflows remains historical evidence at its recorded build; the
external MCP listener and its settings entry were absent in Gio at this
baseline. They were not an intentionally unsupported Wails feature.

| Wails entry / capability | Candidate Gio implementation |
| --- | --- |
| Settings → AI / MCP → Local connection | Status and default off; actual loopback endpoint and optional Instance ID details. Status and metadata-only recent operations refresh while the tab is active (5s interval; refresh on a write notification). |
| Agent permissions → Read only / Read & write | Local draft, explicit Enable/Apply, warning that write permission is not renewed approval for each write; selection/cancellation alone does not authorize access. The same shared MCP tool discovery and preview/commit contracts are used. Applying a changed permission rotates the bearer credential. |
| Show connection configuration → Copy / Hide | Explicit reveal of the shared JSON configuration, selectable read-only text and native clipboard request. Hide, changing permission, Disable, leaving the tab or page and a stopped listener clear displayed plaintext; a delayed result from a retired panel cannot reveal it again. Credential values are never part of navigation or preference drafts. |
| Recent agent operations | Existing last-20 metadata-only summaries (tool, status, timestamp, operation ID), without arguments, results or credentials. Poll/read failures do not hide connection management; stopped/error states remain actionable. |
| Disable and revoke access; quit / reopen | Shared service owns persisted permission, token, listener and operation receipts in the correct configuration repository and isolated settings/database namespace. Ready startup resumes opt-in access; port/config failure is nonfatal and retryable. Quit closes/drains the service before database close. Restore fences the **current running generation**, not a blocking drain under the exclusive write gate. It does not durably disable MCP or rotate the configured token; the restored preference controls Resume after restart (same Wails contract). No second database handle, alternate writer, or broader listener/address was added. |
| Mounted and hidden views after an external write | The existing broad workspace-data callback and separate reconciliation-only callback feed frame-owned invalidation. Broad changes reread active financial, Directory, analytic, quote/health, and reconciliation reads; hidden visits cannot revive stale analytic references/captures. Analysis keeps its current month/scope, and a review/draft is not dismissed by an external callback. Session attestations do not stale unrelated financial captures (the existing combined task-count read updates its reconciliation count). Async repair completion and the mobile/assistant mutation callbacks share this presentation bridge. |

The Gio controls use the existing cards, select, shared text editor, buttons,
native clipboard command and theme palette. The four languages use the Wails
Agent copy. The layout stacks connection details and actions so they remain
reachable in a compact scrolling window. No production credential, external
provider, or real household ledger is needed for these tests.

## Cloud executable checks

The focused Gio tests use the normal Settings/sidebar entry in the frame
harness and a real SDK Streamable HTTP client against the existing
authenticated loopback server and a temporary SQLite ledger containing a
synthetic household. They use the production application/service wiring. The
client token is never printed or retained in the report.

Cloud used the shared workspace Go caches and workspace-local Linux build
headers, not a change to CI or the host's release toolchain. Focused frame
iteration used `-vet=off` while the source was changing in parallel; the
normal consolidated candidate checks include vet. The commands below are
the portable focused reruns without that development-only switch.

```sh
CGO_ENABLED=1 go -C experiments/gio test -mod=readonly -count=1 -v \
  ./internal/desktop -run '^TestGioMCP'
go test -mod=readonly -count=1 -v ./internal/mcpserver \
  -run '^(TestHTTPDiscoveryAndReadOnly|TestDirectoryWritesAndDurableRetries|TestPermissionChangeRevokesTokenAndDisablePersists|TestImmediateEnableDisableReleasesListener|TestFinancialContextActualRestoreRevokesFrozenResult|TestReconciliationSessionToolPermissions|TestBoundedReadRestoreAndPermissionRevocation)$'
go -C experiments/gio test -mod=readonly -count=1 ./internal/i18n \
  -run '^(TestCatalogCoverage|TestFormattedMessagesAcceptCallerArguments)$'
```

| Case | Expected / checked outcome |
| --- | --- |
| Settings lifecycle and external Directory write | Cancelling the permission picker leaves the application version and listener unchanged. Enable read-only; the SDK reads context and cannot call a write tool. Show/Hide and navigation Back clear the JSON. Selecting read/write leaves the existing listener unchanged until Apply. Applying rotates the token; the old credential is rejected. With Directory open, create one synthetic member and retry the same operation ID: exactly one row and one broad invalidation. Settings shows one metadata-only succeeded receipt. Quit, reopen the database and MCP runtime: member, permission, working connection and receipt persist. Restore fencing rejects the prior connection; simulate an occupied local port and retry via Enable; Disable and reopen stays off. |
| External financial posting | Abandon a preview without an activity/invalidation. Commit one income of USD 12.3456 and retry its original operation ID while Overview is open; the mounted authoritative read changes from zero to exactly 12.3456. Navigate to Ledger and verify one additional activity, its exact note and one invalidation. |
| External read scope | A reconciliation-only event leaves hidden financial references and captures usable; a broad event marks the hidden trend capture and Return/Asset analysis references stale, without navigation. |
| Retired secret reveal | Inject a controlled local delayed response and leave the panel before the result; no secret is displayed after completion. |
| Shared MCP contract | Seven focused service tests passed in cloud: read-only discovery, durable directory retry, permission/token revocation and persisted Disable, immediate listener cleanup, actual restore revocation, reconciliation permission, and bounded-read-generation revocation. |
| Localization | Complete catalog and format-argument checks passed in cloud for all four languages. |

The focused cloud rerun passed all four Gio tests (package time 1.716s),
including compact 665×480 action reachability in light/dark appearance for
all four locales. An earlier scope-test fixture set a Trend capture but left
the page's default Allocation lens selected; the corrected fixture selects
the actual Trend lens rather than changing the expected invalidation
contract. The shared seven-test MCP selection passed in 1.652s.

The frame tests and shared Go tests are **not** a native macOS run. Native
copy/paste, focus, real window compact layout and shutdown are separate gates.
The central Stage 7 acceptance report records final head-level test status.

## Reproducible native macOS candidate steps (Saul)

Use the same candidate SHA as the PR's code under native acceptance; record the
actual build SHA, OS/SDK, architecture, language, appearance, logical window
size and toolchain. Follow
[isolated native development QA](../../../docs/development/local-workflow.md#isolated-native-development-qa)
and the [fixed development preview instructions](../README.md#persistent-test-data).
Build the opt-in `Nestworth Gio.app` (`com.nestworth.gio`) with the existing
development preview script. Do not overwrite the shipping app or use its
settings, database or credential namespace. Before launch verify the actual
bundle identity, resolved `NESTWORTH_DATABASE_PATH` and
`NESTWORTH_SETTINGS_PATH` paths in a fresh disposable QA directory, a closed
synthetic ledger and synthetic household marker. Keep separate independent
copies for restore and error cases. No formal distributable or release
signing/notarization is part of these checks.

1. Open Settings → AI / MCP. With a fresh profile, verify MCP is off and Read
   only is selected. Navigate by keyboard (including Tab and Escape on the
   permission selector); select a draft without Enable/Apply and navigate
   away; check no listener or financial write. Repeat visually in compact
   (~665×480) and normal windows, light/dark, English/Simplified Chinese/
   Traditional Chinese/Japanese. Keep the page scroll usable.
2. Enable in Read only, expand connection details, Show configuration and Copy.
   Use a synthetic local test MCP client with the copied configuration on
   **127.0.0.1** only (never paste it into a public service, terminal log,
   screenshot or report). Check read-only tool discovery and `get_context`.
   Confirm the synthetic household marker before any write attempt. Check
   the read-only tool set does not include `create_member` or
   `commit_plan`. Hide, reveal again, leave Agent or Settings, and Back:
   the configuration text must not remain displayed. Copy/paste must
   reproduce the actual JSON locally.
3. Select Read & write without Apply first, verify the old read-only
   permission remains, then Apply. Verify permission warning and that the
   old connection cannot read anymore. Use only the newly copied config,
   still with the verified disposable household.
4. Keep Directory → Members open. In the local synthetic client run
   `create_member` with a fresh operation UUID and input name
   `Synthetic MCP native member`; retry exactly the same operation and
   confirm only one member appears. Follow the metadata-only succeeded
   receipt in Settings. Separately exercise the financial posting path
   from the automated fixture: abandon a reviewed cash income, then post
   one with a fresh valid review and operation ID, retry exactly once,
   and compare Overview, Account and Ledger amounts/time/note to a
   WAL-aware read-only check. Do not reuse a real account or amount.
5. Keep an analysis period or Directory scope open while a compatible
   synthetic external change is made. Check the page is refreshed without
   changing the selected period/scope; navigate away and back to verify
   a hidden capture also rereads. Check a reconciliation-session-only
   attestation updates the session/list/count without resetting unrelated
   analysis. Capture the semantic state, not the connection credential.
6. Quit normally and verify the listener stops. Reopen the same verified
   isolated paths and confirm the previous enabled mode, working connection,
   member/ledger effect and operation receipt. With a fresh independent
   profile copy, occupy the saved port using a controlled local test listener
   while Gio is not running. Launch: the ledger remains available and the
   settings panel shows the port error. Release the port and press Enable.
7. Disable and revoke access; verify the previous endpoint is stopped,
   configuration isn't shown, and reopen stays off. On a disposable
   **separate** restore scenario with an enabled client, confirm restore
   through the actual backup flow and verify prior requests are fenced in
   the running generation. Restore does not by itself permanently rotate a
   persisted token; use Disable or permission Apply for durable revocation.
   Validate the restored database and runtime state from the normal launch
   path, never by writing to a live ledger externally.

Keep screenshots/recording of nonsecret UI and exact synthetic readbacks;
identify the native verification that actually ran. Do not equate a Linux
frame/service pass or development build with a native macOS pass.
