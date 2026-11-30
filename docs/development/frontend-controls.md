# Shared frontend controls

This is the control-reuse contract referenced by `frontend/AGENTS.md`; the
engineering guide remains authoritative for architecture and financial rules.

## Discover and reuse

Search `src/components/ui`, `src/components/layout` and neighboring features
before writing UI. Use DatePicker/TimePicker for date/time entry, NativeSelect
or FilterableSelect for choices, Button/Input/Label/FieldError for forms,
Sheet for panels, AlertDialog for confirmations, Popover for anchored content,
and PageChrome/PageState for page framing and loading/empty/error states.
Extend these wrappers before adding a new primitive dependency or local clone.
Use PanelResizeHandle for the left edge of a resizable right-hand panel. Its owner
supplies measured width bounds, localized accessible names/value text and collapse
behavior; pass the saved width preference as its value, not a temporary layout
clamp, so Escape can restore that preference. The shared control owns pointer
capture, keyboard resizing and cleanup.

## Dates and forms

Keep civil days as validated `YYYY-MM-DD` strings; do not parse them as UTC
instants or round-trip them through `toISOString()`. The ledger timezone owns
"today", closed-day and transaction boundaries. Callers can pass the ledger's
civil day as `today` for the calendar's label and implicit future limit. With
no supplied `today`, DatePicker uses browser-local today. `allowFuture`
removes the implicit limit. Explicit min and max take precedence. Keep timestamp
conversion in the existing time/domain helpers. These calendar limits guide entry; backend
validation remains authoritative. Preserve empty strings versus null at each
existing boundary, clearability, disabled state, and form errors. Explicit
future contract dates and ignore-until dates must remain reachable. Do not
silently normalize invalid dates or replace an intentionally empty selection
with today.

Read-only quote observation dates and market/reference dates use the same
localized medium date style in English, Simplified Chinese and Traditional
Chinese. Use `formatCivilDate` for civil labels and `formatQuoteAsOf` for quote
evidence: date-only observations never acquire an invented time or shift with
the viewer's timezone. Actual quote instants retain their localized time in the
configured timezone. Keep canonical dates unchanged in DTOs, inputs and queries.

For UTF-8 byte bounds, use Input's `maxBytes` counter/field error and
`utf8ByteLength` to guard submission. HTML `maxLength` counts UTF-16 code units;
it cannot enforce storage byte budgets. Keep backend validation authoritative.

Provide a localized accessible name, associate errors with aria-describedby,
and expose aria-invalid. Labels must target the actual interactive trigger.
Preserve refs and focus restoration when changing an input into a picker.
Account and instrument name errors use FieldError with linked invalid state.
Account ownership errors belong to the shared OwnershipFields group and its
checkboxes. Keep account Save/Continue available for validation with no owner
selected; failed validation focuses the name first or the ownership group.
Correcting the selection clears its error association. Pending submissions
remain disabled, including external account-editor submit buttons.

## Interaction and visual conventions

Reuse Sheet/AlertDialog/Popover focus and Escape behavior, including nested
popovers, finalFocus and pending-mutation close guards. Do not install competing
document Escape listeners or custom modal overlays. Test keyboard opening,
selection, dismissal and return focus for changed interactions.

Use NativeSelect for simple lists, FilterableSelect for searchable lists and
existing ChoiceGrid/SegmentedControl/Tabs for their established patterns.
`ChoiceMenu` is the compact pill chooser for toolbars and composers with a short
option set (assistant model, effort and permission). It is a Base UI menu of
radio items: the trigger name is `<setting>: <selected>`, the selected option has
`aria-checked`, and `tone="warning"` tints a risky state alongside its icon and
text. Forms keep NativeSelect.
Expose selected state semantically (aria-pressed/selected/checked as applicable),
not only with color. Keep loading, empty, unavailable, stale and error distinct;
reuse PageState when it fits and preserve retry actions and accessible status.
For loading/error branches that replace each other during a query retry, keep
`RetryableLoadState` mounted for the entire loading/error episode and unmount it
when content is available. It retains the error action through no-data retries;
`ErrorState` focuses user-activated retry buttons explicitly for WebKit, without
moving focus again on completion if the user has navigated elsewhere.
Use theme tokens (bg-card, text-muted-foreground, border-border, ring-ring),
shared button variants and nearby gap/padding conventions. Check narrow layouts,
long translated labels, light/dark themes and financial-value readability.

