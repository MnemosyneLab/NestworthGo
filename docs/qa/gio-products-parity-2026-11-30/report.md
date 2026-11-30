# Gio and Wails product parity acceptance — batch one

## Environment and readback

The native pair was built at `605308dd19b1a98de627d4bc7f9dcbdef99e6fe2` and
exercised on Apple Silicon macOS 27.2.1 (26B131), with SDK 27.2, Go 1.27.4,
and Wails 3.1.0. The test apps used English and light appearance, with
Asia/Singapore as the ledger timezone for A1–A3 and UTC for A4. Wails used
the native WebView in `Nestworth.app` (`com.nestworth.dev`). Gio used `Nestworth Gio.app`
(`com.nestworth.gio`). The launcher verified each bundle's identity and
signature, resolved both data paths, and read the synthetic household
marker before every launch.

Each case started with two independent writable database and settings copies
from the same closed synthetic source. A1 used `early-deposit-receipt`
(`Synthetic term deposits`), with Due Deposit as the target. A2 used the
pristine `deposit-corrections` profile (`Synthetic first buy`). The profiles
are produced by `TestExportStage6DesktopFixtures`. Native interactions were
captured in the execution transcript. Scoped SQL deltas were retained in the
disposable run directory. The SQL reader used read-only SQLite with
WAL-aware opening and compared 18 tables covering accounts, holdings, cash,
product contracts and operations, rules, reservations, activities, and
reconciliation. Independently created IDs and recorded wall-clock times
were compared by their relationship to the target and associated records.

