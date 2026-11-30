# Gio and Wails analysis, maintenance and setup acceptance — batch four

## Environment and evidence

Baseline `ddd7f2d8aa64407208aa9a7e17d78498db05eb00` and fix candidate
`dd676b5f1c7d0560ac1ff5b7bf2c4ce4f39e296c` ran on macOS 27.2.1
(26B131), arm64, with Go 1.27.4 and Wails 3.1.0. Native QA used
`Nestworth Gio.app` (`com.nestworth.gio`) and the Wails development
bundle `Nestworth.app` (`com.nestworth.dev`) with its native WebView.
Before launch the run verified the bundle identity, isolated database and
settings paths, and the synthetic ledger or schema-only marker. Each
scenario used a closed source and independent writable copies for Gio
and Wails. Service probes used separate copies. Reopen checks used persisted
business dates, exact decimal values and row relationships.

[Implementation plan](../../../experiments/gio/docs/remaining-parity-implementation-plan.md) ·
[Isolated native QA](../../development/local-workflow.md#isolated-native-development-qa)

## C1 — Wealth History

Selecting Compare in both native clients automatically read October 31
and November 29. In the fully valued control, November 14 and 15 each held
USD 39,671.1097 with an exact zero change. The isolated October missing-price
case showed a known AUD 52,229.772 subtotal with three unpriced components.
The missing-FX case showed AUD 18,300 with five unvalued components. Both
displayed an unknown net change. The paired service read for November 28
was fully valued at AUD 59,719.82576 in the two incomplete profiles.
Liability change stayed zero.

Gio expanded **US Brokerage** inline. Wails opened its account evidence
sheet and Escape restored focus to the **US Brokerage** row. Both retained
the comparison dates on the category view. Wails read the explicit two-day
trend range, and Gio selected the same start and end dates. Separately, controlled Gio frame and Wails jsdom tests
changed both comparison dates and delivered an older success and
error after the newest pair. Only the newest dates, amounts and recovery
state remained visible.

## C2 — Return Analysis

Both native clients selected October 28–November 15 in the multi-account
USD fixture. The household **Native** selection fell back to USD base.
Across Calendar, Trend and Contribution the cash-on and cash-off amounts
displayed USD +282.60 and +307.25. The paired adapters returned exact
USD +282.6022 and +307.2501, each with 19 of 19 rated days. US Brokerage
alone in Native with cash off returned exact USD +308. The separate
missing-price and missing-FX fixtures each had six valuation-gap days,
with an independently rated zero on November 15.

From November 12 the cash-off USD +25.08 day opened Asset Changes on the
same day. **AAPL** showed USD +276.50 and opened Ledger with the original
interval and the three matching activities, October 30 buy, November 11
sell and November 12 dividend. Back restored date and filters in both
clients. Gio restored the initiating date or contribution row. Baseline
Wails moved focus to the page container. The broader AUD currency grouping
covered two accounts and retained the date-only Ledger scope. Paired
probes found its exact USD −29.0774 subtotal. The final native pair both
disclosed the whole-period scope before opening Ledger with October 28–
November 15 and All accounts and instruments. Gio showed seven rows.
The paired scoped Ledger reads returned seven rows for each client.

## C3 — Asset Changes

Both native Trend views selected the clipped period within the same custom
range. The first weekly point plotted October 28 with November 1 quote
evidence and an October 26 table key, at USD 38,422.66. Both selected
**Month**. The October point plotted on October 28 in Gio. The Wails table
kept the natural key `2026-10`. Both showed October 31 quote evidence and
USD 38,416.02. The paired reads returned exact USD
38,422.6551 and 38,416.0176. Separate missing-price and FX fixtures kept
known subtotals alongside coverage gaps.

The native **Price Change** driver showed USD 294.73 and opened Contribution
with the same selection. **Dividend & interest → AAPL** opened the exact
November 12 USD 12.50 Ledger detail. After closing the detail, Back returned
to the category and Forward returned to its filtered Ledger visit. A separate
residual fixture changed one derived November 12 AAPL snapshot item and its
corresponding derived totals. The resulting USD 206 residual carried the
right date, account and instrument. Its fallback Ledger result was the one
existing USD 12.50 dividend. Authoritative holdings, activities and quotes
kept their original values.

Baseline Wails lost source focus after the driver or category handoff. Six
app-shell regressions reproduced the C2/C3 issue, including both contribution
entry points, exact Ledger ID and scoped residual. The fix saves the original
trigger in the existing navigation snapshot, so Back uses the original date
or row. The affected app and feature run passed 171 tests after the fix.

## C4 — Data Maintenance and Data Health

Independent native price and FX copies each cancelled the first manual edit
with zero quote writes. Each then saved and reopened one intended manual
observation dated November 25 at 00:00 SGT
(`2026-11-24T16:00:00Z`):

| Write | Exact reopened value | Rescan |
| --- | --- | --- |
| C4TARGET price | USD 12.34567891 | C4CONTROL remained. Counted gaps fell from 2 to 1. |
| JPY/USD | 0.006789012345 | SGD/USD remained. Counted gaps fell from 12 to 6. |

Both native clients showed C4CARRY as provisional with zero counted gaps.
Both opened the C4PROVIDER history for November 18–27 and previewed a
single repair and Repair All, each estimating two requests. Cancellation
left zero repair jobs and quote writes. Baseline Wails returned focus to
the tab panel from scoped history and the two repair sheets. Gio returned
to the source action. The three Wails tests reproduced the focus issue
before the fix and passed afterward, including keyboard reopening and
confirmation of the reviewed repair.

A separate paired provider run used deterministic local Yahoo and
Frankfurter responses. It checked failed latest refresh, expired and
policy-invalidated historical reviews, cancelled repair, and partial batch
retry. Retry requested only unfinished SGD/USD and retained completed
quotes. The latest-refresh copies reopened with the USD price 17.12345678,
JPY/USD 140.4321 and SGD/USD 1.3456, with their original provider keys
and timestamps. Historical retry retained the JPY/USD rows at 139.123456
and completed SGD/USD at 1.3456. The stock native session used local
reads, manual writes and repair previews.

## D1 — First household and History Origin

Both schema-only fixtures started with a non-business synthetic marker.
The default Honolulu case ran while UTC was November 30 and the ledger
date was November 29. Both selected November 29. Baseline Wails marked
November 30 **Today** while Gio marked November 29. The failing-first
test used the real Wails DatePicker with a frozen UTC browser clock.
Onboarding now supplies the selected ledger civil day to the shared
control.

Both reopened **Synthetic D1 Default** ledgers posted one
`cash_in/contribution` for exactly CNY 120.125 on November 29.
The persisted Honolulu Origin was `2026-11-29T10:00:00Z`. On separate
copies, leaving the earlier-date onboarding draft before submission
left zero household, member, Origin, account and activity rows. Both
then chose November 27 in Asia/Singapore. Readback found one household,
one member and the Origin `2026-11-26T16:00:00Z`, with zero activities.
Separate controlled tests covered invalid input, failed create, repeated
activation and recovery after a committed create lost its response.

## D2 — Settings and data rebuild

Both native clients rejected identical decimal and grouping separators,
discarded the draft, and reopened with Asia/Tokyo display time while the
Asia/Singapore Origin stayed fixed. The provider-key runs used isolated
synthetic values. Both independently saved and reopened with configured
state, preserved it during General reset, and removed it. Readbacks
recorded configured state only. The scoped financial readbacks were unchanged.

A Wails failure test reproduced a split save through the real SQLite
store and an unwritable presentation destination. The previous durable
preferences and appearance now survive the reported save error. The
runtime quote-cache duration changes after a successful save. A retry
saved the same draft. The test verified exact durable state across reopen,
including independently stored provider configuration. The rollback handles a
returned file-save failure while SQLite remains writable. The two stores do
not provide cross-file crash atomicity.

On fresh candidate copies, a directory temporarily occupied each isolated
presentation-file destination. Both apps reported the failure and retained
the Tokyo and dark-appearance drafts. The durable settings still read
Asia/Singapore and 12 hours. Restoring the files and retrying the same
unsaved drafts succeeded. After reopen, both showed Tokyo and dark
appearance, with the original Asia/Singapore History Origin still present.

Both native clients rebuilt November 26–30. Reopen showed four complete
closed snapshots, November 26–29, with current resolver tags and the
same UTC History Origin `2026-11-26T09:00:00Z`. The dark appearance
draft stayed available. Separately, an injected SQLite write failure
preserved the previous snapshots and dirty range. Removing the fault and
retrying produced the same scoped result.

## D3 — Layout, keyboard and sidebar

Native Simplified Chinese checks covered both light and dark at 1280 × 800
and 900 × 600 logical pixels. The wide fixture displayed the known USD
263.21 subtotal and a chart. The narrow empty state kept the add action
reachable. Tab and Shift+Tab worked in both clients. In two baseline
Wails runs, Escape while a nested **Type** native select was open also
dismissed the parent sheet. A failing-first shared-control regression
verified that the select now dismisses at the first Escape and the sheet
at the next, restoring the relevant focus at each step.

The compact Overview initially reported 23 Data Health findings in Gio
and 21 in Wails, with the same displayed USD 307.83 known subtotal.
A paired probe showed that reading the 30-day trend materialized one
closed snapshot with two additional findings. Wails had retained an
earlier health response. The fix refreshes that exact health query after
the trend succeeds. Tested orderings included a health query that
finished before the trend and one whose stale result arrived later.

Directory was spot-checked in Traditional Chinese, Japanese and English.
Both clients created **Synthetic Parity Group** with the Home icon,
archived it, restored it and reopened to verify its active state. Gio
opened all three object types and the institution's exact linked account.
Wails exercised the object lists and the same grouped Accounts destination.
The scope comparison found only the new active directory group with the
`home` icon, and each copy's closed and reopened rows matched. The empty
Tasks state was checked separately. On paired nonempty `spot-review` copies,
both opened the exact `QA-REVIEW` holdings from the **Review Stock** alert,
paused and re-enabled **Original cost under 100 USD**, and reopened the
same actionable alert. Reopened SQLite held rule revision 3, condition
version 1 and the unchanged seven original activities.

Original captures were emitted in the native QA tool output. At 2× Retina
scale, the 1280 × 800 profiles captured 2560 × 1600 in Gio and 2558 × 1662
including the Wails native title bar. The 900 × 600 profiles captured
1800 × 1200 in Gio and 1798 × 1262 in Wails. The captures cover populated
charts, table and missing-data states, an empty catalog with its primary
action, and the compact dark type-picker drawer. Both native clients also
drag-selected and copied `US$307.83` from the Overview hero and pasted the
formatted value into an isolated local catalog search. The readback scope
showed no financial changes in the four layout runs.

## Candidate verification

| Commit | Reproduced issue and fix |
| --- | --- |
| `e1f90074` | Onboarding Today uses the ledger timezone. |
| `0ef148a5` | Market Data sheets restore focus to their originating action. |
| `7429f09e` | Failed presentation saves restore durable preferences and retain the draft. |
| `96d2c169` | Cross-page analysis handoffs retain the exact source control for Back. |
| `8cdc56dd` | Escape dismisses the native select before closing its parent sheet. |
| `dd676b5f` | Overview refreshes the health count after its trend materializes a snapshot. |

The signed final candidate repeated the native C1 Compare auto-read and
returned USD +1,164.99 at October 31 → November 29. C2 Back focused the
November 12 day and AAPL contribution row in both clients. C3 Back focused
Price Change and the exact dividend's AAPL category row in both clients.
The final C4 pair restored the scoped preview, history, and Repair All
buttons after Escape. Wails reopened Repair All with Return and cancelled
again with zero scoped writes. Both final onboarding calendars labeled
November 29 as Today while UTC was November 30. The candidate onboarding
copies were closed before submission and contained zero business rows.
The first Escape in the compact dark final pair closed the type picker and
focused Type, and the second closed the drawer and focused the titlebar Add
action. Fresh native Overview copies showed 23 findings in both apps with
the same USD 307.83 displayed subtotal.

On `dd676b5f`, the complete Wails frontend suite passed 2,320 tests in 206
files. ESLint, the locale gate, TypeScript checking during the production
build, and both native builds passed. Six affected shared Go and Wails
packages passed. Gio passed 27 selected desktop tests and both full
preferences and localization packages. `git diff --check` passed.

PR #310's `dd676b5f` passed the CI frontend suite, Gio Linux unit tests
and Eino provider acceptance. The main macOS check and Gio Darwin build
failed with disk exhaustion. The main job recorded failures writing test
logs and fixtures, linking and creating temporary files. Two built-in AI
assertion errors in that run remain unverified in a healthy runner. The
Gio titlebar check was skipped after the build failure.
[Main macOS check](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46357191568/job/141643932259) ·
[Gio Darwin build](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46357191633/job/141643932726) ·
[Gio Linux tests](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46357191633/job/141643932944) ·
[Eino acceptance](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46357191597)

Gio workflow elapsed time rose from 3m 37s on `ddd7f2d8` to 5m 17s.
Darwin runner queue time rose from 7s to 4m 48s. Linux execution fell
from 3m 33s to 3m 21s. The main workflow fell from 5m 05s to 4m 42s,
with disk exhaustion on both commits.
[Baseline Gio workflow](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46354014419).

The covered paths use the existing analysis, valuation and Ledger
contracts. Runtime changes are confined to focus restoration, calendar
day labeling, failed-save recovery and one Overview health refresh after a
successful trend read. No performance benchmark was run. Full VoiceOver,
real IME composition and the Stage 7 items remain outside this batch.
The independent Linux native desktop and Chromium GUI comparison was
unavailable in this session. The Linux Gio unit result is separate.