Layout and display conventions from the "Ledger" visual direction:

- Typography: the serif `font-display` is for page titles, calendar headings
  and the `MoneyText size="xl"` hero figure only; tables, labels and other
  amounts stay in the sans with tabular figures (`num`). Use sentence case.
- Narrow cards: use `MoneyText wrap` to keep complete formatted amounts visible;
  wrap long values instead of clipping or ellipsizing financial totals. Page
  headings and actions reflow, and account rows stack within narrow containers.
- Card: `CardHeader` is `p-5` and `CardContent` is `px-5 pb-5` with no top
  padding and no responsive variants, so caller `p-*`/`pt-*` overrides always
  apply. Header-less cards add their own `pt-5`. Select cards in tests with
  `[data-slot=card]`.
- Toggle rows of view filters (role, metric, dimension, status) use
  `SegmentedControl`, not rows of default/outline `Button`s.
- Tabs nested inside another tab panel use `<TabsList variant="line">` so the
  inner level reads as an underline row beneath the page-level pill tabs.
- Page chrome: `PageChrome` takes a `leading` slot (for example a back link);
  `PageIntro` places the description and status side by side on `lg` screens.
- Avoid repeating the same fact on one screen: `DateRangeControl
  rangeLabel="hidden"` keeps the range sr-only when From/To pickers show it,
  `TrendChart` hides a single-series legend that only repeats the series name,
  and labels that repeat the page-level selection become `sr-only` rather
  than being removed from the accessible structure.
- The assistant composer groups icon-only voice and send buttons, with the
  microphone immediately before Send. Recording, waiting and cancellation use
  icons; localized names, descriptions and live state remain accessible without
  permanent help text. Voice failures use the shared error toast and remain in
  the microphone's description and title until retry or session replacement.
- `EmptyState size="compact"` is for empty sections inside a card or panel.
- Language and appearance preferences live in the sidebar footer; when the
  sidebar is collapsed, Settings remains the route to them.

## Enforced boundaries and exceptions

ESLint rejects native temporal inputs, raw select/dialog elements, raw dialog
roles, direct Base UI/day-picker imports and direct Calendar imports outside
components/ui. For temporal types and dialog roles, quoted JSX values and
string-literal JSX expressions (single or double quotes) are checked equally.
This is a lightweight boundary, not constant evaluation: templates, computed
expressions, spreads and dynamic aliases require explicit review, including
supplied types, roles and imports.

Shared wrapper internals and test fixtures are excluded. Native checkboxes,
radios and file inputs remain valid (there is no canonical checkbox wrapper).
Calendar month and year use NativeSelect through the Calendar wrapper.
ReturnCalendarTab is a financial data visualization, not a date-entry picker;
chart range presets and day/month navigation also remain appropriate. Specialized
interactive rows, chart buttons and read-only connection text areas may keep
semantic HTML with existing focus and theme styles. Any new exception needs a
narrow documented rationale and focused coverage, not a blanket lint disable.

## Confirmation recovery

Repeat and cash-balance confirmations register their immutable plan identity
and reviewed payload with the owning Sheet before dispatch. While confirmation
is pending or its outcome is uncertain, the Sheet guards Escape, Close and
outside presses, and application navigation and failed background reads preserve the mounted review.
Fields and Back to draft remain disabled; retry uses the same plan and receipt.
Success closes once. A proven backend refusal releases the guard and permits
a fresh preview or draft cancellation. `stale_preview` with `previewToken`
means a proven refusal; `planId` means the in-memory plan is unavailable and
cannot prove whether an earlier confirmation committed. No-field legacy
`stale_preview` responses are treated conservatively as unavailable plans.
Reconciliation session commits additionally return `stale_preview` with
`expiresAt` only after durable receipt lookup proves an expired preview did not
commit. This definite expiry releases the guard for dismissal and fresh review;
`planId` and unscoped stale errors retain the original recovery identity.
Product correction commits likewise check durable receipts before refusing an
expired/invalidated `previewToken` or changed `reviewedStateHash`, before any
write. Reconciliation product reviews release their guard for these named stale
fields, permitting dismissal and a fresh preview. Receipt conflicts remain unknown,
and retries of committed products still return the receipt before checking expiry.

