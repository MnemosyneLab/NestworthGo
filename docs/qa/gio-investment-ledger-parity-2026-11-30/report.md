# Gio and Wails investment and Ledger parity acceptance — batch three

## Environment and evidence

The native baseline was `716d24cdae384a6d8d816ccfa2458cbb02fa3714` on Apple
Silicon macOS 27.2.1 (26B131), with macOS SDK 27.2, Go 1.27.4 and Wails
3.1.0. The apps ran in English. B3 and the B4 bank fixture used the
Asia/Singapore ledger timezone. The B4 investment fixtures used UTC for
ledger dates and activity times, with Asia/Singapore display preferences.
Representative native captures were 2200 × 1440 Retina pixels in Gio and
2198 × 1502 in Wails, including Wails' native title bar. Wails used
its native WebView in `Nestworth.app` (`com.nestworth.dev`). Gio used
`Nestworth Gio.app` (`com.nestworth.gio`). The launcher verified bundle
identity and signature, the resolved database and settings overrides, and
the expected synthetic household before each launch.

Each write alternative used its own closed source and separate writable
Gio and Wails copies. A WAL-aware, read-only SQLite comparison covered 42
tables, including account balances and cash sleeves, holdings, quote facts,
activities and effects, correction groups, mutation keys and reconciliation.
Comparison matched new identifiers by relationship and effective timestamps
against the selected times. Linux Gio desktop and Linux Chromium were
unavailable in this session.

