# Gio and Wails remaining parity implementation plan

> Historical execution plan for #310. Its baseline labels, unverified items,
> and Stage 7 pause describe that original execution, not the present
> candidate. See the [Stage 7 entry inventory](stage7-parity-acceptance.md)
> for the current scope, including the explicit exclusion of Wails-absent
> statement-file import, and the paired reports for completed items.

This plan follows *Nestworth Gio 与 Wails 剩余对齐验收方案* (2026-11-30, pages 1–7).
The PDF uses `e22ff04bc5c7b0ff64042ea2c75d738f6f3d29f4` (#309).
Start from `9319773d8aeb99b23bce7dbdebea26e1299610b3`, which includes #309 and
removes the Gio component preview page from runtime navigation. The twelve
sidebar destinations already received alignment changes. This plan covers their
remaining acceptance and fixes justified by the resulting evidence.

Use Wails as the reference for normal workflows and the shared Go application
contracts as the authority for financial results. Compare outcomes, scope,
and actionable feedback. Record justified interaction differences with their
user impact and evidence. Existing reports apply to their recorded builds.
The starting labels below come from the PDF and indicate work to do.

## Execution order

| Batch | Cases | Start and completion conditions |
| --- | --- | --- |
| 1. Managed products and funds | A1 → A2 → A3–A4 | Begin with the native Tasks → Due Deposit → Available Funds / Accounts → Ledger → reopen chain. Use a separate seed for renewal. Finish the write readbacks and check the funds boundary cases before expanding to other workflows. |
| 2. Accounts, card import, and reconciliation | B1–B2 | Use independent write scenarios after the product chain is stable. Confirm the Wails import entry first. If supported, start with a file and an account without an imported statement for that period. |
| 3. Investment and Ledger writes | B3–B4 | Start from confirmed Wails entry points, supported commands, and the existing archived-position guard. Isolate each alternative from earlier writes. |
| 4. Analysis, data maintenance, onboarding, settings, and cross-page checks | C1–C4, D1–D3, and sidebar spot checks | Reuse prior evidence to choose boundary combinations. Give any shared-control change a single owning batch and recheck affected callers before starting another change there. |

Treat the batch boundaries as candidate PR boundaries. For each case, reproduce
at the pinned source, capture the reference behavior, classify the result, and
fix only an evidenced gap. Follow the action in the normal UI, then rerun its
affected automated checks and the paired workflow on the candidate commit.
A passing case can close with evidence. Keep shared financial defects in their
owning Go layer, adapter or route differences in the owning adapter, and
recurring control issues in their shared component. Retain independent review,
verification, and merge authorization.

## Prepare the paired runs

1. Record both build SHAs, checkout status, OS, architecture, SDK, toolchain,
   locale, theme, logical window size, ledger timezone, and evaluation date.
   Build both native apps from the same source for each comparison. Keep the
   baseline and candidate evidence labeled by their actual build SHAs.
2. Follow [isolated native development QA](../../../docs/development/local-workflow.md#isolated-native-development-qa)
   and the [stock macOS pair](stage6-desktop-qa.md#stock-macos-pair-on-synthetic-data).
   Reuse the established QA app names and locations. Quit both apps before
   updating the bundles. Verify `Nestworth.app` / `com.nestworth.dev` and
   `Nestworth Gio.app` / `com.nestworth.gio` against their actual plists.
   Resolve and verify `NESTWORTH_DATABASE_PATH` and
   `NESTWORTH_SETTINGS_PATH` and the synthetic household marker before every
   populated launch. For D1, use the preflight specified in that case.
   Keep launch and relaunch under the same isolated overrides, including when
   driving the app with native UI tools. Keep release apps, real ledgers,
   real settings, and real credentials outside the run.
3. Export a fresh seed to a disposable directory for each write branch. Keep a
   checkpointed, closed source and make separate database and settings copies
   for both apps. Use source copies again for destructive alternatives,
   cancellation, failed retries, or reruns. Record the fixture name or seeding
   command, source digest, logical dates, relevant targets, expected amounts,
   known quotes, and planned fault. The exporter creates `source`, `gio`,
   and `wails` copies for its supported profiles.

   ```sh
   qa_root=$(mktemp -d "${TMPDIR:-/tmp}/nestworth-remaining-parity.XXXXXX")
   (
     cd experiments/gio
     NESTWORTH_STAGE6_QA_DIR="$qa_root" go test ./internal/desktop \
       -run '^TestExportStage6DesktopFixtures$' -count=1 -v
   )
   wails3 task build
   sh experiments/gio/preview-macos.sh --build-only
   ```

   Use the exporter output to locate the profiles and confirm their dates.
   Extend the existing synthetic exporter through application commands if a
   required state is absent. For time-sensitive runs, verify the seed still
   falls in the intended due window in both apps. Capture exact prices and
   rates with deterministic local sources for fault cases. Record which runs
   use stock bundles and which inject test providers, clocks, or failures.
4. Run the independent cloud comparison with Linux native Gio and a Chromium
   session serving the Wails frontend against the real Go backend. Use the
   [Gio Linux launch](../README.md#linux) and
   [real browser workflow](../../../docs/development/real-browser-acceptance.md#build-and-start-the-real-http-backend)
   with another pair of copies. Record Linux native Gio, Wails Chromium with
   real backend, and native macOS Wails WebView as distinct environments.
   Report unavailable native tooling or platform capabilities per case.
5. Establish a pre-launch snapshot, then record the ready-state readback
   before opening each draft. Startup and read-only visits can materialize
   derived snapshots or publish default configuration. Compare the relevant
   authoritative rows and separately account for permitted derived changes.
   After a write, quit normally, relaunch into the same isolated files, verify
   the normal UI destinations, then quit and capture SQLite with a WAL-aware
   read-only connection. Compare exact decimal text, currencies, counts,
   business day and requested timestamp, status and link topology. Correlate
   new IDs inside each app's copy and keep inherited objects and unrelated
   rows in the comparison. Use screenshots for display and interaction.

## Batch 1 — P0 product lifecycle and available funds

### A1 — Due Deposit from Tasks through actual receipt

Earlier native checks exercised draft routing. Actual receipt from Tasks
and all downstream reads need a paired run on the execution baseline.
The [Tasks report](../../../docs/qa/gio-tasks-review-2026-11-28/report.md)
records the earlier estimate and prefilled principal. Reuse the
`seedManagedProducts` Due Deposit seed from
[`managed_product_test.go`](../internal/desktop/managed_product_test.go).
The `early-deposit-receipt` export uses that seed for a different action.
Confirm the Due Deposit target, account, dates, starting cash, and unrelated
deposit in that profile, or add a targeted export from the same seed. Calculate
expected cash from the actual baseline and chosen input, using exact decimals.

1. Open Tasks → Upcoming → Due Deposit receipt on both copies. Check the same
   contract and account, returned principal, interest, fee, transaction
   currency, and actual timestamp in the ledger timezone. Enter explicit
   nonzero interest and a fee. Compare the due estimate and actual
   preview to their respective inputs.
2. Cancel the preview. Verify zero changes to relevant cash, contracts,
   reserves, operations, and Ledger rows. Check focus returns to the opening
   action and Tasks still contains the same due item.
3. Reopen, review, and confirm once. Verify cash delta equals returned
   principal plus actual interest less fee in the receipt currency. Check the
   settlement status, product operation and activity, and any reservation
   effects represented in the preview. Verify Available Funds reflects the
   new cash and retires the settled source where applicable. Use its
   retained or linked product detail where available. From Accounts →
   Managed products and Ledger, verify the exact closed contract and
   principal and interest receipts. Verify Tasks no longer prompts for
   that settlement, and that the unrelated deposit remains.
4. Repeat the reads after normal reopen. Verify one operation and the expected
   linked activity count. Keep stale-preview and lost-response retry coverage
   through `TestManagedTermDepositMaturityReceiptMatchesWails`, beside
   `TestTermDepositTasksMatchWailsAndRouteByProduct`.

### A2 — linked term-deposit renewal

Linked renewal and atomic retry have automated references.
Use a fresh in-progress Holdings reconciliation containing a predecessor term
deposit. Use the separate `deposit-corrections` profile. Match the documented
terms and interest paid before using that script's renewal cash expectation.
For a pristine profile, derive the target cash from its measured starting
cash and the exact renewal legs.

1. Enter renewal from its product checkpoint in Tasks → Reconciliation. Review
   old principal returned, interest and fees, successor principal, fee and
   dates, maturity return, and the resulting cash difference. Review → Back
   retains the draft. Cancel returns focus and keeps the original contract,
   cash, session, and receipts unchanged.
2. Confirm with fresh inputs. Check that the predecessor settles and links to
   the successor with the exact intended principal, dates and maturity terms.
   Reconcile the signed cash effects of the settlement and opening legs.
   Follow the checkpoint receipt and each Ledger activity through both
   contracts and the product operation. Reopen and verify the same
   relationships and unchanged unrelated rows.
3. On an independent copy, reject a stale reviewed request or induce a failure
   during commit using the shared test seam. Verify atomic rollback across
   cash, contracts, activities and reconciliation links. When testing a lost
   success response, retry the same command and verify the original outcome
   is returned. Keep the linked term-deposit and locked-product renewal
   regressions and application renewal rollback coverage in scope.

### A3 — open, register, value, receive, and undo

Run the paired `account-product` and `funds-product` profiles on fresh
copies for immediate opening and registration, and
use `standalone-locked-lifecycle` or `standalone-interest-terms` for the
follow-up operations. Use the amount and date expectations specific to each
profile in the [desktop procedures](stage6-desktop-qa.md#stock-macos-pair-on-synthetic-data).

1. Start with Accounts → Managed products and Available Funds → Add product.
   Confirm the Accounts origin fixes its account. In Available Funds, test
   the single eligible account and a variant with two eligible and one
   ineligible account. Verify the choice list and the selected account and
   native balance through review. Back retains form inputs. Cancel restores
   the initiating action and preserves the readback.
2. Post an immediate opening and verify principal plus opening fee leaves the
   selected native cash. On separate copies register an already held product.
   Verify its supplied cost and current value, the acknowledgement that cash
   excludes it, and unchanged cash. In each run, use the originating surface
   to reopen the saved contract after relaunch.
3. Verify locked-product valuation, interest, actual receipt or redemption,
   linked reservation release, and recent operation history. Confirm which
   movements affect cash. Exercise grouped undo where eligible, including
   cancel and one confirmation. Read back the restored cash, contract, and
   reservation plus the linked immutable reversal. Verify unrelated
   same-name or different-currency records remain unchanged.

### A4 — rules, reservations, and inclusive dates

Confirm the supported paths in both apps and reuse
`funds-reservations` with date-boundary and missing-FX variants. Set the
ledger date and choose proceeds or reservations at the selected day and on
both sides of it. Test Today, 7 days, 30 days, and Custom, including the
exact day, day + 7 and day + 30 endpoints. Toggle early withdrawal and
compare eligibility and the selected route for each source.
Verify partial or unknown base coverage retains the known native values.
Check that due-but-unconfirmed proceeds remain outside spendable funds.

Open the exact missing rule and the exact reservation from their source
rows. Change a rule or release a reservation, then return and read the
same horizon and scope. Use the global manager to find an unavailable
source's reservation. On cancel, verify balances, rules and reservations
are unchanged. Check related Tasks dates against its own inclusive window.
Use the [Available Funds contract](../../../docs/design/available-funds.md)
and [prior native cases](../../../docs/qa/gio-available-funds-2026-11-28/report.md)
to distinguish existing behavior from new evidence.

**Owners and checks.** Gio [Tasks](../internal/desktop/tasks_test.go),
[managed receipts](../internal/desktop/managed_product_receipt_test.go),
[renewal](../internal/desktop/tasks_reconciliation_product_renewal.go),
and [Available Funds](../internal/desktop/available_funds.go). Wails
[liquidity](../../../frontend/src/features/liquidity) and
[linked product corrections](../../../frontend/src/features/reconciliation/ProductCorrection.tsx).
Shared [product operations](../../../internal/application/product_operations.go).
Inspect product contracts, operations, operation-to-activity and reservation
links, native account cash, and reconciliation receipts/links where applicable.

## Batch 2 — P0 accounts, statement intake, and reconciliation

### B1 — account creation, balance actions, archive and restore

Extend the [account baseline](../../../docs/qa/gio-accounts-2026-11-27/report.md)
beyond the account types and routes already exercised.

1. Seed a synthetic institution, owner, and group. From the institution entry,
   walk the chooser and enter type-specific opening facts for cash, holdings,
   liability, and manual-value accounts. Include one non-base currency with
   FX and a separate missing-FX example. Verify the selected institution,
   type, owner and group remain correct through review, save, and reopen.
2. Open the type-appropriate balance, debt, position, or value action. Use a
   non-default effective date and time plus a distinguishable reason and
   note. Review the signed native movement, base display or unavailable
   coverage, exact ledger day and date/time, and scoped receipt. Cancel one
   draft and reject invalid input without changing stored facts. Confirm the
   valid action and verify the account, exact activity, and reopen readback.
3. Exercise a reference that blocks archive, such as an active managed
   product. Verify the refusal and unchanged account. On an eligible
   account, confirm archive, test the default/archive filter and preserved
   historical references, then restore and verify the account reappears.
   Compare the intended active valuation and exact opening facts and
   adjustments after reopen.

Start with Gio [account creation](../internal/desktop/account_create.go),
[balance targets](../internal/desktop/account_balance_target.go) and
[maintenance](../internal/desktop/account_maintenance.go). Compare Wails
[Accounts](../../../frontend/src/features/accounts) and the shared account
and reconciliation commands. Use the existing creation, signed credit-card,
balance-type, debt-posting, and maintenance tests as focused references.

### B2 — statement file through reconciliation and Ledger

Verify the import entry before preparing a file fixture. Current source
inspection found the card account's reconciliation entry and journal in
both clients. The statement-file format, parser, and preview remain
unverified in Wails. The existing
`card-statement` export contains a reconciliation session and a posted
purchase, so it establishes a linked-session check.

1. Trace the current Wails navigation, bound service, and application command.
   Check the native account actions for a file-import entry. If found, record
   its format, validation, and supported row/commit semantics. If confirmed
   absent, record B2 import as blocked by the missing reference and bring
   the scope decision to the owner. A new import capability requires its
   own scope decision. Keep the supported card-reconciliation check below.
2. For a supported import, prepare a safe file with an ordinary row, an
   invalid row, and a matching existing transaction. Begin before import
   with no statement imported for that account and period. Compare preview
   scope, validation, cancel with zero writes, successful supported
   confirmation, and duplicate submission. Open the reconciliation item
   created by that import and verify exact card, billing period, signed
   amounts, matching record, and receipt after reopening the ledger.
3. Exercise supported reconciliation from a fresh card account, with the
   original checkpoint and an unrelated account retained as controls.
   Verify account selection, session creation, pause and resume, multi-account
   boundaries, exception or partial completion, a linked correction or
   manual entry through its supported action, and Back from the exact
   Ledger activity to the journal. Compare reopened session statuses,
   selected item, receipt links, and effects. Record this as card
   reconciliation evidence.

The [earlier card run](stage6-desktop-qa.md#macos-card-statements-market-performance-and-refresh)
and [Tasks report](../../../docs/qa/gio-tasks-review-2026-11-28/report.md) are
references for the supported path. Start with Gio
[`account_statement.go`](../internal/desktop/account_statement.go) and
`TestCreditCardStatementHandoffReusesLedgerAndJournal`, Wails
[AccountReconciliation](../../../frontend/src/features/reconciliation/AccountReconciliation.tsx),
and the [reconciliation contract](../../../docs/development/account-reconciliation.md).

## Batch 3 — P0 investments and guarded Ledger writes

### B3 — investment and instrument detail operations

Verify eligible Wails entry points and Gio alternatives for
backdated trades, existing positions, and managed products before classifying
gaps. Reuse the [Investment Assets baseline](../../../docs/qa/gio-investment-assets-2026-11-27/report.md)
and the [earlier instrument performance case](stage6-desktop-qa.md#macos-card-statements-market-performance-and-refresh).

1. Walk holdings → instrument catalog → instrument detail → Holdings,
   Performance, and Data. Include held, unheld, and archived instruments.
   Check account scope, closed/archive visibility, eligible actions, sparse
   prices, exact observations and provenance, and return to the source
   selection. Verify missing quotes keep valuation unavailable.
2. In independent copies, post a supported historical buy/sell and register
   an existing position. Compare quantity, cost basis, native cash balance,
   explicit cross-currency settlement where supported, date, and timestamps
   against the shared readback. Existing-position registration leaves cash
   unchanged. Verify both the no-cash and cash-writing paths after reopen.
   Confirm a managed-product row opens the existing contract and preserves
   return context.
3. Use deterministic gold and silver price/FX observations with troy-ounce and
   gram examples and a missing-FX case. Compare output, units, raw quote and
   FX rates, and source times. Gio currently uses the converted quote in its
   catalog preview. Wails also displays conversion evidence. If the omission
   persists in the paired workflow, carry the application-provided evidence
   through Gio's presentation and existing formatters. Use the Go
   `internal/jsoncodec` wrapper if decoding the evidence is required.

Start with [Gio catalog configuration](../internal/desktop/portfolio_catalog_config.go),
[Wails instrument detail](../../../frontend/src/features/investments/InstrumentDetailPage.tsx)
and [metal conversion details](../../../frontend/src/features/investments/MetalConversionDetails.tsx).
Reuse paired foreign trade, position import, catalog, and instrument
performance tests. Verify historical reconciliation behavior through the
[historical reconciliation contract](../../../docs/development/historical-reconciliation.md).

### B4 — correction, reversal, and rejection

#302 recorded an intentional archived-position guard. Wails
accepted a quantity probe that created a nonzero archived holding excluded
from default valuation. Preserve Gio's restriction on quantity and scope for
an archived, fully closed holding. Verify the eligible amount-only correction
and that the archived position remains zero. Track any reference-side defect
against the shared rules. See the [replacement follow-up](../../../docs/qa/gio-ledger-activity-2026-11-28/replacement-followup.md)
and [delta runs](../../../docs/qa/gio-ledger-activity-2026-11-28/replacement-delta.md).

1. Use a fresh copy per alternative. Filter and page the Ledger, then open
   the exact original. Preview permitted replacement of an account or
   instrument and a foreign-currency transfer or dividend with an exact
   fee or mixed effect where supported. Cancel and verify original focus,
   filters, paging, and unchanged facts. Confirm the permitted changes in
   dedicated runs, and include a separate eligible ordinary reversal.
2. Compare the original, inverse, replacement, mutation receipt, and
   their exact links as applicable. Check original effective time and
   ledger day for corrections, signed native effects, quantity or basis,
   and the reopened readback. Retrying the same accepted command must
   yield one logical operation.
3. With separate controls, provoke a later replay dependency, insufficient
   cash or quantity, a mixed or otherwise unsupported shape, and a
   reconciliation-linked replacement request. Verify clear rejection and
   unchanged facts, history and session links. Verify supported changes for
   reconciliation-linked records through the owning reconciliation workflow,
   including its return and receipt.

Start with [Gio Ledger replacement](../internal/desktop/history_replacement.go),
[paired cash amendments](../internal/desktop/history_paired_amendment_test.go),
[archived holding regression](../internal/desktop/history_investment_replacement_test.go),
[Wails History](../../../frontend/src/features/history/HistoryPage.tsx), and
the [Wails History adapter](../../../internal/wailsapi/history/history.go).
Inspect activities, effects, correction groups, mutation receipts, target
cash and holding state, and any live reconciliation links.

## Batch 4 — P1 analysis, maintenance, and setup with P2 cross-page checks

### C1 — Wealth History comparison and coverage

Extend [#307 evidence](../../../docs/qa/gio-wealth-history-2026-11-29/report.md)
with separate missing-price and missing-FX seeds and a fully valued
true-zero control. Open a single date, switch to compare, and verify the
correct automatic read. Change both date selections rapidly. In an
interaction test, finish stale successes and errors after the newest request,
and verify the current dates own the displayed values and retry state.
Compare known subtotals, unknown change, zero, and unvalued counts.
Leave and return through account evidence, category, and trend links.
Check the selected days, expansion, filter and initiating focus. Where the
two clients use different trend range controls, compare the selected
range, data, and recoverable state. Reuse Gio
[`wealth_compare_test.go`](../internal/desktop/wealth_compare_test.go) and
[`wealth_summary_test.go`](../internal/desktop/wealth_summary_test.go) and
Wails [Historical Overview](../../../frontend/src/features/historical-overview).

### C2 — Return Analysis dates, basis and drill-down

Extend [#305 evidence](../../../docs/qa/gio-returns-2026-11-28/report.md) with
one combined scenario using multiple accounts, cash on and off, and a
cross-month partial interval. Switch Calendar, Trend and Contribution.
Compare effective dates, scope, native and household-base fallback,
coverage, separate missing-day gaps and true zero, and displayed and exact
underlying values. Open day detail and a grouped contribution. Follow Asset
Changes and Ledger with the supported filters. If a group broadens the
Ledger query, verify the scope disclosure before opening it. Back must
restore grouping, range, selection, scroll, and usable focus. Start with
[Gio's paired analysis chain](../internal/desktop/stage6_analysis_chain_test.go)
and [Wails Return Analysis](../../../frontend/src/features/insights/ReturnAnalysisPage.test.tsx).

### C3 — Asset Changes periods, drivers, and categories

Extend [#306 evidence](../../../docs/qa/gio-asset-changes-2026-11-29/report.md)
with clipped weekly and monthly ranges, missing valuation evidence, and a
residual. Verify natural period key, plot date and quote reference day
independently, and reconcile chart values with the table and coverage
details. From trend or drivers, open the dated evidence and follow an
eligible driver into Contribution. From categories and residuals, open the
precise Ledger record when present and verify any scoped fallback. Traverse
Back and Forward with dates, filters and source focus intact. Use Gio
[trend coverage](../internal/desktop/asset_trend_chart_test.go),
[coverage navigation](../internal/desktop/asset_coverage_navigation_test.go),
and [Wails Asset Changes](../../../frontend/src/features/insights/AssetChangesPage.test.tsx).

### C4 — Market Data, Data Health, and repair

Extend [#308 evidence](../../../docs/qa/gio-data-maintenance-2026-11-29/report.md)
with one provisional valuation showing zero counted gaps and separate
price and FX gap scenarios. From each finding, open history or repair and
compare target, pair orientation, date range, provenance, and focus on
return. Preview single and batch repairs, cancel, and verify zero quote or
repair writes. Save exact manual price and FX observations in separate
scenarios, then rescan and verify that only the relevant findings changed.
Use deterministic provider responses to test failed refresh/retry, an expired
review, and a partial batch. Verify scoped status, retention of completed
work, retry only for unfinished targets where supported, and exact quote
readback after reopen. Capture provider errors with synthetic responses
and keep stock and injected-run evidence labeled.

Reuse Gio's [paired mixed latest refresh](../internal/desktop/stage6_market_acceptance_test.go),
the [historical-repair case](stage6-desktop-qa.md#macos-historical-repair-expiry-and-retry),
and Wails [Market Data](../../../frontend/src/features/marketdata) and
[Data Health](../../../frontend/src/features/data-health) tests. Use the same
target focus checks when entering from Overview, analysis, or an instrument.

### D1 — first household and automatic History Origin

Use fresh isolated data paths for each app and case. For native Wails
preflight, initialize only the schema and verify a non-business synthetic
marker in the database, with zero household, member and History Origin rows.
The configuration repository's synthetic-key pattern in
[`review_source_checkpoint_test.go`](../../../internal/application/review_source_checkpoint_test.go)
can supply the marker. Verify the actual synthetic household after creation
and before relaunch.

1. In both apps enter household and member details. Confirm the resolved
   ledger timezone and the default local day, including a time at which
   the UTC and ledger dates differ. On separate copies choose an earlier
   opening day. Compare the persisted History Origin date and timezone.
   Verify History starts as part of household creation and the opening
   day is the only History setup choice.
2. Cancel a date edit or leave before submit. Exercise input rejection,
   repeated activation and an injected create failure. Confirm that
   unfinished setup leaves zero business rows, and successful setup creates
   one household, initial member and History Origin. When simulating a lost
   response, verify recovery by readback and a single creation.
3. Verify the post-create landing and empty states. Quit and reopen, then
   post the first supported record. Read back its business day, currency
   and activity. The legacy upgrade path for existing ledgers without
   History stays outside this batch.

Use [Gio onboarding](../internal/desktop/onboarding_test.go),
[Wails onboarding](../../../frontend/src/features/onboarding/OnboardingPage.test.tsx)
and the [shared onboarding contract tests](../../../internal/application/onboarding_history_test.go)
for the expected #298 behavior.

### D2 — settings, localization, and data rebuild

Verify General and Appearance save, discard, and reset, including a
separator conflict and a failed save that retains the draft. Reopen and
verify persisted preferences. Change display timezone and confirm
presentation changes while the History Origin timezone and posted business
dates stay fixed. Verify currency and unit precision against the same
sample. Check Simplified Chinese as the main locale. Spot-check Traditional
Chinese, English, and Japanese for key labels, fallback text and overflow.

In Market Data settings, use an isolated synthetic key. Verify that its
explicit save and removal are independent of General save and reset, then
reopen and verify configured state. Keep credentials out of evidence.
In Data Management, verify success, failure, and retry. Compare the
automatically derived scope from History Origin through the current
ledger day. Check actual snapshot readback, the unchanged History Origin,
and retained preference drafts.
Reuse the [#301 record](../../../docs/qa/gio-settings-2026-11-28/report.md),
[Gio settings rebuild](../internal/desktop/settings_data_test.go), and
[Wails settings tests](../../../frontend/src/features/settings).

### D3 — layout, navigation, and basic keyboard interaction

Run both apps in light and dark at 1280×800 and 900×600 logical window
sizes. Inspect representative empty, error, and populated states, including
native title bar, Chinese font and label baselines, amount weight, chart
legends, and tabular widths. Verify the primary action stays reachable.
Record original captures and logical dimensions, with Retina scaling where
applicable.

Exercise Tab and Shift+Tab, keyboard activation, usable control names,
Escape closing one level, Back restoring selection, filters, scroll and
source focus, and Forward reopening the intended target. Verify pointer
selection and copying on supported text and amounts. Include a nested
drawer, a scrolled table row, and a cross-page return. Check adjacent callers
when a shared picker, input, sheet or formatter changes. Start with Gio
[navigation](../internal/desktop/navigation.go) and
[shell](../internal/desktop/shell.go), Wails
[navigation](../../../frontend/src/app/navigation.ts), and the
[shared control contract](../../../docs/development/frontend-controls.md).

### D4 — separate platform and Stage 7 follow-up

Retain full VoiceOver, real IME composition, Linux Wayland, performance and
large data as separate work under the
[Stage 6 exit gates](roadmap.md#stage-6-exit-gates). Keep startup locks and
crash recovery in the startup and recovery follow-up. This round requires
basic keyboard operation and readable control labels. Stage 7 remains
paused, including backup/restore, export, mobile pairing, MCP, built-in AI,
distribution, and updates. Keep this round's report scoped to the cases
and platforms actually exercised.

### Sidebar coverage index

Use the current [sidebar registry](../../../frontend/src/app/navigation.ts).
Exercise the core workflow of shared secondary destinations once, then check
scope and Back independently for each origin.

| Sidebar destination | Exit check or case |
| --- | --- |
| Overview | Spot-check empty/missing quote states, composition → correctly filtered account, attention → exact finding, and compact amounts and legend. The paused visual redesign stays deferred. |
| Accounts | List and filters, create, each account type, balance, archive, card statement and managed products via B1–B2 and A3. |
| Available Funds | Dates, sources, rules, reservations, product detail, operation history via A1–A4. |
| Investment Assets | Holdings, instruments, allocation and trend, then scoped instrument detail and Data/Performance via B3. |
| Tasks & Checks | Upcoming and settled-task readback via A1; investment review pause/resume and precise review target; reconciliation selection, multi-account exceptions and linked receipts via A2/B2. |
| Ledger | Filters, paging, recorded detail, correction, reversal, rejection and return context via B4. |
| Wealth History | Single date, comparison, account evidence, category and trend via C1. |
| Return Analysis | Calendar, Trend, Contribution and daily drill-down via C2. |
| Asset Changes | Trends, drivers, categories, residuals and Ledger targets via C3. |
| Directory | Exercise all three object details and linked accounts, custom/icon selection and reopen, archive and restore, with retained filters and Back. Start from [#309 evidence](../../../docs/qa/gio-directory-2026-11-29/report.md) and [the three-kind parity test](../internal/desktop/directory_parity_test.go). |
| Data Maintenance | Quote history, coverage, manual prices and FX, repair feedback and return via C4. |
| Settings | General, Appearance, Market Data, and Data Management via D2. |

Onboarding is exercised under D1. Instrument Detail and Data Health are
shared destinations. Verify the account, instrument or pair, dates,
tab and return focus passed from each supported origin.

## Verification and delivery

1. Start with the appropriate case tests. The linked test files and
   [paired desktop commands](stage6-desktop-qa.md#reproduce-the-automated-pair)
   are the starting references. From the repository root, use the focused Gio
   tests below for the first two product scenarios. Use affected Go packages
   under `internal/application` and `internal/wailsapi` for shared changes.
   For Wails scenarios, regenerate bindings as prescribed by the
   [engineering guide](../../../docs/development/engineering-guide.md) and
   run the affected frontend feature tests. For a frontend patch, run lint,
   typecheck, tests and production build per
   [frontend guidance](../../../frontend/AGENTS.md).

   ```sh
   go -C experiments/gio test -mod=readonly -count=1 ./internal/desktop \
     -run '^Test(TermDepositTasksMatchWailsAndRouteByProduct|ManagedTermDepositMaturityReceiptMatchesWails|LinkedTermDepositMatchesWails|LinkedLockedProductRenewalMatchesWails)$'
   go test ./internal/application -count=1 -run '^TestFixtureCRenewal'
   git diff --check
   ```

2. For each candidate PR, record the actual head, affected commands and
   results, then reference the exact-head `test`, `gio-unit-tests`, and
   `gio-darwin-build` jobs. Record any meaningful CI elapsed-time increase
   and its source. Keep native interactive acceptance, Linux/Chromium,
   headless application/adapter tests, jsdom and bundle verification
   visible as separate evidence. Use the existing perf workflow for
   separately authorized heavy experiments. Attach exact-head evidence
   to the PR or run and keep disposable fixture files and unredacted logs
   outside the repository.
3. Capture one record per case and environment. Use **pass**, **defect**,
   **accepted difference**, **blocked**, or **unrun**. A blocked or unrun
   record includes the missing dependency and any portion exercised.
   On failed or cancelled writes, retain the before and after assertions.
   On committed writes, retain all receipts and reread the actual reopened
   copy. The evidence record includes the following fields.

   | Field | Required content |
   | --- | --- |
   | Identity | Case/variant, app and SHA, bundle identity or server build, OS/toolchain, locale, logical window size and theme. |
   | Inputs | Seed/profile, digest, synthetic marker, clock and ledger timezone, exact amounts, currency, targets, known observations, failure or retry configuration. |
   | Steps and result | UI starting point, actual path, preview/cancel/confirm or rejection, comparison of expected and actual behavior, status. |
   | Artifacts | Both original screenshots at entry, preview/error, result and return where needed; exact receipts; scoped before/after and reopen readbacks; commands and test or run links. |
   | Disposition | Reproduced defect and owner, justified difference and coverage, retest scope, or dependency for blocked/unrun work. |

4. Block merge for an incorrect amount, currency, business day, write count
   or target, a missing supported workflow, false success, a lost context
   that prevents continuation, or an inaccessible primary action at compact
   size. Admit documented harmless differences and separately deferred
   platform work. If the B2 importer is absent, obtain and record the
   explicit scope decision before closing that part of the plan.
5. Close the round after every in-scope P0 case has paired interactive
   execution and authoritative readback, P1 cases have run or have a specific
   recorded reason, and all merge blockers are resolved. Track P2
   specialist checks and Stage 7 separately. A report for the first batch
   covers that batch alone.