Ordinary Record and Fix submissions also register with the owning Sheet
synchronously before dispatch. The owner retains the immutable reviewed command,
original client mutation ID, Record/Fix family, Fix source Activity, reviewed
resulting values, household and QueryClient session. Pending and unknown outcomes
block edits, new previews, dismissal, application navigation and target
replacement, including the account-action deposit/withdraw toggle. A surviving
Sheet restores this submission after a child form remount. Failed background
reads preserve the owner and review.

| Outcome | In-session behavior |
| --- | --- |
| Pending | Retain identity and review; prevent a second dispatch |
| Unknown | Keep the guard; offer explicit **Retry same submission** |
| Confirmed success | Resolve only the current owner/ID and notify/close once |
| Proven precommit refusal | Release the guard and return to preview/edit |
| Changed household, session or Fix source | Keep recovery; block dispatch and stale completion |

Retry sends the saved request and mutation ID, plus the original Fix source;
it never reconstructs a request from refreshed defaults. Record's audited
business refusals (`invalid_change`, `no_change`, `insufficient_balance`,
`insufficient_quantity`, `managed_position_conflict`) precede its atomic write
and follow durable receipt lookup. Named Record conflicts on reconciliationLink,
financialRevision or expectedRevision also follow that receipt lookup and prove
a precommit refusal; refresh reconciliation evidence before renewed review.
A mutationId/operationId conflict or an unscoped receipt conflict remains unknown. Other errors remain unknown. Fix commits its
inverse/replacement before snapshot maintenance, and same-ID replay reruns that
maintenance. Generic domain errors such as validation, conflict, decimal overflow
and history errors therefore remain unknown for Fix; only `cannot_fix_change`,
which originates in its precommit correction plan, releases its guard. A
mutation-ID conflict is not proof that no prior write exists.

This scope covers History Record/Fix and account-action Record forms (deposit,
withdraw, FX, transfer, buy, sell, dividend and history-started value updates).
Pre-history direct value writes, position import, Undo and other mutation
families keep their existing behavior. The backend request hash, schema and MCP
plan/receipt behavior are unchanged; the frontend binds family and Fix source
separately because they are absent from the ordinary request hash.

Ordinary Record/Fix recovery remains in-session. Reconciliation session,
adjustment and product previews additionally register private immutable SQLite
recovery material, using stable business IDs. The reconciliation adapter can
reload these after restart and inspect succeeded receipts without a body.
An unavailable plan with no proven receipt remains guarded and unknown.
Native window/process close and restart UI acceptance remains a separate gate.

## Financial display and identities

Ordinary money uses the currency's display scale through
`formatAmount(value, currency)` (zero decimals for JPY/KRW, two for the other
supported currencies); use `formatMoney` for currencyless money. Supported
currencies use stable, distinct prefixes across languages: `CN¥`, `JP¥`,
`US$`, `S$`, `HK$`, `NT$`, `A$`, `€`, `£`, `₩`, and `CHF`. Historical ISO
codes outside the supported catalog display their currency code. User-selected
decimal and grouping separators still apply. Never round DTOs, persisted
decimals, inputs, or submitted/retried payloads for presentation.
`formatQuotePrice` preserves unit-price/NAV precision; currencyless
`formatAmount` preserves quantities and FX rates. Charts use canonical strings
for tooltips/tables and numbers only for geometry. Known zero is money, missing
is unavailable, and a known subtotal is never a fabricated full total. Rounded
nonzero sub-cent values carry a direction/size hint without a signed zero;
explicit exact audit/confirmation detail retains the canonical value. Aggregates
keep their existing exact-sum-then-round semantics. Displayed rows may therefore
differ from the displayed total (for example, two exact 0.004
values display as 0.00 each while their 0.008 total displays as 0.01). Explain
this through the shared rounding info popover on holdings and analysis, and
existing amount/help popovers on liquidity and historical overview; never
change stored values, API precision or accounting formulas to force equality.

GUI labels use business instrument/account/source/date information. UUIDs,
observation IDs, internal row keys and protocol/version tokens stay in backend,
MCP and internal control values. Unknown metadata uses localized unavailable
copy. Exact collisions use business metadata or stable session ordinals; never
merge identities or expose UUID suffixes. Historical warning tooltips are
bounded summaries; a keyboard-accessible disclosure retains the full list.

