# Gio and Wails Stage 6 specialist acceptance — D4

## Scope and builds

The [implementation plan](../../../experiments/gio/docs/remaining-parity-implementation-plan.md#d4--separate-platform-and-stage-7-follow-up)
and [Stage 6 exit gates](../../../experiments/gio/docs/roadmap.md#stage-6-exit-gates)
guided the native input, Linux Wayland and paired scale checks. VoiceOver
was skipped at the user's request. Startup timings cover a normal isolated
launch. Startup locks and crash recovery retain their separate follow-up,
and Stage 7 remains paused.

The clean baseline was `f4c393e16b0a95da4905468f69449aa54b30391e`.
Local builds ran on macOS 27.2.1 (26B131), Apple M3 Pro arm64, 12 CPU
cores, 18 GB memory, macOS 27.2 SDK, Go 1.27.4 and Wails 3.1.0.
The Gio build recorded the clean revision in its binary. Wails built the
production frontend and the native Go executable with the standard
`darwin:build` task and the established development bundle plist.
The launcher verified each signed bundle by absolute path
(`com.nestworth.gio` and `com.nestworth.dev`), settings path, database
path and synthetic household before opening it.

## macOS input and financial readback

The manual quote case used independent copies from the closed
`Synthetic C4 price` seed (database SHA-256
`6c4cd0e4d260c5992fa038448e4f8109f1bfb59df0a0ab9d56d8698869345b8c`),
with Simplified Chinese UI and Asia/Singapore ledger time. The seed had
two manual-only instruments, no quotes and no recorded activities.

In Gio, Data Maintenance → Quotes & FX → C4TARGET More actions →
Set price exposed the USD field. Individual native key events for `n i h a o`
showed underlined `ni'hao`. Escape cleared the preedit with the amount
field still focused. The next Escape dismissed the price panel and
focused Set price. Return reopened it. In a separate composition,
Space committed `你好`. A discarded draft left the scoped 42-table
digest identical to the source.

The native Wails path opened the C4TARGET editor and its Set price tab.
Two dismissals reproducibly sent focus to the entire instruments panel.
The failing regression modelled WebKit's pointer activation without
moving DOM focus to the button. Commit `822f844d` passes the actual row
trigger to the existing Sheet focus API. The source element must remain
connected and belong to the current navigation request. Independent
regressions cover the Market Data and Investment Assets callers.

Each native app saved one C4TARGET observation via the normal form on
November 25, 2026 at ledger midnight. The scoped audit before restart
found exactly one new quote in each copy. No C4CONTROL quote or activity
was added.

| Business target | Value | Source and persisted timestamp |
| --- | --- | --- |
| C4TARGET | USD 12.34567891 | Manual, `2026-11-24T16:00:00.000Z` |

After normal quit and reopen, both 900 × 600 clients displayed
USD 12.34567891 for C4TARGET. The 42-table readbacks before and after
reopen were byte-identical per client. In Wails candidate `822f844d`,
Escape focused **Edit C4TARGET** and Return reopened that exact editor.
A final cancel preserved the one observation.

A second pair used `Synthetic C1–C3 complete-usd` (source database
SHA-256 `d61c72dc280c4d2bb7cbf419299e23b185ffaed27c982939613ee3091b447106`).
In compact Simplified Chinese windows, both followed Asset Changes →
Change Drivers → Price Change (USD +193.84) → Return Analysis →
Contribution. The scope remained November 1–29, portfolio base USD with
cash included. Gio’s contribution search accepted marked `ni'hao`,
cleared it on Escape without leaving the field, then committed `你好`
with Space on the second composition. Wails' current native automation
path produced raw `nihao ` in the amount, contribution search and
instrument catalog search. The system input menu could not be reached
to repeat with another installed source. Wails candidate selection and
the marked-text cancellation behavior therefore remain unverified.
This observation does not identify an application defect.

Both clients then filtered the detail list by AAPL. Gio used an ASCII
paste at that step and Wails used individual letter keys. Each opened the
AAPL USD +194.00 contribution detail and its filtered Ledger visit.
Back restored the search and focus on the detail row. Return reopened it.
After restart both Ledger pages still showed the November 12 USD 12.50
cash dividend from AAPL to US Brokerage. Its stored effective instant
was `2026-11-12T00:00:00.000Z`. All 18 activities and the 42-table
scoped digest matched the source for both clients.

Original native captures and accessibility observations are in the
interactive run output. The default quote windows were 1100 × 720
logical pixels. The compact reruns were 900 × 600 at 2× Retina scale.

## Linux Wayland

Gio and production-tagged Wails ran from `f4c393e1` on Debian 13.8
aarch64 (Go 1.27.4, GTK 4.18.6, WebKitGTK 2.54.3, Mesa 25.0.7). The
Wails frontend built from the identical application tree at `dd676b5f`.
Sway 1.10.1 used a scale-1 headless Wayland output and pixman with
Xwayland disabled. Both app
windows mapped as Wayland `xdg_shell` surfaces. Ordinary Docker policy
blocked Wails' WebKit sandbox child process. The paired run used a
disposable local OrbStack machine with working unprivileged namespaces
and the WebKit sandbox enabled. Gio ran in a separate local Docker
worker.

Independent `Synthetic C4 price` copies began at USD 125.25 known
subtotal and two gaps. At 900 × 600 each cancelled the targeted manual
price with no 42-table differences. After confirming reapplied inputs,
each saved the same exact C4TARGET observation and ledger date as on
macOS. Tab, Shift+Tab and keyboard activation used the native Wayland
virtual keyboard. Quit and normal reopen at 1280 × 800 showed USD 149.94
known subtotal and the one remaining C4CONTROL gap. Each per-app quote
receipt and 42-table comparison matched before and after reopen.
Only `instrument_quotes` gained one record in each copy. One separate
synthetic sample was excluded when the keyboard harness omitted a digit.
A fresh copy and the standard-layout virtual keyboard verified the
entire value before the passing save.

A second pair used `Synthetic first buy` in 900 × 600 dark Simplified
Chinese windows. Both showed USD 307.83 known Overview subtotal, 23
Data Health findings and USD 263.21 known investment subtotal. In Add
Instrument, Escape dismissed Type first and the parent drawer second.
Return reopened Add. The 42-table readbacks matched the source. The
closed database SHA-256 was
`daa6cd947887b1870986640f8769ae566181c9f253b6d1df7373972feab05573`.

One initial compact Wails session clipped the manual-price sheet after
focus, leaving only a narrow strip visible at the right edge. The capture
and repeated observations in that session recorded the symptom. Four
fresh compact stock runs and a compact resize passed, as did the wide
price and adjacent account sheets. The three blur-only controls also
passed. The evidence supports an intermittent observation and leaves the
owning cause open. The shared Sheet code stayed at baseline.

Original captures and readbacks are retained in the isolated run directory
`/tmp/nestworth-d4-wayland.7lp4mA/run`. The retained records include
`wails-orb-form-ready.png` and `wails-orb-form-still.png` for the
initial clip, plus `gio-reopen-readback.txt` and
`wails-reopen-readback.txt` for the successful pair. This run covers the
named compositor, software renderer and sizes. Hardware acceleration,
other compositors and Linux IME were outside the sample.

## Scale and performance

### Ledger paging and Go measurements

The stock-client input came from the Stage 6 SQLite test-fixture helpers.
The 101- and 2,001-row fixtures each used one test household, owner and
USD bank account. Each began with the normal USD 100 opening contribution
and then posted 100 or 2,000 additional exact USD 0.1234 contributions using
the real history write contract. Source files were checkpointed and closed
before copying. The data files were 1,695,744 and 8,650,752 bytes. The large
fixture covered November 5 through November 24, with UTC History Origin
`2026-11-05T00:00:00Z`.

The Gio Ledger model and Wails history adapter traversed independent copies
using 50-row keyset pages. Each presented 101 rows over three pages and
2,001 rows over 41 pages, with the same IDs, ordering, dates, notes, effects
and cursor boundaries. No duplicate or omitted IDs occurred. After closing
and reopening, both read the oldest numbered receipt and exact USD 112.34
and USD 346.8 account balances. All 42 scoped authoritative tables matched
the source in the four Go probe copies.

| Go path measured | Fixture rows | Gio median | Wails median | Gio allocated bytes | Wails allocated bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| First 50 on same handle | 101 | 1.210 ms | 1.282 ms | 272,152 | 283,192 |
| SQLite reopen, first 50, and close | 101 | 22.701 ms | 22.823 ms | 2,778,024 | 2,787,720 |
| First 50 on same handle | 2,001 | 2.434 ms | 2.943 ms | 270,120 | 282,936 |
| SQLite reopen, first 50, and close | 2,001 | 72.946 ms | 72.854 ms | 3,331,416 | 3,345,152 |

Each cell is the median of three interleaved local samples on Apple M3 Pro,
18 GB, macOS 27.2.1 arm64, Go 1.27.4. Same-handle runs made fresh requests in
one process. Reopen sampled warm operating-system caches. Go allocations
were process-wide TotalAlloc deltas. These calls measure the Go path.
GUI rendering, OS cold boot and tail latency were outside the sample. Wails also calculates repeat
eligibility through its normal adapter. The samples support only the
measured Ledger path and observed scale.

The maintained `TestAnalysisPerformanceBudgets` also passed. Its timed pure
compute on 200 mixed-currency accounts over 731 days completed in 787.44 ms
under the 5-second bound, with the exact results of all 146,200
component-days checked. Run the maintained gate with
`go test -mod=readonly -count=1 -v ./internal/application -run '^TestAnalysisPerformanceBudgets$'`. The test excluded input construction, SQLite and
both desktop shells.

### Native macOS spot sample

Signed Gio and Wails baselines ran sequentially on separate, identically
seeded 2,001-row copies in English light appearance. Overview showed
USD 346.80. Ledger loaded 50 then 100 records. Each opened the 100th
record, receipt 1901 at November 24 09:01 UTC, exact USD 0.1234.
Escape restored the scrolled source detail button with all 100 rows loaded.
After normal quit and reopen, both showed USD 346.80 and the newest
November 24 receipt, 2000, at the head. The reopened stored balance
was exactly USD 346.8 and all 42 checked authoritative tables still matched
the source with one scoped digest on both copies,
`440dcc68e4be0af8db99f40bdc9ccdf3e77f2fd9b3ee977c05a73dee9be161e4`.
Original native screenshots were emitted in the CUA tool output.

| Native observation | Gio first / reopened | Wails first / reopened |
| --- | ---: | ---: |
| Launch Services request to first onscreen app window | 440.5 / 425.0 ms | 768.2 / 1,442.1 ms |
| Main-process RSS near first window | 267,056 / 264,096 KiB | 160,192 / 149,440 KiB |
| Main-process RSS 5 seconds after first window | 218,416 / 310,288 KiB | 158,384 / 151,232 KiB |
| CUA action and observed first loaded Ledger page | 533 / 438 ms | 1,009 / 871 ms |

The native process observer sampled every 20 ms using the first
layer-zero app window. First window and valuation readiness are distinct
milestones. Navigation was timed through the automation action and
accessibility observation, which includes tool overhead. The first Gio navigation started while its Overview was still loading
and briefly overlapped a second local app process. The first Load
more observation was 437 ms in Gio and 757 ms in Wails. The Escape and
source-focus observation was 427 ms in Gio and 857 ms in Wails. All
figures are single observations per run state, with OS caches and other
host work present. Main-process RSS excludes any separate WebKit
renderer and GPU processes. Cold boot, tail latency and whole-app memory remain unmeasured.

## Verification and delivery

Candidate `822f844d8a08f15970888994b4470ed5381d6fb0` passed the
signed local Wails build, full local Wails frontend suite (2,322 cases
across 206 files), TypeScript, ESLint, 19 locale checks and
`git diff --check`. The focused native-support check on the baseline
passed 9 Gio accessibility frame tests, 6 Gio desktop tests and 205
Wails jsdom assertions. The native keyboard and IME observations above
came from the bundled apps.

Exact-head CI for the code candidate passed all three checks. The main
job also passed all 45 instrument-editor tests. The main workflow took
7m 24s, with 3m 11s in queue and 4m 12s in the job. Compared with the
baseline report head's 9m 51s, it reused the Wails CLI cache and reduced
binding generation from 1m 42s to 21s. The Gio workflow took 8m 01s
versus 11m 25s on baseline. Its Darwin job waited 7m 29s and ran 31s.
[Main macOS check](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46360043814/job/141653449590) ·
[Gio Linux tests](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46360043836/job/141653995149) ·
[Gio Darwin build and titlebar](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46360043836/job/141653995460)

The pushed baseline `f4c393e1` also passed those checks in a healthy
runner. The two built-in AI assertions and the SQLite case affected by
the previous disk-exhausted check passed in the baseline rerun.
[Baseline macOS](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46359110611/job/141649971840) ·
[Baseline Gio checks](https://github.com/MnemosyneLab/NestworthGo/actions/runs/46359110656)

| Case | Disposition |
| --- | --- |
| macOS compact source focus and exact reopened accounting | Pass in both signed clients. Wails editor fix verified. |
| Native Pinyin preedit, cancellation and candidate commit | Pass in Gio. Wails candidate delivery unverified in this input setup. |
| Linux Wayland target quote, cancellation, keyboard and reopen | Pass in both bundled clients on the tested Sway session. |
| Initial Wails compact sheet clipping | Intermittent observation, cause unconfirmed. Subsequent stock reruns passed. |
| Paired 2,001-row native Ledger and full Go traversal | Pass on the named fixture, including exact reopened balances and immutable recorded rows. |
| VoiceOver | Skipped at the user's request. |