[Implementation plan](../../../experiments/gio/docs/remaining-parity-implementation-plan.md) ·
[Isolated native QA](../../development/local-workflow.md#isolated-native-development-qa)

## B3 — instrument detail, trades and existing positions

### Holdings, catalog and instrument detail

The `b3-holdings` seed used the **Synthetic first buy** household. The closed
source database SHA-256 was
`daa6cd947887b1870986640f8769ae566181c9f253b6d1df7373972feab05573`.
The test-only exporter created the accounts, instruments and positions through
application commands. The browse, trade and existing-position runs started
from separate copies of that source.

- **Harbor Brokerage** started with two QA-BUY units at USD 44 acquisition
  cost, 1.25 B3-NOQUOTE units, a fully closed archived B3-ARCHIVED position
  and **Synthetic locked product**. **B3 Control Brokerage** held another
  0.5 QA-BUY and three B3-SPARSE units. Both clients showed only the control
  account under the sparse instrument. Back returned to the catalog in both
  apps, and Gio also restored its filtered B3-NOQUOTE holdings visit and focus.
- The native clients showed the unheld QA-EUR in All instruments. Its
  manual quote retained exact unit price EUR 17.12345678 and timestamp
  November 29 at 20:20 SGT. The three B3-SPARSE Agent supplied closes
  were present in the data and performance views at November 22, 26 and
  28, with values USD 10.125, 11.5 and 13.25. The archived zero holding
  remained read-only, and the missing-quote position kept valuation
  unavailable. Scoped facts matched the unchanged source after browsing.
- The managed row opened the existing **Synthetic locked product** contract.
  Its exact native value was USD 123.4567, displayed as USD 123.46. Back
  returned to the initiating row and focus.

### Native historical trade and no-cash registration

Both clients previewed, posted and reopened the following dated entries.
The trade copies started with EUR 100.125 and USD 44.6266 cash in Harbor
Brokerage. The registration used separate pristine copies of that state.

| Entry | Effective time | Exact amount and resulting state |
| --- | --- | --- |
| QA-EUR buy | November 24 at 08:00 SGT, `2026-11-24T00:00:00Z` | Bought 3 units, gross EUR 60.0001, fee EUR 0.0002. EUR cash was 40.1247. |
| QA-EUR sell | November 25 at 09:00 SGT, `2026-11-25T01:00:00Z` | Sold 1.25 units, gross EUR 30.1251, fee EUR 0.0001. EUR cash was 70.2497 and 1.75 units remained. |
| Existing QA-EUR position | November 24 at 08:00 SGT, `2026-11-24T00:00:00Z` | Registered 2.12345678 units at EUR 1.12345678 per unit. The activity had one position effect, and EUR and USD cash stayed at their opening amounts. |

Both native trade paths settled explicitly in the EUR cash sleeve. The USD
sleeve did not fund the EUR trades. Currency conversion through the existing
separate Ledger command was exercised in B4. Reopened
SQLite readbacks matched across clients for financial facts, with USD cash
still 44.6266 and the control brokerage unchanged. Each client's post-quit
and reopen readbacks matched. The paired application gain read after reopen
reported EUR 35.0002 total basis, EUR 20.0001 average basis and EUR 5.1249
realized gain for the trade run. The registration's gain view reported EUR
2.3856 total basis and EUR 1.1235 average basis, with the original eight-place
quantity and unit cost retained in the effect.

Ten affected Gio frame cases, seven shared application cases and 66 jsdom
tests across Wails Instrument Detail, Instrument Management and Holdings
passed. A four-subcase paired adapter probe used the exact native seed and
verified reopened trade and registration evidence.

### Precious-metal price and conversion evidence

The `b3-metals` fixture used **Synthetic B3 metals**, with USD base,
Asia/Singapore ledger time, and USD 1,000.125 cash in **B3 Metal Holdings**.
A temporary exporter set up the three instruments, supplied deterministic
provider prices through the application refresh path, and registered the
three existing holdings through the guarded Ledger command. Each native
client received a separate copy from the closed source. The saved prices
and FX are synthetic observations. The native comparison read those
observations locally.

| Instrument | Holding and converted quote | Conversion inputs |
| --- | --- | --- |
| B3 Gold Gram EUR | 2.5 g, EUR 125 per gram | USD 3,110.34768 per troy ounce on November 30, 2026 at 06:00 SGT. Manual FX 1 USD = 1.25 EUR at 08:00 SGT. |
| B3 Silver Ounce USD | 3.25 troy oz, USD 31.1034768 per troy ounce | USD 31.1034768 per troy ounce on November 30, 2026 at 07:00 SGT. Identity rate 1 USD = 1 USD, with no FX observation time. |
| B3 Silver Missing TWD | 4.5 g, current quote and valuation unavailable | Manual USD/TWD FX policy with no saved rate. The deterministic provider supplied the USD silver price and the conversion refresh returned unavailable. |

On `716d24cd`, Wails exposed the first two observations and conversion
inputs under **All instruments → Conversion details**. Gio showed the
converted quote, unit and as-of time in the catalog and **Instrument →
Data**. Its existing **Market FX** line showed the current exchange rate
for valuation, and its latest quote omitted the raw metal price and raw
observation time. The closed source database SHA-256 was
`ce96a3f65b3b50c02577fd3342daa5910b5528d53d14e64914a59a05bc9a7dab`.
The paired baseline scoped readbacks both matched the source digest
`ca7bf0bb435489f9556fa882a32fa0ef9cc93bac6957d7e1f9a8dec2a8d2b3ad`.

The failing-first preview regression used the normal Gio preview read and
rendered frame and the Wails instrument service adapter, with independent
database copies and deterministic providers. Both quoted scenarios returned
the expected price, currency and unit. Wails returned the raw quote and FX
evidence and the Gio frame lacked **Conversion details**. Both clients
reported the TWD preview as unavailable. The preview regression used
November 30 at 06:00 SGT as the raw observation time for both quoted cases.

The Gio catalog preview now retains the application's conversion evidence
and uses one renderer for the live preview and the saved latest quote in
**Instrument → Data**. The renderer reads the conversion evidence through
the repository JSON codec and uses existing number, unit and timestamp
formatters. It displays the original USD price per troy ounce, the FX rate,
and source times where present. The saved conversion's rate is labeled
under **Conversion details** separately from the current **Market FX**
line. Pricing, valuation and persistence continue to use their existing
application commands.

All three variants passed the candidate regression. The adjacent catalog
checks for configured quote-source semantics, provider selection and
unheld/archived visibility also passed, along with the Gio localization
suite. These checks exercised the Gio frame and Wails adapter on the
macOS host.

```sh
go -C experiments/gio test -mod=readonly -count=1 -v ./internal/desktop \
  -run '^TestPortfolio(CatalogMetalPreviewMatchesWailsConversionEvidence|CatalogQuoteEvidenceMatchesConfiguredSourceSemantics|CatalogCreateFromProviderPopulatesAndPreservesIdentity|CatalogShowsUnheldInstrumentsAndArchivesWithConfirmation)$'
go -C experiments/gio test -mod=readonly -count=1 ./internal/i18n
```

A native retest at `91b5b724` used fresh copies. Both converted prices and
their evidence were visible in Gio **Instrument → Data** and the Wails
catalog. TWD still showed no current price in either client. Both scoped
SQLite reads matched the closed source. A further native reopen at
`cc041533` preserved the gold price, source price, exchange rate and both
observation times, with identical scoped readbacks.

## B4 — Ledger correction, reversal and refusals

### Fully closed archived holdings

The `b4-archive` source held a final sale of 15.5 PRSELL units for EUR 155
in **Sample Sell Desk** at `2026-11-29T01:00:00Z`. The holding was fully
closed and archived. The closed database SHA-256 was
`19068e19f5a4f3a5cc139df82499b294ddf35095b684c533d22d84ec1b18cd91`.

Both native clients previewed and posted an amount-only correction to EUR
156.25 on the baseline and again on `91b5b724` with fresh copies. The
result was EUR 1046.1667 cash with the archived quantity still zero. Each
copy added one group, one inverse, one replacement and one replacement
mutation receipt. The inverse retained the original effects with directions
reversed. Original, inverse and replacement retained the exact effective
instant and ledger day. Each reopened copy matched its post-quit readback.

On a separate baseline copy, Wails natively previewed and accepted a
replacement with 15.25 units, leaving 0.25 PRSELL inside the archived
holding and outside default valuation. Gio's guarded amendment adapter
rejected that edit. The baseline Wails service also accepted a scope change
that replaced the sale with a contribution to another account. Both scope
and quantity assertions failed before the fix.

The shared guard in `a911c82a` keeps the original trade side, settlement
account, holding, instrument, currency and exact quantity. Gross, fee and
note remain amendable. Preview and confirmation use the guard, and the
positive retry control retains a single correction. On `91b5b724`, native
Wails rejected the 15.25-unit preview. Gio and Wails refusal readbacks both
matched the source. `cc041533` adds a localized explanation of what the
user can change, backed by a specific error code.

On final `cc041533` with pristine copies, Wails explained that the holding
is closed and archived and displayed the trade fields that must be retained.
Gio displayed its archived-trade restriction with the original 15.5 quantity.
The 15.25 draft in Wails could not reach confirmation, and both scoped
readbacks matched the closed source after cancelling and quitting.

### Reconciliation-linked originals and follow-up

The baseline Wails service accepted an ordinary Fix and Undo of an already
linked original when the request omitted a new link envelope. Gio's expense
workflow refused the linked original. The red service regression also used a
transfer linked through its destination account, where looking only at the
first activity effect would miss the link. Preview Fix, confirm Fix and Undo
all failed the regression before `91b5b724` and passed afterward.

The shared rule now resolves a linked original across the household and
rejects ordinary Fix and Undo at their mutation boundaries. Committed
mutation receipt replay retains priority. Wails directs users to record a
follow-up in account reconciliation, with localized messages in all four
supported languages. The paired tests preserve the original and its link,
confirm a new linked correction in the owning reconciliation, and retry it
with one logical result.

On the native candidate `91b5b724`, Wails showed the localized direction
for both ordinary Fix and Undo. Gio's Ledger action menu omitted both
entries. Neither altered the original or its reconciliation link. Both
clients then recorded the USD 0.7655 expense through the original
checkpoint at `2026-11-27T02:00:00Z` (November 27 at 10:00 SGT). On reopen,
the account balance was USD 81.0866 and the original and follow-up produced
two links, with one new activity and its matching receipt. Both displayed
the exact journal entry and returned to the originating view with Back.
Their per-client scoped facts matched between quit and reopen.

### Ordinary reversal, paging and further alternatives

Both native clients reversed the separate USD 4.5678 ordinary expense in
fresh copies. The inverse was USD +4.5678 and the account ended at USD
86.4199. The reversal used each client's captured current time. Each
post-quit database had one inverse and no replacement or correction group.

Both reopened clients displayed the inverse Ledger entry and the account
balance. The readbacks matched each copy's post-quit readback.

The `b4-page-cancel` source added 51 newer control contributions. Both clients
filtered to **Sample Buy Desk**, loaded the second page and opened the original
8.25-unit PRBUY buy. They previewed EUR 83 gross, cancelled, and returned to
the original filter, loaded page, and row-action focus. Gio reported 53 loaded
records. Both scoped copies matched their source after cancellation. The
closed source SHA-256 was
`2bb465459a6da5e6e5c9a47ca4be6e8163a2183cfd090bb04ddfc05dbb0f5800`.

On separate pristine native copies, both clients replaced the same original
buy with two PRSELL units for EUR 20 in **Sample Sell Desk**. The replacement
and inverse kept `2026-11-27T02:00:00Z`. Reopening preserved EUR 1000 and zero
PRBUY in **Sample Buy Desk**, and EUR 869.9167 and 17.5 PRSELL in the destination.
On another pair, both clients replaced the USD dividend with the conversion
and exact fee in the table below. The reopened original and FX replacement
retained `2026-11-28T04:00:00Z`, the rate, both signed cash effects and the
USD 0.1234 fee. Both cases had one correction group and matching post-quit and
reopen readbacks per client.

Both native clients refused a PRDEP buy correction from 10 to 6 units when a
later 7-unit sale depended on the original. They separately refused lowering
PRSELL gross to EUR 89 when a later EUR 889 withdrawal depended on the sale
proceeds. Gio directed attention to original and later balances. Wails
reported that the change could not be fixed. Neither case could reach
confirmation, and both paired scoped readbacks matched their respective
closed sources.

Additional tests exercised paired Gio and Wails financial adapters against
independent SQLite copies. Each eligible replacement added exactly one
inverse and replacement, kept the original instant and ledger day, and
returned the same receipt on retry across reopen. Preview did not post new
activity.

| Paired adapter case | Reopened result |
| --- | --- |
| Change a buy's account and instrument | The replacement bought two PRSELL for EUR 20 in **Sample Sell Desk**. **Sample Buy Desk** returned to EUR 1000 with zero PRBUY. After replay, **Sample Sell Desk** had EUR 869.9167 and 17.5 PRSELL. |
| Replace a USD dividend with a currency conversion | The replacement sold USD 12.3456 and bought EUR 10.125, with a USD 0.1234 fee. Cash ended at USD 17.531 and EUR 910.125 with 10 PRDIV units. The exact stored rate was `0.820130248834`. |
| Repeat an accepted ordinary reversal | Gio returned the existing guarded receipt after reopen, and Wails returned `already_undone` on a repeat Undo. Both retained one inverse. |
| Reject an unsupported historical replacement | Gio's guarded review and Wails preview and confirmation rejected a position-import replacement with `invalid_change`. Both databases matched the source byte for byte after closing. |

The focused archive run passed 15 Gio frame and History cases and 14 shared
application and Wails History cases. Coverage included later replay
conditions, insufficient cash or quantity, exact timestamps, receipt replay,
filter paging and archived scope. Four focused shared cases passed for
linked, ordinary replacement and ordinary reversal invariants. Wails error
wire and agent-capability suites passed, along with 47 locale and error
mapping jsdom tests.

## Final candidate checks

Both signed native builds came from the clean final code head
`cc041533098a1571cffb55ccb0e647759c107ac8`, also used for the final archive
refusal, metal evidence reopen, pagination, scope, FX and replay refusal
checks. The intervening signed candidate `91b5b724` covered the first native
metal and archive retests, linked follow-up and ordinary reversal posting.

- Full shared Go packages passed for application, SQLite, Wails History,
  Wails Reconciliation, Wails error handling and agent capability.
- Focused Gio portfolio, trade, History and reconciliation desktop tests
  passed. The full Gio History and localization packages also passed.
- The Wails production frontend and native target built successfully. The
  frontend suite passed 2,308 tests in 206 files. ESLint, the locale gate,
  TypeScript checking in the production build and `git diff --check` passed.

This report covers native macOS Desktop and the specified service/frame and
jsdom checks. The deterministic live metal preview used a provider stand-in
in the paired test; stock native builds verified the saved evidence on disk.