[Implementation plan](../../../experiments/gio/docs/remaining-parity-implementation-plan.md) ·
[Native launch and fixtures](../../../experiments/gio/docs/stage6-desktop-qa.md#stock-macos-pair-on-synthetic-data)

## A1 — Due Deposit settlement from Tasks

**The paired native run passed.** Both apps used Tasks & Checks → Upcoming
→ Due Deposit → Verify receipt. The estimate was USD 606.25 and the draft
initially proposed USD 600 in principal. The posted receipt used USD 595.125
in returned principal, USD 4.25 in interest, and a USD 0.375 fee at
2026-11-21 01:05 Asia/Singapore (2026-11-20 17:05 UTC). Both previews
showed USD 1,100 before and USD 1,699 after. Cancelling on each side left the
scoped readback identical to its untouched source. Gio restored focus to the
opening action and Wails restored focus to the task scope container.

Both copies posted one settlement and two linked Ledger activities,
redemption followed by interest, under ledger day 2026-11-21. Cash was
USD 1,694.75 after principal and fee and USD 1,699 after interest. The
principal detail and readback retained the USD 0.375 fee as a separate
removed cash effect. The closed contract had a zero holding quantity. The
unrelated contracts and reservation stayed unchanged. A Gio frame probe
confirmed that the fee caption and its classification occupy the same
row. The two trade-principal labels refer to the removed holding quantity
and the added principal cash.

After normal quit and reopen, both task lists had removed the Due Deposit
receipt prompt and retained the Incomplete Deposit. Available Funds and
Accounts showed USD 1,699 in the funding account, and Ledger retained the
exact receipt entries. Wails also showed the closed product under All with
USD 0 and no available route. The scoped SQLite output in each reopened
copy matched its own post-quit output.

The untouched source's scoped readback SHA-256 was
`d5eb7f13747a6594226a795823dabbf0bb9359b6a9d097aad76937510bb5594b`.

## A2 — renewal from a Holdings reconciliation checkpoint

In both stock apps, Tasks & Checks → Reconciliation opened the in-progress
Harbor Brokerage session and its Synthetic deposit checkpoint. The renewal
recorded USD 50.1234 principal, USD 1.2345 interest, and a USD 0.0123 fee
at 2026-11-24 01:05 Asia/Singapore (2026-11-23 17:05 UTC).
A2 Synthetic Successor opened with USD 40 principal and a USD 0.1111 fee.
Its start and maturity dates were 2026-11-24 and 2026-12-24, with fixed
maturity interest of USD 3.4567. Back from review retained each draft.
Closing it restored the initiating action. The cancel readback in each
copy matched the untouched source.

Both copies posted USD 117.0988 final cash from the USD 105.8643 pristine
baseline. Net redemption and interest brought cash to USD 157.2099 before
the successor principal and fee left cash. The predecessor settled with
zero holding quantity, and the open successor referenced the predecessor
and the same renewal operation. Each session advanced from revision 1 to
2 and remained in progress. The linked evidence contained one renewal and
three ordered Ledger activities (redemption, interest, and acquisition).
Both apps showed the linked activities and their amounts.
The scoped SQLite readbacks after normal quit and reopen were identical
to each copy's first post-quit result.

The untouched source's scoped readback SHA-256 was
`5b8f3c3b1c9b243919eb3b88735946c4f1848d30c88b9e087e8aa3aba7447efe`.

## A3 — opening, registration, and product operations

The native cases used five separate fixture pairs. Each was checkpointed
before the apps received their copies.

| Native case | Observed result |
| --- | --- |
| Available Funds → Add product → Alternate Brokerage | Both choosers listed Alternate Brokerage and Harbor Brokerage. The archived brokerage and physical wallet were excluded. Alternate started with EUR 222.3456. Gio Back from review restored the draft, and Wails displayed review inline with the draft retained. Both opened A3 EUR term deposit with EUR 50.1234 principal and a EUR 0.0123 fee, starting 2026-11-30 and maturing 2026-12-24. Each used its default review instant on the same ledger day. After quit and reopen, both Available Funds views retained the product and the readbacks showed EUR 172.2099 in Alternate with Harbor cash unchanged at USD 156. Each copy added one opening operation and a linked acquisition with separate principal and fee effects. |
| Accounts → Harbor Brokerage → Managed products → Record existing | Both forms fixed Harbor as the account. With the cash-exclusion acknowledgement selected, both recorded A3 Existing EUR lock with EUR 50.1234 principal, EUR 49.7891 basis and EUR 52.0123 current value. The registration added one existing-position operation and activity with no cash effect. After normal reopen, Wails showed the saved contract and Gio showed Harbor cash of USD 156. Each app's scoped SQL readback matched its own first post-quit result. |
| Available Funds → Add product → Record existing | Both forms selected the sole eligible account, Harbor Brokerage, immediately. Both recorded a separate EUR locked product with the same EUR 50.1234 principal, EUR 49.7891 basis and EUR 52.0123 current value. The available-funds source and Harbor's unchanged USD 156 cash reappeared after reopen. |
| Accounts → Harbor Brokerage → Managed products → Buy/open | Review showed USD 156 → USD 105.8643 with USD 50.1234 principal and a USD 0.0123 fee. Cancelling left both copies identical to their source across the audited tables. Each app then posted one opening. Both showed the new contract and the exact USD 105.8643 cash persisted after normal reopen. |
| Locked product valuation, interest, receipt, and grouped undo | Cancelling the valuation left both copies identical to the source across the audited tables. Saving the USD 131.2345 valuation left cash at USD 156. Interest of USD 3.4568 brought cash to USD 159.4568. Cancelling redemption left only the valuation and interest operations in the delta. Confirming gross proceeds of USD 132.1234 and a USD 1.2222 fee raised cash to USD 290.358, settled the product, and released the named USD 25 reservation. Cancelling grouped undo preserved settlement and the release. Confirming it restored the product to open at USD 131.2345, cash to USD 159.4568, and the same reservation to active at revision 3. Both databases linked the undo to the exact settlement operation and reversal to the exact redemption activity, retaining the separate interest receipt. |

All five native pairs matched their own post-quit scoped readbacks after
normal reopen. A separate quote query confirmed the registered EUR 52.0123
and restored USD 131.2345 current values in both apps' databases.

The scoped source readback SHA-256 values were
`59cce3edebe0a763536a195118efd6fa7183902059a441a00458793e8ddb4a68` for the
chooser variant, `0fc7ae7d209e1c88958788d201f736563d4ecb48c68e01f624b07fdc3a5e809a`
for both registrations and the fixed-account opening, and
`9afb90cd2d97df933b9e4e54a5fb21562a5993eb9ae72df7a8a096d4ab7703b2`
for the lifecycle.

Eight macOS Gio frame tests passed against the Wails adapter at the baseline.
They covered both entry points in both modes, origin-specific focus,
persistent operation history, valuation, interest and terms, redemption,
grouped undo, and a lost response retried using the same reviewed command.
The Wails Go liquidity lifecycle test and two application tests also passed.
Three Wails frontend suites passed all 83 tests in a serial run. The first
run alongside builds passed 81 and hit the five-second timeout in two
assistant navigation-fence tests.

```sh
go -C experiments/gio test -p 4 -mod=readonly -count=1 -v ./internal/desktop \
  -run '^Test(AccountProductDrawerReceiptReturnsToItsSource|StandaloneProductSetupMatchesWails|ProductOperationHistoryMatchesWails|StandaloneProductInterestMatchesWails|StandaloneProductTermsMatchWails|StandaloneLockedProductValuationMatchesWails|StandaloneLockedProductRedemptionMatchesWails|ProductGroupedUndoRestoresReservationAndCash)$'
go test -p 4 -mod=readonly -count=1 -v ./internal/wailsapi/liquidity ./internal/application \
  -run '^Test(LiquidityOverviewAndProductLifecycle|FixtureELockedProductValuationAndLoss|ProductRecordingUsesOnePlanningTimeWithAdvancingClock)$'
(
  cd frontend
  TZ=Asia/Singapore pnpm exec vitest run --maxWorkers 1 \
    src/features/liquidity/AvailableFundsPage.test.tsx \
    src/features/liquidity/AccountProductsSection.test.tsx \
    src/features/liquidity/ProductSheets.test.tsx
)
```

## A4 — availability rules, reservations, and date boundaries

Both stock apps used independent copies of `a4-boundaries` with the
`Synthetic funds` household, UTC ledger timezone, USD base currency, and
evaluation day 2026-11-30. The synthetic fixture extended the stock funds
seed through application commands with three deposits and a priced holding.

| Horizon in Available Funds | Exact known unreserved subtotal with early withdrawal off | Display in both apps |
| --- | --- | --- |
| Today (2026-11-30) and custom 2026-12-06 | USD 85.3071 | USD 85.31 |
| Within 7 days (2026-12-07) and custom 2026-12-29 | USD 339.3071 | USD 339.31 |
| Within 30 days (2026-12-30) | USD 494.3071 | USD 494.31 |

The seven-day deposit added USD 254 on its 2026-12-07 boundary. The
thirty-day deposit added USD 155 on 2026-12-30. Enabling early withdrawal
added USD 237.50 to Today and custom 2026-12-06, displayed as USD 322.81.
On 2026-12-07 the normal route still yielded the same USD 339.31 subtotal.
Both apps showed partial coverage. Both Upcoming lists showed the due-today
receipt and the two scheduled deposit dates. The unconfirmed receipt stayed
out of spendable funds. Back restored the selected 2026-12-29 custom horizon.

At that horizon both apps opened the missing rule for QA-FUND. Cancelling
left the audited rows identical to the untouched source. Both then saved
Available now, reducing the missing-rules count from two to one and adding
USD 24.6912. The exact known subtotal was USD 363.9983, displayed as
USD 364.00, with 2026-12-29 still selected.

Both global reservation managers found the active USD 5 Old reserve for
archived Old Savings. Wails released it from the action. Gio's confirmation
returned focus to the release button on cancel, then released the reservation
on confirmation. Both showed the entry in released history and kept the
2026-12-29 subtotal unchanged. The read-only SQLite deltas showed one
holding-scoped `on_request` policy with zero calendar settlement days and
zero exit fee, plus the original reservation advancing from revision 1 to 2
with a release timestamp. The other audited financial rows matched the source.

After normal reopen, reselecting 2026-12-29 showed USD 364.00 with partial
coverage, Travel Wallet's EUR 25.25 separately from the USD subtotal while
FX was missing, and Old reserve in released history in both apps. From
the exact Harbor Savings source menu in each app, editing Rent to USD
41.125 and cancelling retained the original USD 40.125 and the selected
horizon. Each reopened scoped SQLite delta matched its own post-quit
result byte for byte.

The untouched source's scoped readback SHA-256 was
`8b570d3cc1a52b061cb1edd3b9538c9d6a8d1307d69a18d0434ceb3638a55fe9`.

At the baseline, 22 Gio frame and application tests and 62 shared domain,
application, and Wails Go adapter tests passed. These included exact custom
boundary and early-route projections, missing FX, due-receipt exclusion,
scoped policy cancellation and readback, and mixed-currency reservations
reopened on independent copies. Four Wails frontend suites ran under jsdom.
The initial parallel run passed 48 tests and hit the five-second timeout
in three assistant navigation-fence cases. A serial retry of those three
passed at the same timeout.

```sh
go -C experiments/gio test -p 4 -mod=readonly -count=1 -v ./internal/desktop \
  -run '^TestAvailableFunds'
go test -p 4 -mod=readonly -count=1 -v ./internal/{domain,application,wailsapi/liquidity} \
  -run '^Test(Liquidity|EvaluateLiquidity|Reservations|Upcoming)'
(
  cd frontend
  TZ=Asia/Singapore pnpm exec vitest run \
    src/features/liquidity/AvailableFundsPage.test.tsx \
    src/features/liquidity/AvailableFundsNavigation.test.tsx \
    src/features/liquidity/ReservationManager.test.tsx \
    src/features/liquidity/SimplePolicyFields.test.tsx
  TZ=Asia/Singapore pnpm exec vitest run --maxWorkers=1 \
    src/features/liquidity/AvailableFundsPage.test.tsx \
    -t 'fences real Available Funds state'
)
```

## Automated checks for A1–A2

At the same baseline, four Gio frame tests using separate synthetic Gio and
Wails adapter fixtures passed. The linked term-deposit test included both
settlement and renewal subcases. The two shared renewal tests passed,
including atomic rollback after an injected failure and idempotent retry.
Four Wails frontend suites passed all 79 tests. The Wails suites used
Vitest and jsdom with the existing generated bindings.

```sh
go -C experiments/gio test -p 2 -mod=readonly -count=1 -v ./internal/desktop \
  -run '^Test(TermDepositTasksMatchWailsAndRouteByProduct|ManagedTermDepositMaturityReceiptMatchesWails|LinkedTermDepositMatchesWails|LinkedLockedProductRenewalMatchesWails)$'
go test -p 2 -mod=readonly -count=1 -v ./internal/application -run '^TestFixtureCRenewal'
(
  cd frontend
  TZ=Asia/Singapore pnpm exec vitest run --maxWorkers 2 \
    src/features/liquidity/AvailableFundsNavigation.test.tsx \
    src/features/liquidity/ProductSheets.test.tsx \
    src/features/upcoming-actions/UpcomingActionsPage.test.tsx \
    src/features/reconciliation/ProductCorrection.test.tsx
)
```

## Wails product drawer focus correction

On the baseline, closing the Accounts → Add product drawer returned
focus to Open account reconciliation. This happened both after review and
when closing a blank draft. In Available Funds the
single-account drawer returned focus to Custom date. The scoped cash,
contract and operation readbacks after cancellation matched the source.
Three tests using the real Sheet reproduced the wrong focus before the
change. The patch passes the actual Add product trigger through the shared
`finalFocus` API. In Available Funds the account chooser returns focus
to Add product when cancelled, and selecting an account moves focus straight
into the form.

The Wails build from `ecaaf44866963a480e5e3d04489cdc40714de7e3` passed the
native retest using fresh synthetic copies. Closing a reviewed USD opening
from Accounts focused Add product. Return reopened a blank draft, and
Escape restored the trigger again. The single-account Available Funds
drawer also restored Add product. With multiple eligible accounts, Escape
restored that trigger from the chooser, selecting Alternate Brokerage
focused Contract currency, and Close returned to Add product. Both
candidate readbacks matched their untouched sources across all 18 audited
tables.

The [Accounts origin](../../../frontend/src/features/liquidity/AccountProductsSection.tsx),
[Available Funds origin](../../../frontend/src/features/liquidity/AvailableFundsPage.tsx),
and [shared product form](../../../frontend/src/features/liquidity/ProductFormSheet.tsx)
own the change.

At the fix commit, the native Wails production build and development bundle
signature verification passed. The frontend lint and locale coverage checks
passed, as did TypeScript typecheck and all 2,307 tests across 206 Vitest
files. The full frontend run used `TZ=Asia/Singapore pnpm exec vitest run
--maxWorkers 2`.

## Scope

The native macOS business runs and Wails focus retest cover only batch one
(A1–A4). The independent Linux Gio and Wails Chromium comparison remains
unrun because a Linux desktop session for the branch was unavailable.
The checks reported here ran locally.
