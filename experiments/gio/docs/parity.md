# Gio and Wails capability and layout checklist

This is the Stage 1–6 checklist for the opt-in Gio preview. Implemented cells
describe runnable Gio behavior. Evidence cells link to the fixture and platform
records in the [roadmap](roadmap.md). Those records distinguish shared Go
comparison, Gio interaction tests, Linux X11, and native Mac interaction.
Each gap remains open until its workflow has implementation and verification.
The open capability column tracks implementation work. The
[Stage 6 exit gates](roadmap.md#stage-6-exit-gates) track the independent
interactive Wails and target-platform checks.
The [follow-up Linux acceptance](roadmap.md#follow-up-linux-acceptance)
records the reopened household name, Tasks tab navigation, missing quote
evidence and which analysis paths materialize SQLite snapshots.

Compare the Wails page title, navigation, section order, primary actions,
compact layout and feedback. A deliberate layout departure needs a reason and
its own evidence. Native Mac, VoiceOver and IME acceptance apply across the
in-scope pages. Earlier Mac runs cover the individual workflows named in the
roadmap.

Shared chart components landed through #286. Return, Asset and Wealth
History Trend use lines. Contribution uses signed bars, Change Drivers uses
a waterfall, and single-date Wealth History Allocation uses a donut or signed
bars.
Each integration has a keyboard-readable view of the underlying values.
The visual snapshot tests render localized synthetic examples of every chart type,
including the shared Sankey flow diagram. Each additional chart integration
needs an accessible table and its own rendering, interaction and platform
evidence.

| Wails entry and stage | Implemented in Gio and layout | Verified evidence | Open capabilities and layout |
| --- | --- | --- | --- |
| [Shell and navigation](../../../frontend/src/app/navigation.ts) (2) | Sidebar groups, Back, Forward and Recent above page content. Wide sidebar, narrow rail and expanded narrow sidebar. Localized control names and shared window size restore. Visits retain supported filters, drafts, position and focus. | [Navigation and directory](roadmap.md#navigation-and-directory-object-milestone) · [Recent and icon navigation](roadmap.md#institution-icons-and-recent-milestone) | Compare placement of attention counts, breadcrumbs, actions and detail contexts. Verify retained keyboard focus and scroll for every new route. |
| [Blocked startup](../../../frontend/src/features/startup/BlockedStartupPage.tsx) and [Onboarding](../../../frontend/src/features/onboarding/OnboardingPage.tsx) (3) | Ordinary database open, schema/lock feedback and startup restore reconciliation precede the workspace. The default Gio directory can hold an independent Wails-format copy. First launch with an empty database reaches household setup. Onboarding confirms the persisted household and enters Accounts. | [Startup and ledger ownership](roadmap.md#startup-and-ledger-ownership) · [Household onboarding](roadmap.md#household-onboarding-milestone) · [Interrupted startup recovery](roadmap.md#interrupted-startup-recovery) | Manual backup selection and restore in the blocked UI, detailed diagnostics, native Mac lifecycle and release acceptance. |
| [Overview](../../../frontend/src/features/overview) (3, 6) | Current valuation, base currency, read time and coverage precede Household net worth trend. Available funds shows Today and Within 30 days with a workspace link and a date-scoped Missing rules action. Needs attention and Next 30 days sit together on wide layouts and stack at narrow widths. Needs attention shows the local Data Health issue count, priority findings with scoped links, and a Ledger entry when History has no activity. A Tasks summary links the upcoming, investment review, and reconciliation counts to their tabs. Next 30 days uses the shared action window and opens product details, due receipts, source availability rules, exact reservations or Data Health where applicable. The history card offers period controls, readable daily values, scoped Data health and Wealth History or Start History. Asset and liability category cards precede the Sankey. Each real Sankey path opens its exact account. Institution, account type, member and group follow in that order and open filtered Accounts lists. Recent activity groups the existing Overview records by ledger date and links to the full Ledger. The Sankey expands the shared chart table with every allocation path. Cards stack at compact widths. Back restores scope, scroll and source focus. Ledger changes refresh the valuation. Read errors retain the previous successful result and offer Retry. | [Live Overview](roadmap.md#live-overview-milestone) · [Sankey](roadmap.md#overview-asset-composition-sankey) · [Net-worth history and coverage](roadmap.md#overview-net-worth-history-and-coverage-links) · [Allocation summaries and filtered accounts](roadmap.md#overview-allocation-summaries-and-filtered-accounts) · [Available Funds from Overview](roadmap.md#available-funds-from-overview) | Custom history dates and provider-specific recovery actions. Native comparison remains open. |
| [Accounts](../../../frontend/src/features/accounts/AccountsPage.tsx) (3–5) | Institution-first list and exact account detail. Overview opens institution, account type, member or group filters, including unassigned institutions and groups. Archive selection and scoped Back navigation remain available. Catalog creation, maintenance, ownership, archive and restore. Managed products offers fixed-account setup and opens products by contract ID. Review Back retains the draft and Cancel restores Add product. Scoped balance reconciliation and Holdings trade/cash actions. Liability Record a change places the operation and amount ahead of the effective date and note, like Wails. Balance and Holdings cash accounts have a dedicated Record debt activity entry which fixes the cash endpoint. Liability increases and decreases expose the Wails reason sets. Balance correction uses Reconciliation. When History has no Origin, the household Starting Point form resumes the selected account action after readback. Gio wraps controls in the account page and opens the exact Ledger activity at confirmation, with Back and focus returning to the account action. | [Accounts and Catalog](roadmap.md#stage-3-progress) · [Overview filter handoff](roadmap.md#overview-allocation-summaries-and-filtered-accounts) · [Card and debt posting](roadmap.md#card-purchases-refunds-and-debt-posting) · [Cash-side debt and liability reasons](roadmap.md#cash-side-debt-entry-and-liability-reasons) · [Account Starting Point](roadmap.md#starting-point-from-a-liability-account) · [Investments](roadmap.md#stage-5-review-checkpoint) · [Account-detail product setup](roadmap.md#product-setup-from-account-detail) | Compare remaining Wails filters, account cards and action grouping. Add backdated/manual value changes, liability-specific amendment editors, Starting Point handoffs from more account actions and broader Holdings operations. |
| [Ledger activity](../../../frontend/src/features/history/HistoryPage.tsx) (1, 4) | Activity list, account/instrument/type/date filters, keyset paging, origin and details. Scoped posting, repeat, correction and reversal. Shows immutable linked outcomes and maintains supported visits and retry. Custody transfer selects the source security and destination account, reviews both quantities, and keeps filters on Back. A posted transfer can be corrected to an existing Holding or reversed. The receipt preserves both legs and links the immutable records. Quantity adjustments add or remove units and show any recorded original cost. Account and holding entries preserve the original account or Holding ID and restore the initiating action on Back. | [Ledger activity](roadmap.md#stage-1-acceptance) · [History filters and activity detail](roadmap.md#history-filters-and-activity-detail-milestone) · [Stage 4 exit review](roadmap.md#stage-4-exit-review) · [Custody transfer](roadmap.md#position-transfers-between-holdings-accounts) · [Custody correction and reversal](roadmap.md#correct-and-reverse-a-custody-transfer) · [Ledger quantity adjustments](roadmap.md#ledger-quantity-adjustments) · [Scoped quantity adjustments](roadmap.md#account-and-holding-quantity-adjustments) | Wider endpoint edits, additional session-linked entry families, more posting types, additional calculators and linked adjustments. Compare action placement and compact sheet behavior. |
| [Directory](../../../frontend/src/features/directory/DirectoryPage.tsx) (2) | Members, Institutions and Groups tabs with search, archive filtering, editor and detail page. Create/edit/archive/restore guardrails, inline institution creation, and linked accounts. Back retains tab, filter, and focus. | [Directory and General settings](roadmap.md#stage-2-progress) | Verify compact layouts and keyboard/IME for search, icon and edit flows. Compare Wails list overflow, compact actions and object-details presentation. |
| [Settings](../../../frontend/src/features/settings/SettingsPage.tsx) (2, 6) | Tabbed preferences, appearance/language/theme, date and number formats, market data preferences and available diagnostics. Shared draft, explicit save/discard/reset, key-specific save, durable reopen. | [General settings](roadmap.md#stage-2-progress) · [Current Gio behavior](../README.md#settings-and-sidebar) | Compare order and responsive placement for in-scope controls. Provider coverage and operations belong to Market data and Data health. Advanced integrations are paused under Stage 7. |
| [Investment assets](../../../frontend/src/features/portfolio/PortfolioPage.tsx) and [Instrument detail](../../../frontend/src/features/investments/InstrumentDetailPage.tsx) (5) | My holdings defaults to asset-class groups with instrument counts, separate currency subtotals, quantities, costs, market values and unrealized gains or losses. It supports search, group and account disclosure, zero holdings, and existing detail and analysis actions with focus restoration. Shared column controls sort instrument rows or flattened account rows inside each asset group. Numeric sorting retains separate currencies and quantity units, leaves unavailable values last within a currency, and preserves the selected order on Back. Account detail posts ordinary buys, sales and liquidation in the instrument currency and cash dividends in the selected payment currency. A foreign trade identifies its native cash balance and directs any separate conversion to Ledger. Before History starts, Accounts records several distinct ordinary positions. Starting Point reviews the quantity and explicit cost for each account and instrument in its native currency. Account and holding actions support outgoing and incoming custody transfers and restore the initiating focus. After History starts, the account action imports an unheld ordinary security with dated quantity and exact native cost, without cash effects. Investment Assets has the Wails account picker and the same import. Its receipt restores the originating action and search. General Ledger follows the Wails chooser, which omits import. The Instruments tab searches the full catalog, including unheld and archived entries, and opens the existing instrument or managed-product detail. Ordinary instruments support creation, provider or manual routing, identity edits, and confirmed archive or restore. Catalog rows show the latest saved quote and source. Allocation & trend shows the shared instrument-type breakdown, portfolio value by ledger day, and linked included accounts. The selected range, table disclosure, tab, scroll and focus survive a visit to an account. Supports empty and error states, with Retry on read failure. | [Holdings and instrument detail](roadmap.md#holdings-and-instrument-detail) · [My holdings groups](roadmap.md#my-holdings-groups) · [Stage 5 review](roadmap.md#stage-5-review-checkpoint) · [Multiple opening positions](roadmap.md#multiple-opening-positions-and-native-costs) · [Foreign settlement](roadmap.md#trades-in-a-foreign-settlement-currency) · [Dated position import](roadmap.md#account-position-import-after-history-starts) · [Investment Assets import](roadmap.md#dated-import-from-investment-assets) · [Ledger custody transfers](roadmap.md#position-transfers-between-holdings-accounts) · [Account-scoped custody transfers](roadmap.md#account-scoped-custody-transfers) · [Allocation and portfolio trend](roadmap.md#allocation-and-portfolio-trend) | Detailed metal conversion evidence, managed opening positions, market-price trade calculators, and broader backdated trade replay. Compare section order and compact detail navigation. |
| [Available funds](../../../frontend/src/features/liquidity/AvailableFundsPage.tsx) (5) | Today, 7-day, 30-day and custom windows, optional early withdrawal, a five-column currency breakdown with a labeled layout at narrow widths, coverage, source filters and retained navigation. The window comparison links directly to the source filters and the global reservation manager. Compact source rows keep their direct actions visible and disclose fee and reservation details on demand. Ordinary sources support quick and advanced rules, revision-aware save, confirmed reset and same-horizon readback with focus restoration. Reservation management from the asset list and individual eligible sources. Add, edit and release use the shared revision-aware commands, and the selected date and early-withdrawal option carry through readback. The global list includes reservations whose sources are unavailable and gives a clear empty state with a return to Available Funds. Links from Overview and Tasks resolve against a fresh read and open the exact policy, source reservations, or a particular reservation in the global list. Term deposit detail shows terms, maturity receipt and linked History. Add product opens the eligible account or a chooser, then previews and records an opening or an existing term deposit or locked product. After confirmation the product opens from its funding source. Standalone locked-product detail records valuation and reviews and posts redemption. Interest uses the permitted product command with applicable paid-through date or remaining forecast and links the latest receipt to Ledger. Terms edits use the standalone revision-aware Save. Pre-maturity term-deposit receipt is available from product detail. Tasks retains its due-only shortcut. Product operation history pages through exact effective times and reversal status. Grouped undo appears in product detail for the latest eligible operation and uses the shared preview and record flow. The preview shows the recorded operation, affected cash, contract values, and ledger effects. Pagers above the list keep refresh and paging reachable at compact widths. The independent writes survive reopen with exact values. | [Available Funds from Overview](roadmap.md#available-funds-from-overview) · [Ordinary source rules](roadmap.md#ordinary-source-availability-rules) · [Read-only Available Funds](roadmap.md#read-only-available-funds) · [Term deposit receipt](roadmap.md#confirm-actual-term-deposit-receipt) · [Standalone product setup](roadmap.md#standalone-product-setup-in-available-funds) · [Standalone locked-product lifecycle](roadmap.md#standalone-locked-product-valuation-and-redemption) · [Standalone interest and terms](roadmap.md#standalone-product-interest-and-terms) · [Pre-maturity receipt](roadmap.md#standalone-pre-maturity-term-deposit-receipt) · [Operation history](roadmap.md#product-operation-history) | The [paired native reservation and grouped undo run](#reservation-and-grouped-undo-acceptance) covered the standard flow. Renewal is available from Reconciliation. |
| [Tasks and checks](../../../frontend/src/features/tasks/TasksPage.tsx) (5) | Upcoming, Investment review and Reconciliation tabs. Upcoming includes product schedules, ordinary source access, reservation issues and eligible sources from the shared projection. Its filters and paging retain the selection while Back restores the originating link. Published pending review and eligible open card sessions link to the selected records. Reconciliation starts and opens single or mixed sessions from active Holdings, Balance and Manual value accounts. The picker defaults to all active accounts, filters by owner, account type and institution, and keeps hidden selections during bulk actions. Review shows the captured time and checks per account. Holdings previews and records a whole-position cost correction or a target quantity with its applicable cost. The current quantity and unit cost are visible above the form. A single dated route offers Buy, Sell, Cash dividend, Transfer position and Adjust position for the selected ordinary holding. Completeness links a dated import of an existing instrument, cash added/removed and Add product for new or already-held term deposits and locked products. Cash checkpoints fix the currency for single-leg entries. They also support outgoing and incoming two-account transfers with a fixed checkpoint endpoint and exact different-currency receipts. Currency conversion stays in the selected account and matches the checkpoint on either leg. Debt draw and payment keep the relevant cash or debt endpoint fixed under the selected checkpoint. The shared value update opens from Balance and Manual value checkpoints with the recorded amount and Wails reason choices. The exact receipts show saved before/after evidence and prior check attempts. Back from Ledger restores the link and open disclosures. Ordinary holding, cash, completeness, product and removed-item checks preserve outcomes and source evidence. Product cards display the saved terms and removed cards retain prior values and attempts. The active locked-product checkpoint previews and records linked terms and policy changes, valuations, received interest, actual settlement and atomic renewal. The active term-deposit checkpoint previews and records linked terms, interest with the applicable paid-through date or remaining forecast, settlement and renewal. The journal shows exact values, receipt dates and companion Ledger activity where applicable. Confirm account previews the remaining checks and keeps existing evidence, with an explicit completeness acknowledgement and individual review required for exceptions. Pause, resume, complete and explicit partial close use shared session reviews, with completed holdings sessions retained as read-only records. Cancel returns focus to the same action, a stale review retains input, and a failed acknowledgement retries the same plan. Gio places cost-only correction on the holding card, uses an action strip for dated activity, and shows audit evidence beside the receipt. Wails puts the total-cost field in the general adjustment form and selects kind and trade side inside Record a change. Both apps have separate 25-row Recent and Linked changes journals. Gio places paging controls above each slice and restores the exact receipt and page on Back. | [Term deposit Tasks](roadmap.md#term-deposit-tasks) · [Investment and reconciliation Tasks](roadmap.md#investment-review-and-card-reconciliation-tasks) · [Holdings cost correction](roadmap.md#reconciliation-total-cost-correction) · [Session-linked quantity targets](roadmap.md#session-linked-holding-quantity-targets) · [Dated History posting](roadmap.md#dated-history-posting-from-a-reconciliation-checkpoint) · [Account completeness import and linked cash](roadmap.md#account-completeness-import-and-linked-cash-entries) · [Linked locked-product valuation](roadmap.md#linked-locked-product-valuation-in-holdings-reconciliation) · [Linked locked-product interest](roadmap.md#linked-locked-product-interest-receipt) · [Linked locked-product settlement](roadmap.md#linked-locked-product-settlement) · [Linked locked-product terms](roadmap.md#linked-locked-product-terms) · [Linked locked-product renewal](roadmap.md#linked-locked-product-renewal) · [Add product](roadmap.md#add-product-from-holdings-reconciliation) · [Linked term deposit](roadmap.md#linked-term-deposit-terms-and-receipts) · [Product and removed evidence](roadmap.md#product-and-removed-item-checkpoint-evidence) · [Session journals](roadmap.md#reconciliation-journals-and-paging) · [Linked conversion](roadmap.md#linked-currency-conversion) · [Linked cash transfer](roadmap.md#linked-cash-transfer-in-holdings-reconciliation) · [Linked debt and account value](roadmap.md#linked-debt-and-account-value-changes) · [Mixed reconciliation creation](roadmap.md#start-a-mixed-account-reconciliation) · [Checking and closure](roadmap.md#check-and-finish-a-holdings-reconciliation) · [Confirm account](roadmap.md#confirm-a-holdings-account) | Additional reminder details, review rules and lifecycle, broader account-scope investment entries, and archived inventory. The [shared SQLite reopen repair](roadmap.md#linked-product-valuation-reopen-regression) is verified separately. Compare badges, tab summary, and navigation across the complete workflows. |
| [Wealth history](../../../frontend/src/features/historical-overview/HistoricalOverviewPage.tsx) (6) | Capture controls, closed-day and comparison shortcuts, endpoint summaries and reconciliation precede Change, Category comparison, Accounts and Trend. Single-date Allocation opens with class/currency controls, chart and keyboard-readable list. Category comparison pairs A and B bars on one scale. Change ranks comparable balances and presents separate-review accounts. Account and component sheets retain both endpoints, coverage and scoped Ledger activity navigation with restored focus. Component details show each applied price and FX observation, its effective date or time, retrieval and recorded conversion direction. Trend has three metrics, a line chart, the daily evidence table and date actions. | [Account captures](roadmap.md#wealth-history-account-captures) · [Allocation and category drill-down](roadmap.md#wealth-history-allocation-and-category-drill-down) · [Trend chart and date actions](roadmap.md#wealth-history-trend-and-date-actions) · [Paired Allocation and Change](roadmap.md#paired-wealth-allocation-and-change) · [Quote evidence and Linux comparison](roadmap.md#wealth-history-quote-evidence-and-linux-comparison) | The paired macOS capture and Ledger round trip passed. Missing quote and FX inputs still need interactive Wails comparison. Gio retains endpoint and Trend selections independently. |
| [Return analysis](../../../frontend/src/features/insights/ReturnAnalysisPage.tsx) (6) | Title, Calendar/Trend/Contribution tabs, then a shared filter card with scope and effective dates, followed by More filters. Its collapsed summary retains valuation, cash and applied choices. Account, currency, asset class, member and instrument controls use a compact grid. Calendar has Month and Year, their respective day and month grids, a period summary, contributors and a right-hand day detail. Trend follows display, period summary, interactive line chart, daily table and sources. The cumulative viewport includes the prior civil day. Missing observations interrupt the plot and carry a visible reason. Contribution places signed ranked bars and a keyboard-readable list before searchable Details. A bar or table row opens the right-hand breakdown. Its Ledger activity link retains supported filters. Back restores the search, ranking and focus. Dividend and realized gain detail display the amount without rate fields. Total return shows rate and rated-day coverage. The link explains when Ledger will open for all accounts and instruments. Month controls stop at the start month and the current month so the synthetic preview browses its recorded period. | [Return Calendar](roadmap.md#read-only-return-analysis-calendar) · [Shared filters and projections](roadmap.md#return-analysis-filters-trend-and-contribution) · [Contribution detail and Ledger activity](roadmap.md#contribution-detail-and-ledger-activity) · [Additional filters and dates](roadmap.md#additional-analysis-filters-and-effective-dates) · [Calendar year](roadmap.md#return-calendar-year-and-month-detail) · [Contribution ranking and search](roadmap.md#contribution-ranking-and-search) · [Date shortcuts and chips](roadmap.md#analysis-date-shortcuts-and-individual-filter-clearing) · [Return Trend chart and daily data](roadmap.md#return-trend-chart-and-daily-data) · [Contribution ranking chart](roadmap.md#contribution-ranking-chart-and-detail) | The paired macOS scoped and portfolio Contribution workflows passed. See the cross-page checklist for remaining acceptance. |
| [Asset changes](../../../frontend/src/features/insights/AssetChangesPage.tsx) (6) | Title, Asset trend/Change drivers/Categories tabs and the shared filter card. Change drivers shows the value summary, waterfall and grouped attribution. Chart and group selections open a retryable breakdown with shared instrument and account rows. Eligible drivers open Contribution with the shared range and filters. Back restores the originating driver focus and Forward restores Contribution. Asset trend displays all shared metrics and frequencies with an interactive line chart and table. Missing periods have dated markers, and known subtotals remain readable. For incomplete valuations, Asset Trend and Change Drivers link to Data Health with the effective analysis dates and restore the tab, filter and initiating control on Back. Categories starts on Spending and opens a retryable breakdown with dated Ledger records from the shared read. Ledger uses the exact recorded activity when available and retains the date, account and instrument filters for its timeline. Back restores the category row and focus. The Calendar day link opens Change drivers with the selected day and supported Return filters. Back restores the calendar and day focus. | [Asset Changes and Return handoff](roadmap.md#asset-changes-and-the-return-day-link) · [Change Drivers waterfall](roadmap.md#change-drivers-waterfall-and-breakdown) · [Change Drivers to Contribution](roadmap.md#change-drivers-to-contribution) · [Asset Trend chart](roadmap.md#asset-trend-chart-and-period-coverage) · [Additional filters and dates](roadmap.md#additional-analysis-filters-and-effective-dates) · [Date shortcuts and chips](roadmap.md#analysis-date-shortcuts-and-individual-filter-clearing) · [Category records](roadmap.md#asset-changes-category-records) | Detailed missing evidence and residue-specific Ledger cases remain. The paired macOS account-filtered day → drivers → Contribution → Ledger workflow is recorded in the [desktop acceptance](stage6-desktop-qa.md#macos-account-filtered-return-and-ledger-chain). |
| [Market data](../../../frontend/src/features/marketdata/MarketDataPage.tsx) (6) | Title, Data health link, Update latest data and More actions precede Instruments and FX rates. Global stale or forced refresh and scoped instrument/FX refresh use configured sources. Historical repair previews work and blockers before confirmation with progress, cancellation, scoped retry and terminal quote readback. Gio previews instrument scope before starting. The quote history sheet has date and source controls, FX direction, the selected current quote, chart and exact observation table. It links to Data Health with date and target scope, and Back restores the sheet. Gio places the table jump near the filters and makes the CoinGecko attribution link copyable. The manual forms use exact decimals, explicit Save and retained input on failure. FX rows edit their source in a compact sheet. Instrument source editing adds explicit provider lookup, compatible choice, validation, save and retained retry. Gio confines lookup changes to binding and routing fields to preserve catalog identity. Agent evidence shows the selected target's coverage findings and saved audit. Active instruments can record a closed date using the Wails command. | [Stored Market data](roadmap.md#stored-market-data) · [Manual quote entry](roadmap.md#manual-instrument-price-and-fx-entry) · [Refresh and sync](roadmap.md#explicit-current-refresh-and-historical-sync) · [Quote history](roadmap.md#selected-instrument-and-fx-quote-history) · [FX sources](roadmap.md#fx-sources-and-focused-provider-repair) · [Instrument binding](roadmap.md#instrument-quote-source-and-provider-binding) · [Agent evidence and closures](roadmap.md#local-agent-coverage-evidence-and-closed-dates) | Broader instrument catalog editor and deeper Agent audit tools. See the [follow-up order](roadmap.md#follow-up-order-across-stages-4-to-6). |
| [Data health](../../../frontend/src/features/data-health/DataHealthPage.tsx) (6) | Coverage counts and the finding groups precede read-only focused findings and blocking prerequisites. Overview carries date, account, instrument and FX scope. Adjacent days group by component and diagnosis. Inspect and Back preserve scope and focus. A ready snapshot finding opens a selected-date preview and confirmation with the shared 31-day rebuild, progress, stop after the current batch, retry and recheck. Manual prerequisites open the same price or FX form with the finding’s target and date. Quote findings open history with their target and dated window and restore focus without a scan on dismissal. Executable provider findings reuse the scoped preview, progress, details, cancellation and retry. Binding prerequisites open the selected instrument's source editor. A missing CoinGecko key opens and focuses the key field in Market data settings. Returning without a change restores the prerequisite action. A successful save or removal refreshes the Overview scan on return. Agent prerequisites open the relevant target and dates, with a route back to the finding and recheck after a closure save. Global Repair all previews its full plan before starting. | [Local diagnosis](roadmap.md#local-data-health-diagnosis) · [Overview coverage handoff](roadmap.md#overview-net-worth-history-and-coverage-links) · [Repair all](roadmap.md#review-cancel-and-verify-a-data-health-repair) · [Focused snapshots](roadmap.md#focused-snapshot-inspection-and-repair) · [Manual quote entry](roadmap.md#manual-instrument-price-and-fx-entry) · [Quote history](roadmap.md#selected-instrument-and-fx-quote-history) · [Focused provider repair](roadmap.md#fx-sources-and-focused-provider-repair) · [Instrument binding](roadmap.md#instrument-quote-source-and-provider-binding) · [Agent evidence and closures](roadmap.md#local-agent-coverage-evidence-and-closed-dates) | Additional recovery and coverage presentation refinements. |

Stage 6 remains subject to its [workflow and platform exit gates](roadmap.md#stage-6-exit-gates).
The [five highest-priority paired flows](roadmap.md#five-highest-priority-paired-desktop-flows)
list the automated references, packaged desktop checks and native macOS
interactions separately.
The [paired repair and refresh checkpoint](roadmap.md#paired-data-health-repair-and-mixed-latest-refresh)
records the independent-copy results and the Linux Wails launch limit. The
[desktop procedure](stage6-desktop-qa.md) covers the stock macOS fixture and run commands.
The [filtered Calendar handoff checkpoint](roadmap.md#paired-filtered-return-calendar-keyboard-handoff)
records back-navigation scroll and day focus separately from the Wails
automated reference.
The [Contribution to Ledger checkpoint](roadmap.md#paired-contribution-to-exact-ledger-record)
records the scoped dividend receipt, the return to the searched result and
the separate evidence from the Wails adapters, frontend and packaged Gio.

## Return Analysis and related navigation

The reference [Wails interaction regression](../../../frontend/src/features/insights/ReturnAnalysisPage.test.tsx)
covers choosing a historical month, retaining the effective period, and
carrying instrument, account, currency, native valuation and cash options.
Its tab-switch scenario moves from September to August 2026, passes
`2026-08-01` through `2026-08-31` to Trend or Contribution, then returns to
August Calendar with the same selection.

- [x] Open Return Analysis and place month navigation above the calendar
  summary, grid and contributors. Open and close the right-hand day detail.
- [x] Align page title → Calendar / Trend / Contribution tabs → shared
  filters → active content. Compare compact wrapping and keyboard traversal.
- [x] Set a historical month, instrument scope, additional account and
  currency filters, native valuation and cash inclusion. Switch Calendar,
  Trend and Contribution. Verify the effective closed range and the same
  filter values through the owning Go request and Wails reference.
- [x] From a calendar day, open Asset Changes for that day with the
  supported scope, valuation, cash and additional filters. Back restores
  the originating month, active filters, scroll and day focus.
- [x] From a contribution detail, open Ledger activity with the supported
  dates, account, instrument and kinds. Explain any unsupported filter
  such as currency, asset class or member. Back restores Contribution, its selection
  and focus.
- [x] Show rate and rated-day coverage for total return and explain a valuation
  fallback or missing inputs in Contribution detail. When the shared Ledger
  hint covers the whole period across accounts and instruments, show that
  scope next to the action.

### Instrument catalog

Gio adds ordinary instruments with the shared catalog command. The form accepts
manual, provider and Agent quote sources. Provider lookup fills the selected
identity and denomination during creation. Existing denomination remains
read-only. The form exposes gold and silver templates, their holding unit, an
explicit reference-price preview, and advanced source and icon settings. Catalog
rows show the saved current quote, timestamp and provenance from the same query
used by Market Data. The initial compact form keeps identity fields visible and
places optional configuration under Instrument settings on edit. The native
comparison and the detailed metal-conversion evidence remain open.

### Instrument detail data

An ordinary instrument opens on Holdings. Data shows the selected quote at its
stored precision with its source and timestamp. When the quote currency differs
from the household base currency, it also shows the oriented exchange rate or
its unavailable state. Price and FX histories use the same date and source
controls, chart and exact observations table as the Market Data sheet. The FX
history opens with the instrument currency converted to the household base
currency and can show the reverse direction. Quote source editing and manual
price entry reuse the scoped Market Data sheets and return focus to their
action. Back restores the active tab, history settings and account scope.

### Instrument market performance

Performance shows descriptive price or unit NAV change for the same six
periods as Wails. The chart and headline use one shared
`InstrumentQuotePerformanceSeries` read with saved daily observations and
the backend's actual first and last dates. A price-basis break separates line
segments. An observation in another currency remains in the exact table.
Sparse daily history can populate the chart while the matching return remains
unavailable. A separate `InstrumentQuoteReturns` read shows the available
fixed periods and their annualized figures. Back keeps the selected period and
table disclosure along with the instrument and account scope. Managed products
continue to open their contract details.

### Account positions

The account Investments section reads the exact scoped holding groups used by
Wails. Current, Closed and All filter those rows. Closed positions carry their
recorded amounts, and the currency totals cover current positions. Group
disclosure, sorting and the position filter survive Back. Opening instrument
detail, Ledger activity or analysis retains the source account. An eligible
cash dividend starts with the selected holding fixed and credits the selected
cash currency. The targeted Gio regression covers the closed position of an
instrument held in two accounts and the account-specific dividend entry. A
separate paired test checks an exact EUR credit to a USD brokerage while
retaining its USD balance, holding quantity and cost.

### Ledger row summaries and date shortcuts

Ledger rows summarize the recorded activity, account, instrument and available
amounts using the shared activity page and archived-inclusive references. Cash
amounts keep the exact recorded decimal when currency rounding hides digits.
History reuses the 1D–All date presets and previous/next controls. Each preset
uses the History Origin timezone and leaves account, instrument and type filters
in place. The Gio regression uses synthetic AUD fee and USD dividend records,
checks date ranges against the Wails adapter and restores the scope on Back.
The row's More actions control loads the same eligibility as the detail.
Repeat and correction open their existing drafts, and reversal opens its
review. The Gio regression checks return focus, stale eligibility and
confirmation before a write. A linked term deposit opens the existing product
page. Collapsed custody and position rows resolve their recorded holding IDs
through the same archived-inclusive batched read Wails uses. They show exact
recorded quantities and the direction of adjustments. Custody transfers
show both readable account names. An unavailable holding reference leaves the
other facts visible. Returning to Ledger from another page reads the references again.

Historical rows open a contextual drawer over the retained list; Close and
Escape restore the originating row and its filters and scroll. Direct links and
post-write receipts keep their full detail route, including account, instrument
and immutable amendment links. The list keeps its loaded count and selects All
when the query is unbounded. It shows the History timezone and query period.
The snapshot-health link opens the existing Data Health scan and repair page;
it does not claim a health result or duplicate its rebuild operation on Ledger.

Standalone bank-account fees with a single fee-classified cash effect use the
same guarded correction and reversal path as eligible bank expenses. Linked
reconciliation records, associated investment fees, tax and other unsupported
shapes are not made eligible by that classification. An untouched ordinary cash
draft retains its captured millisecond instant; explicitly choosing a date or
time uses the selected local minute. List and contextual detail currency display
respects the user's separators and retains a canonical exact value when normal
rounding hides digits. Full receipts keep their exact amount-and-currency text.

### Reservation and grouped undo acceptance

The paired macOS native run at `0df199b` started Gio and Wails from independent
copies of one synthetic household. Both saved and released the selected EUR
reservation under the same custom date and retained the same-name USD
reservation. The released EUR record and restored product reservation remained
available after a normal quit and reopen. Gio presents released rows in the
manager, and Wails presents them under a released-history disclosure.

In both apps, Accounts opened the settled contract through Managed Products.
Readback before and after the grouped undo preview matched for cash, product,
reservation and operation records. Confirmation restored the same exact cash
and contract value, reactivated the original reservation, and recorded one
linked undo receipt. The paired Gio regression also rejects a stale reservation
revision, loads a fresh preview, and replays the confirmed request after a
lost response. Renewal retains its Reconciliation workflow.

### Credit-card statement journal handoff

An active card statement opens its exact session in Tasks for individual
checkpoints, ordinary ledger entries and the linked and recent journals.
Back restores the selected statement and initiating link. Independent copies
confirm the same USD 44.6912 owed and exact linked receipt in Gio and the Wails
Go adapter. Cancelling a reviewed purchase leaves the original record intact.

## Stage 1–6 acceptance

The assessment covers ordinary opt-in desktop use. The linked evidence
distinguishes paired service tests, native windows and earlier checkpoints.

| Stage | Assessment and representative journey | Remaining differences |
| --- | --- | --- |
| 1 · Ledger reads | Substantially aligned. Ledger opens, pages in stored order, retains its results on a failed append, and reopens the same recorded day and activity. [SQLite, frame and native Mac evidence](roadmap.md#stage-1-acceptance). | Layout and scrolling differ at compact widths. |
| 2 · Shell, settings and directory | Substantially aligned. Change language, appearance or date format and reopen; search and edit a Directory record; Back restores the scoped list and its focus. [Native Mac preferences and Linux directory evidence](roadmap.md#stage-2-progress). | Complete the paired compact Directory and settings layout pass. |
| 3 · Household, Overview and Accounts | Substantially aligned in the opt-in app. Set up a household, open populated or incomplete Overview, drill down to a scoped account and inspect its native valuation. [Copied ledgers, overview and account milestones](roadmap.md#stage-3-progress). | Direct manual-value and backdated account entry still has fewer shortcuts. The existing reconciliation path covers the supported checkpoint adjustment cases. |
| 4 · Ledger writes and evidence | Substantially aligned for everyday scoped posting, grouped cash correction and reversal, ordinary bank expense amendments and exact receipts. Cancel preserves the ledger and verified retries preserve the original mutation. [Ledger exit review](roadmap.md#stage-4-exit-review), [paired expense corrections](stage6-desktop-qa.md#macos-standalone-bank-expense-amendments). | Some activity kinds lack the broader Wails replacement editor. Expense categories, extra calculators and some dated posting routes remain narrower. |
| 5 · Investments, products and tasks | Substantially aligned for holdings, foreign dividends, instrument performance, reservations, common product lifecycle, card reconciliation and acknowledging published review alerts. [Packaged instrument and card evidence](stage6-desktop-qa.md#macos-card-statements-market-performance-and-refresh), [paired acknowledgement](stage6-desktop-qa.md#macos-published-investment-review-acknowledgement). | Review rule and suppression management, more account-scoped operations, and uncommon multi-account reconciliation cases remain. |
| 6 · Analytics and maintenance | Substantially aligned for the account-filtered Return Calendar, Change Drivers, Contribution and Ledger chain, wealth captures and guarded historical quote repair. [Paired analysis](stage6-desktop-qa.md#macos-account-filtered-return-and-ledger-chain), [expiry and retry](stage6-desktop-qa.md#macos-historical-repair-expiry-and-retry). | Compare missing-price and missing-FX Wealth History evidence, residual Ledger cases and broader catalog and audit tools. |

Native VoiceOver and IME, Linux Wayland, paired desktop performance, and
production startup and recovery remain deferred release gates. Stage 7 stays
paused.

## Paused Stage 7

Advanced integrations, backup/restore/export, mobile pairing, MCP, the
built-in assistant, native integrations and distribution remain paused.
Synthetic startup and recovery evidence belongs to Stage 3. Activation on a
real ledger, production startup ownership, distribution and default-shell
cutover retain separate gates.