Product ownership in the enriched GUI inventory comes from every ProductContract
state. Ordinary management and mutation consumers use `ordinaryInstrument`;
wealth/history/analytics keep the complete inventory. Failed ownership reads
must not enable ordinary actions, and preselected IDs must be validated before
preview or submission. Backend product guards remain authoritative.

Holdings lists (Portfolio and Account detail) render only through the shared
`HoldingGroupsList`; a static guard in `holdingsSurfaces.guard.test.ts` rejects a
second copy. The backend (`InstrumentHoldingGroups`/`AccountHoldingGroups`)
groups instruments by type and returns per-currency subtotals, so the frontend
filters, orders and formats but never sums or converts. Groups are collapsible
section cards with a count and cost/value/gain subtotals; collapsed state lives
in the session `useHoldingGroupStore` (per scope, never backend data) and resets
at restart. Gain and performance direction always goes through the shared
`ChangeText` (arrow, sign and spoken direction, never color alone). Account
detail drops the contract-valued `cash_like` group (shown by products below).

Holding detail hosts mount the shared `HoldingDetailPanel` only for expanded,
active rows. The row already shows quantity, cost, value and gain, so the panel
starts with `PricePerformancePanel`, then compact metadata and a collapsed note.
Query keys share instrument price history/performance across rows, and
there is no per-row polling, provider refresh or investment-review state write.
The panel shows one large period change with its baseline-to-latest dates, a
single 1W/1M/3M/6M/1Y/All selector, a direction-tinted `TrendChart`
`variant="minimal"`, an info popover for explanations and an unobtrusive data
table. The headline and the chart come from one backend read
(`InstrumentQuotePerformanceSeries`, windows 7/30/90/180/365 days and all
history), so both cover the same interval, including sparse or delayed data.
The chart is daily-only: intraday and realtime quotes are excluded before any
selection, so there is no source filter. A separate `PerformanceReturns` section
(backend `InstrumentQuoteReturns`) lists only the available 7/30/90/180/365-day
returns with their real calculation dates and annualized value where applicable;
windows without enough history are hidden and all-history is a chart period only.
Period changes end at the latest real valid
observation; use the nearest baseline on/before the target, actual civil days,
and explicit dates. Insufficient history shows a dash and a short localized
reason (details in the popover). Performance accepts comparable dated daily
Agent, manual and provider facts independently of the saved source preference.
Source identity and valid date-only/session/timestamp encodings do not change
economic comparability; realtime observations remain excluded. Unknown/adjusted
price bases, mismatched currency/binding and unsafe corporate actions remain
unavailable. Every priced instrument type, including precious metals
(`policy_derived` Yahoo futures timestamps) and crypto, supports the panel;
managed contracts have no unit price and show the contract link instead.
Rows use HoldingDisclosure: canonical ghost icon
Button, Lucide chevrons, horizontal instrument label, localized expand/collapse
names, aria-expanded/controls and independent sibling action menus. Do not inherit alert freshness or
baseline-gap cutoffs, fabricate prices, or infer returns from whole-position
values or income-distributing money-fund NAV without income evidence. Flat
ordinary unit NAV can show 0% NAV change; never infer money-fund status from
flatness. Derived percentages use concise two-decimal presentation; signed
money uses `formatSignedMoney`, including neutral rounded zero and its tiny-value
hint.

NativeSelect and FilterableSelect share the field, popup and option styles.
NativeSelect styles the browser's picker with `appearance: base-select` where
supported. Other engines use their native picker. Both paths retain native
labels, form semantics, keyboard interaction and grouped options.
When the browser reports a native picker open, Escape dismisses that picker
before it can reach the parent Sheet. The next Escape can dismiss the Sheet.
FilterableSelect uses the shared Popover positioner with viewport collision
handling. Its search session starts empty and commits only an explicit option.
Escape, Tab and blur cancel the query. IME composition never confirms an
option or submits the outer form. Preserve disabled, error, selected and
active-option semantics and test reopening while already focused.
Entity selectors with icons reuse FilterableSelect, including its keyboard/IME
contract and portalled collision-aware list. Optional decorative option icons
also appear beside the selected label when closed; text remains the accessible
and searchable name. Empty selection is an explicit option. Provider search
results use the same field, panel and option styles and retain their loading
and error states.

