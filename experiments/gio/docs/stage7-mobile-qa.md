# Stage 7 — mobile connection and shared service evidence

This record covers the Gio development preview, not the shipping Wails app or
distribution/cutover. Inspection started from `15216c35e5be5293beaf6340a4a87acad1f84057`
(including #310 and #311). Cloud checks use Linux amd64, Go 1.27.4, isolated
SQLite ledgers and loopback listeners. Native macOS and a physical phone are
separate acceptance environments.

## Entry inventory and ownership

| Supported Wails entry | Previous Gio state | Gio candidate | Evidence |
| --- | --- | --- | --- |
| Settings → [Mobile access](../../../frontend/src/features/settings/MobileAccessSection.tsx): enable, literal private LAN address + port, token show/hide/generate, apply and status | No control | Own unsubmitted connection draft, masked token, shared generated token, explicit Apply, localized field errors and running/stopped status | `TestSettingsMobileAccessDraftRetryAndExternalRecordRefresh`; native panel pending |
| Pairing link and address-only QR | Absent | Open address, copy address and QR bitmap with four-module quiet zone, conventional black on white in either theme | Frame and runtime tests; native browser opening/scanning pending |
| [Mobile HTTP service](../../../internal/mobileapi/server.go) resume, configuration, session and permission gates | Not wired to Gio startup | One shared server with the ready ledger service, settings-private `mobile-access.json`, same session registry and API; default disabled | `TestMobileAccessProfileLifecycle`, shared mobileapi suite |
| App close/reopen, credential reapply, restore | Not wired to Gio lifecycle | Shared Resume, Close and RevokeForRestore; remembered grants keep their durable hash registry on normal restart and are revoked for reapply/restore | Isolated reopen and revocation tests; native application exit pending |
| Record/quote/market operations from a paired browser; active desktop reads reflect committed changes | Generic ledger-version observation for ordinary desktop pages; no mobile server | Existing closed mobile contracts and write coordinator; presentation-only change callbacks for successful confirmations and mobile latest provider results, shared history completion signal | Callback regression, fake-provider partial refresh, Gio/HTTP frame test |
| Mobile frontend assets | No mobile bundle required | macOS preview generates the same production frontend (`pnpm run build`) before Go embedding; no new CI job. Source-only builds with missing/incomplete assets leave mobile unavailable | `TestMobileAccessAssetsFailClosed`, `TestMobileAccessEmbeddedFrontend`, Python preview tests |

The explicit **Discard connection draft** action avoids ambiguous writes or
discarding unrelated General preferences. Revealing a token requires an
explicit action and leaving the panel masks it. The address copy/open actions
are separate so IPv6 addresses can wrap at compact widths; the QR contains the
URL alone, never the token. These are presentation choices. No authentication,
financial validation, receipt, session grant, or provider implementation was
duplicated in the UI.

The `mobileapi` package remains the closed HTTP boundary. It exposes neither
backup/restore nor desktop settings, Wails RPC, generic financial commands,
or the local assistant capability. Its normal browser session has Read,
Record, Market refresh and Manual quote grants; defensive reduced grants stay
tested in the shared package. The server requires a specific private IP or
loopback; it does not bind wildcard or public addresses. HTTP is unencrypted,
as explained in the existing four-language setup text. QA uses loopback only.

## Reproducible cloud evidence

Run with the existing Go module/build caches rather than new Go caches for
each check.

```sh
go -C experiments/gio test -mod=readonly -count=1 -v ./internal/pilot -run '^TestMobileAccess'
go -C experiments/gio test -mod=readonly -count=1 -v ./internal/desktop -run '^TestSettingsMobileAccess'
go test -mod=readonly -count=1 ./internal/mobileapi
go test -mod=readonly -count=1 -v ./internal/application -run '^TestMobileMarketJobsDedupeAcrossEntrypointsAndKeepPartialResults$'
python3 -m unittest discover -s experiments/gio/packaging -p test_preview.py -v
```

The three pilot tests passed in the cloud: missing assets fail closed,
generation alone writes no saved configuration, an occupied loopback port
refuses first Apply without persisting settings, releasing the port and
retrying creates the listener, serving the synthetic entry and script. A
normal login returns the supported grants and a separate bearer credential;
bootstrap before login is refused. Closing stops the listener; reopening
the same ledger and saved configuration restores a remembered grant with a
different process CSRF. `RevokeForRestore` stops the service and the old grant
does not return on resume. Disabled settings remain stopped after reopen.
The configured token file has mode `0600`. An additional embedded-frontend
test served the generated production `mobile.html` and every direct JS/CSS
reference byte-for-byte. The source-only CI case intentionally skips only this
embedded-assets probe; synthetic asset and lifecycle tests still run.

The full shared `internal/mobileapi` suite passed, including its saved-session,
permission, validation, allowlist, idempotent receipt and restore/revocation
checks. The new confirmation notification test verifies no callback on a
preview or denied confirmation and a callback on accepted confirmation; a
detached listener is not called by a receipt retry. The deterministic fake
provider latest job confirms notification after a partially successful refresh
and no notification before persistence. Four packaging tests passed, including
use of the existing binding cache and rejecting a build that lacks `mobile.html`.

The cloud frontend production build was also rerun against the candidate
worktree with Node 24.22.3, pnpm 12.19.0 and Wails CLI 3.1.0 using the existing
server-tagged binding-generation environment. `pnpm run build` generated 23
services / 200 methods, passed TypeScript, and produced the two Vite entries
after transforming 4,385 modules. Vite's large-chunk warning reported the
desktop and ECharts chunks; the mobile entry was emitted. The embedded
frontend probe then passed again against these freshly generated assets.
The opt-in `NESTWORTH_MOBILE_PACKAGE_TEST=1 go test -mod=readonly -count=1
-v ./internal/mobileapi -run '^TestPackagedMobileLogo$'` also served the
embedded production mobile logo (34,152 bytes) with its expected content type.
Generated bindings and `frontend/dist` outputs stay outside the commit.

The focused Gio Settings-frame plus loopback HTTP regression passed (a
concurrent-build check used `-vet=off`; the candidate's separate
full Gio vet run subsequently passed). It opened the actual Settings → Mobile tab, exercised Tab and
Shift+Tab between the tab and its first control, generated and discarded
the token draft without a config file, rejected a short token, retained the
draft on an occupied port, and applied on retry. The first frame run
reproduced a retry click missed when the inline field error shifted the
button on the following press. Clearing the error within the input's same
layout pass fixed that state. The passing candidate confirmed the saved
token masks, that switching tabs masks the revealed token, an address-only
QR, and access to Apply and Copy address at 665×480 in dark appearance.

With the Gio Overview visible, the HTTP client paired using the shared
contract. A mobile income preview of USD 7.125 and a denied confirmation
left the opaque ledger version and Overview net worth (USD 70) unchanged.
The accepted confirmation and repeat confirmation returned the durable
receipt, without a duplicate write. The shell consumed the external mobile
notification, the Overview became USD 77.125, the Accounts page read back
USD 107.125 and Ledger displayed the synthetic mobile receipt. A normal
close/reopen retained the same exact bank balance.

## Native acceptance still required

Use the fixed `Nestworth Gio.app` / `com.nestworth.gio` and
[isolated native development QA](../../../docs/development/local-workflow.md#isolated-native-development-qa).
Build both shells from the candidate SHA using the pinned toolchain and
`sh experiments/gio/preview-macos.sh --build-only` for Gio. Verify synthetic
database and settings overrides before opening each app. Use independent
copies from the same closed ledger and run the listeners sequentially on
the host. See [Stage 7 native QA](stage7-native-qa.md) for the general paired
procedure.

1. Open Settings → Mobile access in each app. On a fresh isolated settings
   directory confirm Stopped. Enable, enter a loopback address/port and
   generate a test token. Discard the Gio connection draft (dismiss the
   unsubmitted Wails panel); verify no new saved mobile configuration or
   ledger activity. Test invalid token/address and an occupied loopback port,
   then retry on a free private port.
2. Apply and confirm Running. Compare the address and address-only QR. On
   Gio at compact size and in both appearances, traverse the controls with
   Tab/Shift+Tab, reveal and hide the token, switch tab and back (masked),
   copy the address, and open it in a local browser. The browser should show
   exactly the mobile entry, not the desktop SPA. Test a paired device on
   a controlled trusted LAN with disposable credentials; accept the OS
   local-network prompt when needed. Scan the QR into the browser, then enter
   the test token separately. Confirm the expected synthetic household.
3. Navigate the desktop to Overview. In the paired mobile browser, preview a
   distinguishable income of USD 7.125 on a synthetic USD bank balance of
   USD 100, dismiss without confirmation, and compare the authoritative
   rows. Preview again and confirm once. Verify the desktop Overview,
   account, and Ledger receipt update while navigating without duplicating
   the write. Quit/reopen and verify USD 107.125 and one linked receipt.
   Shared read-only/session-boundary/receipt-retry checks are covered by the
   cloud service tests; the current desktop panel does not offer a separate
   reduced-grant selector in either shell.
4. Sign in to the paired test browser with Remember selected. Quit the last
   desktop window normally and verify the listener stops. Reopen the same
   isolated profile and test the remembered login; a prior process-local
   plan cannot be confirmed. Apply a different synthetic token and verify
   the previous login is revoked. Disable access and verify the listener
   stops and remains disabled on reopen. On an independent synthetic copy,
   test the documented restore workflow and ensure the old mobile session
   is revoked before database replacement.

Cloud HTTP and frame tests are not proof of macOS local-network permission
prompts, Finder launch, actual browser opening, camera QR scan, or physical
phone LAN behavior. No production data or credentials, real external service,
release signing, notarization or default shell switch is part of this run.
