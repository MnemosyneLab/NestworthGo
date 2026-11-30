# Gio and Wails account parity acceptance — batch two

## Environment and readback

The signed baseline pair was built from `29b1cbc8d262a271f02be07de2bb404424b0dadb`
on Apple Silicon macOS 27.2.1 (26B131), with SDK 27.2, Go 1.27.4 and
Wails 3.1.0. Both apps used English, light appearance and Asia/Singapore
ledger time. Wails used its native WebView in `Nestworth.app`
(`com.nestworth.dev`). Gio used `Nestworth Gio.app` (`com.nestworth.gio`).
The launcher checked the actual bundle identity and signature, the resolved
isolated database and settings paths, and the synthetic household marker.
The independent Linux Gio desktop and Linux Chromium comparison was
unavailable in this macOS session.

Each native case used separate writable database and settings copies from
the same closed synthetic source. The WAL-aware SQLite reader opened the
source and client copies read-only. It compared 31 tables covering account
facts, valuations, activities and effects, product and funds state, and
reconciliation. Independent IDs and recorded wall-clock times were compared
by their relationships to the account, session and activity. Effective times
were compared against the form selections and ledger timezone.

[Implementation plan](../../../experiments/gio/docs/remaining-parity-implementation-plan.md) ·
[Isolated native development QA](../../development/local-workflow.md#isolated-native-development-qa)

## B1 — account creation, balance actions, archive and restore

### Creation and dated activity

The `b1-create` fixture started with **Synthetic B1 account creation**, USD
base currency and History Origin on November 24, 2026. It seeded **B1 Sample
Bank**, **B1 Household Assets**, owners Avery and Casey, an EUR → USD manual
rate of 1.25 and **B1-INDEX** at USD 12.5. There was no TWD conversion rate.
Each client created the four accounts below with the same institution, group
and November 26 opening date. Gio reached the bank-account wizard through
Directory → Institutions → B1 Sample Bank → View accounts. Wails used the
Accounts wizard and selected the institution there. Gio showed the group at
review. Wails retained it on save and reopen, as confirmed in SQLite.

| Account | Native review, post and reopen result |
| --- | --- |
| B1 Euro Open | Opened at EUR 120.1234 with 50% each for Avery and Casey. Both rejected a no-change amount and cancelled an interest draft without an additional write. The confirmed interest movement of EUR +30.4444 on November 27 at 11:48 SGT brought the balance to EUR 150.5678. The saved note was `Synthetic B1 EUR interest`. EUR × 1.25 gives USD 188.20975, displayed as USD 188.21. |
| B1 Brokerage Open | Started with zero cash and no holdings. A USD 80.25 deposit and purchase of two B1-INDEX units at USD 12.5, with a USD 0.0123 fee, left USD 55.2377 cash. The two units, fee, signed cash movement and receipt persisted. |
| B1 Credit Open | A USD 51.2345 opening debt displayed as a negative signed balance. A USD 2.2345 refund reduced the debt to USD 49. Its persisted reason was `card_refund` and its note was `Synthetic B1 card refund`. |
| B1 TWD Property Open | Opened at TWD 750.125. The manual estimate moved by TWD +50.4428 to TWD 800.5678 on November 28 at 11:52 SGT, with note `Synthetic B1 property valuation`. Both apps kept the native value and marked base coverage partial. |

Avery held 100% of the three other accounts. The deliberately entered
interest and property timestamps read back as `2026-11-27T03:48:00Z` and
`2026-11-28T03:52:00Z`. The deposit, buy and refund used each form's
captured current time. They shared a ledger day and exact amounts, with
independent capture instants. Each ledger had eight activities for the four
accounts and five current ownership rows. Both apps reopened with all four
accounts, their values and brokerage holdings. For each copy, the entire
scoped readback was unchanged between quit and reopen.

### Archive refusal, archive and restore

The separate `b1-actions` fixture used **Synthetic first buy**. Archiving
**Harbor Brokerage** from account settings was refused in both apps because
it held an open managed product. Gio explained that accounts with open
managed contracts cannot be archived. Wails directed the user to the product
operation. The protected account and all 31 scoped tables remained unchanged
after both the refused action and cancellation of an eligible archive draft.

Both apps archived **B1 Euro Checking**, excluded it from the default list,
and showed it with **Show archived** and read-only settings. The source
balance and historical ledger facts remained intact. Both restored the
account from those settings, then quit and reopened. The default list again
included it with EUR 100.125, converted at 1.25 and displayed as USD 125.16.
The durable changes were the account row, two account-state observations,
their four ownership rows and two reconciliation financial-change markers.
There were no changes to opening facts, activity rows, effects, positions or
valuations. Each client's post-restore and subsequent reopen readbacks
matched exactly.

The closed source database SHA-256 values were
`965845e877cfda7886cb25147b15903d17ae3863cee325a6a54eac0a4ae08c12`
for `b1-create` and
`950714b6e98dccd9944467e781a8f3142031c6896ce770daea5392582ff56592`
for `b1-actions`. Baseline automated checks passed 13 Gio frame and Wails
adapter cases, one Wails Go archive test, and 110 Wails frontend account
form, archived reference and account page tests on the same macOS host.

## B2 — credit-card reconciliation and Ledger

### Import discovery

Wails native discovery covered the card's title actions, **Record a change**,
**Open account reconciliation**, the reconciliation page, and the macOS File
menu. The File menu offered Close and Close All. These paths expose manual
entry and reconciliation. No statement-file intake, format selection, row
preview or duplicate-import flow was found. The registered Account, History
and Reconciliation services also expose individual commands and sessions.
The native file chooser call in the application is for backup restore. Gio's
**Statement reconciliation** is a manual card-specific entry into the shared
reconciliation workflow.

B2 file import remains blocked by the absence of a Wails reference. The
observations below cover manual reconciliation and its linked ledger posting.
A file-import workflow needs a separate scope decision.

[Wails service registration](../../../cmd/nestworth/main.go) ·
[Wails account reconciliation entry](../../../frontend/src/features/reconciliation/AccountReconciliation.tsx) ·
[Wails reconciliation service](../../../internal/wailsapi/reconciliation/reconciliation.go) ·
[Gio card statement entry](../../../experiments/gio/internal/desktop/account_statement.go)

### Paired native workflow

The `b2-card` fixture used **Synthetic B2 Card Reconciliation**, a USD household
with History Origin on November 25, 2026 in Asia/Singapore. A temporary,
test-only exporter used the normal application onboarding, account and Ledger
commands and wrote a closed source and independent launch copies. Opening
balances were USD 30 owed on **Synthetic B2 Credit Card** and USD 100 in
**Synthetic B2 Control Bank**. An ordinary, unlinked USD 12.3456 card purchase
on November 27 at 12:30 brought the starting debt to USD 42.3456. The fixture
started with zero reconciliation sessions, links and receipts.

| Step | Paired native result |
| --- | --- |
| Start, pause, resume | Gio used Accounts → Synthetic B2 Credit Card → Statement reconciliation → Start statement check → Review checkpoints and journal. Wails used the same card's Open account reconciliation → Start reconciliation. Both selected the card alone and reopened the USD 42.3456 balance checkpoint after pause and resume. |
| Cancel a linked draft | Both previewed a purchase from the card balance checkpoint and cancelled. Scoped readback contained one session and its three start, pause and resume receipts. There were zero new financial rows or linked activities. |
| Post from the checkpoint | Both confirmed a USD 2.3456 card purchase with note `Synthetic B2 linked purchase`. Each added one activity, one effect and one link to that precise card balance checkpoint. The signed balance moved from USD −42.3456 to USD −44.6912 and the control bank stayed at USD 100. The original ordinary purchase remained intact. |
| Confirm and partially finish | Both confirmed the balance at USD 44.6912 with source `Synthetic November card evidence`, as-of date November 30, 2026, and note `Matched after manual purchase`. Both finished with `Synthetic B2 completeness left pending`. The completed session remained partial with one confirmed balance item and one pending completeness item. |
| Check Ledger and return | Gio opened the exact linked Ledger activity from the reconciliation checkpoint and Back restored focus to the initiating link. Wails' Linked corrections journal showed the exact amount, time and note. Ledger → matching card activity → Back reopened its journal. |
| Quit, reopen and check a wider scope | Both reopened the card amount, unchanged control account, partial record, source evidence and note. The two-account start preview showed four pending checks and was cancelled. Each copy's scoped post-quit and reopen readbacks matched, including the single link and five reconciliation receipts. |

The first write run used the same date and hour/minute selection. Gio's
three-column picker still showed 12 seconds when the minute was selected, so
it wrote `2026-11-30T03:39:12.000Z`. Wails exposes a minute picker and wrote
`2026-11-30T03:39:00.000Z`. Both used ledger day November 30. Gio shows the
seconds in the form and preview. An explicit minute edit retains the visible
seconds and clears captured fractional precision. Select `00` under Seconds
to supply the same wall time as Wails' manual minute input.

A temporary headless interaction test captured `11:38:12.456` SGT and
selected the previous minute in Gio. The preview showed `03:37:12.000Z` and
was cancelled. The second preview set the visible seconds to `00`. Both
clients' service paths then posted `03:37:00Z`, including the exact journal
receipt. The existing picker unit test also passed. These checks supplement
the native run above.

The untouched source database file SHA-256 was
`ed1de8eb977efa3497174f3a19120eaead2d3dfe9cabe033d2a1db2c22cd20be`.
The source settings file SHA-256 was
`ab050205794a92f0a49f3207a222d88d4b79e03da3245b399d78b8bc614110ff`.
The SHA-256 of the source's sorted scoped rows, as computed by the SQLite
readback, was `204710ace84c75950e36ec1d2bb85b145524d884dfc146eb7533cfac040eee0d`.
The `b2-{gio,wails}-{cancel,quit,reopen}.txt` deltas were retained in the
disposable run directory.

### Wails card preview wording and candidate retest

The baseline Wails preview used the generic Money added or Money removed
heading for purchases and refunds. Ledger used the card-specific labels and
stored the correct reason. Commit `5641857d1cab641cb23d3d4bf136c16e1290d148`
uses the reviewed activity's existing localized Card purchase or Card refund
label while preserving the existing heading logic for other activity reasons.
The regression covers purchase and refund in English, Simplified Chinese and
Traditional Chinese. The new purchase assertion failed on the baseline in
all three locales. After the patch, the three affected frontend suites passed
245 tests in the local run.

Both native apps were rebuilt from the candidate code at `5641857d`.
The Gio build's VCS metadata also saw the untracked draft of this report.
Fresh `b2-card-fix` copies started from the unchanged `b2-card` source.
Both native previews showed **Card purchase** at November 30, 2026
12:00:00 SGT for USD 2.3456. Gio selected `00` in its Seconds column.
After posting, both activity rows and their linked receipts had the same
effective instant, `2026-11-30T04:00:00Z`. Each copy added one activity,
one effect and one link to the card balance checkpoint. The posted debt
was USD 44.6912 and the USD 100 control account was unchanged. The candidate
Wails preview also showed **Card refund** for a USD 0.1234 draft. Closing
that preview added no activity, effect or link.

After quit and reopen, both apps showed the persisted debt and resumed
the original session. Wails' journal still showed the purchase time,
amount and note. Both copies had identical scoped post-quit and reopen
readbacks when compared with themselves. The full frontend run passed
2,307 tests across 206 files. `pnpm run lint`, `pnpm run typecheck`,
`git diff --check` and the native candidate builds also passed.

### Focused automated checks

On the baseline, five Gio desktop tests passed with the paired Wails
adapter. They covered card check durability, existing shared-session
handling, the card-to-journal handoff, mixed-account selection and journal
Back. Seven shared application tests passed for session evidence,
revision, linked posting, reopen, exceptions, stale reviews and idempotency.
Three Wails reconciliation adapter tests passed for durable receipt identity,
optional source references and adjustment request round-trip. The temporary
exporter and the explicit-seconds interaction probe also passed. These were
macOS-hosted automated checks.

```sh
go -C experiments/gio test -mod=readonly -count=1 -v ./internal/desktop \
  -run '^Test(CreditCardStatementMatchesWailsAndKeepsEvidence|CreditCardStatementShowsExistingSharedSessionWithoutEditingIt|CreditCardStatementHandoffReusesLedgerAndJournal|CreateMixedReconciliationMatchesWails|ReconciliationJournalPagesAndReceiptBackMatchWails)$'
go test -mod=readonly -count=1 -v ./internal/application \
  -run '^TestReconciliation(SessionEvidenceDurabilityPartialAndImmutable|SessionRevisionAndSuccess|LinkedCorrectionAtomicReceiptAndExplicitRecheck|DatabaseReopenAndCompletedEvidenceVerification|AccountConfirmationAtomicAndIdempotent|AccountConfirmationPreservesExistingChecksAndExceptions|AccountConfirmationRejectsStaleCommit)$'
go test -mod=readonly -count=1 -v ./internal/wailsapi/reconciliation \
  -run '^TestDesktop(ReconciliationDurableIdentityAndReceiptWithoutBody|ReconciliationOptionalReference|AdjustmentCanonicalCommandRoundTrip)$'
```
