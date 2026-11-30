# Residual Ledger amendment parity — Stage 7 follow-up

Baseline `15216c35` retained specialized Gio correction/undo workflows for
contributions, withdrawals, ordinary bank expenses and fees, transfers, FX,
custody transfers and investment operations. Wails exposes the shared generic
Fix form for eligible ordinary records, including absolute value observations,
debt draw/payment, liability money changes, standalone income/gift/interest/
tax and unlinked reconciliation reasons. The prior specialized bank-only
cash editor therefore did not establish full ordinary Ledger parity.

Candidate Gio adds the missing ordinary sources to the existing historical
replacement editor. For already-aligned specialized cash and custody workflows,
the existing editor remains the default and an explicit **Change replacement
type** entry opens the generic replacement editor. This preserves familiar
same-kind controls, focus and transfer-fee semantics. The generic editor derives
initial values from the recorded immutable facts, including the **absolute
resulting value**, never the value-update effect delta. A legacy observation
without the recorded absolute value starts blank and requires explicit input.
Debt draw/payment retains the recorded principal, counterparties and optional
interest/fee. Position-quantity adjustments use the recorded holding, quantity,
direction, and optional added unit cost; they cannot substitute a cost
adjustment, managed product operation, or linked reconciliation action.

All preview/confirmation and mutation retry logic routes to shared
`PreviewFixChangeGuardedWith`, `RecordFixChangeGuarded`,
`PreviewUndoChangeGuardedAt`, and `RecordUndoChangeGuardedAt` via the existing
Wails `ChangeCommandRequest.ToCommand`. The backend owns exact values,
historical replay, dependency checks, original effective time, atomic inverse
plus replacement, and mutation identity. Original archived endpoints may be
retained where the shared historical correction permits it; unrelated archived
choices and undo of nonwritable original endpoints remain unavailable.
Managed operations, holding-associated fee/tax records, malformed effect
shapes, reconciliation-linked originals, and reversals remain protected (the
reconciliation owner is the proper follow-up). Standalone tax is distinct
from holding-associated tax; an ordinary wallet expense/fee is distinct from
a holding-linked fee. The old bank-only negative assertion is replaced by a
positive paired Wails preview for the actual wallet record, while malformed
and linked protections remain tested. Recorded money classification is shared
by the domain writer and shape readers rather than duplicated in the form.

## Executed cloud model test

```sh
go -C experiments/gio test -mod=readonly -count=1 ./internal/history
```

Passed (3.321s). The new `TestOrdinaryAmendmentsMatchWailsAndReopen` uses
independent closed synthetic SQLite copies with identical original IDs and
production application wiring. Thirteen scenarios compare the exact review
and resulting endpoints to the Wails Go adapter: income, interest, gift,
standalone tax, unlinked reconciliation, card purchase/refund, loan interest,
absolute value update, debt draw, debt payment with fee, cross-kind contribution
→ expense, and a manual-value transfer → absolute value update. Each checks
recorded input prefill, unchanged refusal, abandoned preview with unchanged
authoritative activities, successful paired correction at the original instant,
same-envelope retry, linked reversal and retry, and reopened rows/links.

The candidate also adds the actual Ledger frame regression
`TestHistoryOrdinaryActivityCorrectionAndUndoThroughLedger`: open the exact
synthetic absolute valuation and debt payment from Ledger, confirm the
absolute/principal/fee/note prefill, edit, preview, cancel with unchanged
activity count, reopen and confirm, then reverse and check exact links. Its
consolidated focused run passed (0.25 s); final whole-suite status is
recorded in the central candidate acceptance report.
Existing specialized cash, transfer, custody, investment, archive and
reconciliation guards remain covered by their existing regressions.

## Native Mac verification still required

Use the existing isolated QA bundles and separate disposable synthetic ledger
copies; never a real household. In each profile verify the bundle identity and
resolved database/settings overrides before launch. Record the candidate SHA,
OS/SDK, locale, theme, logical dimensions and ledger timezone.

- In Ledger use both row actions and detail actions on an ordinary income,
  standalone tax, card refund, debt draw/payment and absolute value update.
  Verify distinct original amount/delta/absolute target/fee labels; cancel
  without additional rows, then confirm one correction and follow its exact
  inverse and replacement links. Reopen and check exact decimals/date/reason.
- From a contribution, transfer/FX and custody transfer open the established
  specialized correction first. Select **Change replacement type**, verify
  the original facts seed the generic form, and select a different permitted
  type. Cancel a reviewed draft; then on a separate disposable copy confirm
  one replacement and check the original effective instant and resulting
  account/holding projections. Exercise a same-kind FX/transfer fee change,
  including blank original fee preservation for transfer and explicit zero
  removal where allowed by the shared contract.
- In a synthetic unlinked quantity adjustment exercise the generic form
  including the recorded direction and unit cost. Compare same-kind and
  different-kind previews to Wails. Confirm that a reconciliation-linked
  activity and managed or holding-associated-fee original do not acquire an
  ordinary correction route; use the owning workflow instead.
- Exercise compact scrolling, light/dark, all four locales, keyboard selection,
  cancel focus, stale preview/refusal and reopened links. The Linux frame and
  Go service tests are not native Mac verification.

The cross-kind service tests are paired Go-adapter evidence, not visual
Wails/Gio native acceptance of every replacement-kind combination. No formal
distribution, signed cutover, real ledger, or production account is in scope.