Instrument details preserve the backend aggregate and show every account member,
including a single account and zero quantities, with owner/institution metadata,
quantity, cost, value and unrealized gain. These figures use the existing native
instrument-currency replay; no frontend summation or FX conversion is allowed.
Missing fields remain unavailable independently. A zero quantity is labelled as
closed/zero, rather than hidden or given an invented value. Account links use the
ordinary account destination; Portfolio already links to instrument details.


## Business-page semantic capture

AppShell provides the current view/object/workspace capture boundary. Ordinary
business controls, draft financial values and notes are readable by the internal
assistant without per-page or per-field registration. Passwords, API keys, access
tokens and connection configuration must use SecretField or the shared
SecretRegion boundary; the marker must persist when revealed, readonly or rendered
as text/JSON. Do not rely on input type or readonly to classify a secret, or copy
credential values into public labels/help/error text outside the boundary.

Shared portals publish a nonvisual source marker through useBusinessPortal.
Custom portal publishers need the same ownership integration before their content
can be captured; never broaden capture to arbitrary document.body. Native/shared
controls should expose labels and live ARIA/native state. Shared date controls
publish their business value; charts and virtual lists must supply semantic tables
or truthful mounted/loaded-content limitations. Capture records affordances; the host revalidates freshness and actual operation effect. Include canary-value and reveal-state coverage when
changing credential components, and source/hidden-page ownership coverage when
changing portal wrappers.

Generic desktop assistant operations reuse this capture boundary and the existing
control handlers. Capture may expose opaque `targetRef` and `activate`,
`set_value` or `select_option` affordances; these are not authority. The host
requires a single-use live claim and current Full permission for controls outside audited presentation regions, then rejects stale,
private, disabled, readonly, busy, inert and assistant-occluded targets. Do not
add a per-page operation registry or mark arbitrary callbacks read-only based on
their visual role. Keep meaningful labels, live native/ARIA state and portal
ownership on shared controls. Event dispatch is not financial success; retain
normal validation, confirmation, mutation recovery and authoritative refresh.

Wrap security/access administration in `SecurityOperationRegion`, including
credential generation, reveal triggers outside SecretField, connection destination
changes, permission/configuration saves and credential-bearing backup/restore.
This shared boundary blocks generic operations while preserving public semantic
status. Keep `SecretRegion` for confidential values. Owned portals inherit both
source provenance and operation protection; do not put an external submit control
on an unprotected path to a protected form. Ordinary business forms and display
preferences should not be placed in a security boundary.

AppShell publishes its main navigation area paired to the current business view
and access identity. Only route buttons are presentation controls; task refresh,
footer settings and security controls do not inherit navigation permission.
`data-assistant-effect="presentation"` is an app-owned effect declaration, not a
visual-role heuristic. Keep it on audited local selection/navigation handlers;
never wrap financial submissions, provider refresh, configuration or an arbitrary
form. Shared portals inherit their source effect and security boundary. Changes
to a declared region must preserve this contract and its Read-only regression.


## Instrument editor

The ordinary instrument editor uses a large shared Sheet with an identity summary
and line-style tabs for instrument details, manual price entry and closed dates.
Each tab owns its submit action; switching tabs keeps drafts mounted without
submitting them. Manual-entry repair links select the price tab and retain the
requested date. Agent-sourced instruments do not expose manual price entry;
archived and product-owned instruments retain their existing restrictions.
The closed-date explanation remains visible alongside its date control, including
the distinction between a non-publishing day and missing earlier trading prices.


## Server field feedback

Account metadata editing, InstrumentForm hosts and reservation forms preserve
original Wails errors alongside their localized display messages. The shared
useSubmissionFeedback hook links a known field to the form's error summary,
retaining existing help and local validation descriptions. After pending ends,
it focuses the mounted editable field; unknown, readonly, disabled or hidden
fields use the focusable summary. Hidden/inert forms do not take focus.
Editing the rejected field clears only that submission feedback; unrelated
edits retain it, and each retry can report the same error again. For searchable
selectors, clear feedback only when a different value is committed. Keep save
errors scoped to the editor session that submitted the request. Do not infer
field identity from translated error text or change financial validation.
