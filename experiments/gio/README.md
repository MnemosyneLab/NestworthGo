# Gio desktop preview

The Gio opt-in development preview opens its own isolated Nestworth ledger.
An empty profile opens household setup (including restore from an existing
backup); new households create History atomically. **Overview**, **Accounts**,
**Available funds**, **Investment assets**, **Tasks & checks**, **Ledger
activity**, analysis, and data maintenance use the shared Go application
services. Settings exposes the supported local desktop integrations described
below. See the [migration roadmap](docs/roadmap.md), [parity checklist](docs/parity.md)
and [Stage 7 acceptance](docs/stage7-parity-acceptance.md) for the current
PR #313 candidate, SHA-specific cloud suite and packaged launch evidence,
and the [native Mac follow-up](docs/stage7-parity-acceptance.md#native-follow-up-on-pr-313-2026-11-30).
Development bundle compilation, automated regression, native interactive
acceptance and formal cutover remain separate gates.

Wails remains the shipping desktop. This preview is not an official release,
a migration of real household data, or a replacement of the release app.

## Checking an interrupted transfer

After reopening the same profile, a receipt notice can link to
the recorded transfer or in-account conversion. If the outcome is
unconfirmed or the current ledger has no receipt, check **Ledger activity**
before recording again. **Dismiss receipt** closes the notice. The preview
only queries the ledger during this restart check.
[Profile and receipt behavior](docs/foundation.md#transfer-and-conversion-receipts-after-restart)

## Settings and sidebar

Open **Settings → Appearance** to edit appearance, color theme, language,
timezone, date and time formats, and decimal and grouping separators. The
form shows the household base currency and the resolved display timezone.
If the timezone differs from the one used to start ledger history, the form
shows both. Ledger activity keeps its recorded civil dates.

**Market data** sets the FX refresh provider and quote cache duration. Save,
replace, or remove a CoinGecko key in its own card. The stored key stays in the
local database. **AI / MCP** configures built-in AI models, provider credentials,
usage and the independent local MCP server. Keys are never read back as
plaintext; configure and enable only explicitly. The assistant opens from the
workspace toolbar, with separate request access mode and local conversation
history. As in the current Wails host, the AI runtime binds to an existing
household at process startup; after first creating a household, reopen the
same isolated profile before configuring AI. **Mobile access** uses the shared mobile server and embedded mobile
assets for pairing and token revocation. Saving access settings or enabling a
runtime is separate from a general preference draft.

**Data** creates a verified local backup, exports JSON, inspects and explicitly
confirms a selected backup, and rebuilds derived history and balances. Restore
quiesces the active runtime and requires reopening the same isolated profile.
Continuous backup and optional history retention use the shared separate local
configuration and explicit review. For development QA leave real cloud
accounts disconnected; use the controlled local fixtures described in
[Stage 7 acceptance](docs/stage7-parity-acceptance.md).
**Diagnostics** sets the application file log level and shows the log path in the
active Gio profile. **About** shows the version, build, license, and preview
app identity.

**Save changes** applies the shared draft across tabs. **Discard changes**
returns to saved preferences. **Restore all preference defaults** asks for
confirmation and preserves the ledger and provider key. Reopen the same
verified run directory to see saved preferences. A new fixture uses system
appearance, system language, the Indigo color theme, a 12-hour quote cache,
and file logging off.

The preview remembers the last window size in the active profile. Resize the
window and reopen that profile to restore the same dimensions.

The sidebar footer applies its choices immediately. Its language menu offers
English, Simplified Chinese, Traditional Chinese and Japanese. Its appearance
button cycles through system, light and dark. Both are available when the
sidebar is collapsed. Use Settings to return the language to **System** or
to choose an Indigo, Lavender, Mint, Sky or Peach accent.

## Module layout

| Location | Responsibility |
| --- | --- |
| [main.go](main.go) and the two preview launchers | Build and launch the desktop executable, load bundle assets, and manage the isolated database lifetime. |
| [internal/desktop](internal/desktop) | Gio window, shell, page layouts, asynchronous preference updates and frame-level interaction tests. |
| [internal/ui](internal/ui) | Shared editors, selects, date and time pickers, buttons, overlays, tooltips and visual tokens. |
| [internal/ui/lucide](internal/ui/lucide) | Lucide icons, the set the Wails frontend uses, drawn as round-capped strokes from generated path tables. |
| [internal/snapshot](internal/snapshot) | Renders recorded Gio operations to PNG through the headless GPU backend. Tests and tooling only. |
| [internal/preferences](internal/preferences) | Reads and writes General preferences through the shared settings store and resolves system appearance, language and timezone. |
| [internal/history](internal/history) | Activity list reads, pagination and retry state. This model can be tested without a Gio window. |
| [internal/i18n](internal/i18n) | Typed message keys, language selection, translations and catalog checks. |
| [internal/pilot](internal/pilot) | Synthetic household preparation, file and marker verification, and safe database opening. |
| [docs](docs) | [Migration stages and acceptance](docs/roadmap.md) and [interaction and control design](docs/foundation.md). |

Keep page-specific query state beside its feature model and Gio widget state
in the desktop view. Shared financial rules and storage remain in the parent
module. Run `go test -mod=readonly ./...` from this module for changes here.
The dedicated [Gio unit tests workflow](../../.github/workflows/gio-unit-tests.yml)
runs the entire module on GitHub-hosted `ubuntu-latest` for each origin branch
push (including main and internal PR heads) and manual dispatch. It requires
the default Linux native build dependencies, but no desktop session or virtual
display; opt-in visual snapshots and fixture exports remain manual.

### Adding UI text

Add a typed message key in `internal/i18n` and a value in each English,
Simplified Chinese, Traditional Chinese and Japanese catalog. Use the
[Wails translations](../../frontend/src/i18n/locales) for existing workflows.
Resolve copy through the active language for visible text, tooltips, errors and
accessible labels. Display user-entered names, notes and canonical data values
directly. The dedicated CI suite includes these translation checks. To run just those
checks from the repository root:

```sh
go -C experiments/gio test -mod=readonly -count=1 ./internal/i18n
```

## Standalone chart gallery

Run the dense synthetic Sankey fixture in the native chart gallery:

```sh
go -C experiments/gio run -mod=readonly ./tools/chartgallery \
  -chart sankey -variant 4 -size 1100x900
```

Resize to about 710dp and 390dp to see the medium diagram and the compact
list. **Data rows** exposes all nodes and links, including the smallest flows.

## Visual snapshots

`TestVisualSnapshots` renders the shell and a control-state gallery to PNG
files for review. It needs a GPU backend (Metal on macOS, EGL or Vulkan on
Linux) but no window server or screen-recording permission. It asserts
nothing and is skipped unless an absolute output directory is set:

```sh
NESTWORTH_GIO_SNAPSHOT_DIR=/tmp/gio-shots go -C experiments/gio test \
  -mod=readonly -count=1 -run TestVisualSnapshots ./internal/desktop
```

The output covers Settings and a test-only form, picker and chart fixtures.
The control-state gallery shows buttons, text fields, surfaces, design
tokens, shadow levels, the type scale, the confirmation dialog and Lucide
icons. The responsive captures include Overview, Settings and the test form.
Images use 2x density. Keep a copy before changing a control and compare the same
file names afterwards. Review them separately from native macOS checks:
headless frames do not exercise the window system, input methods or VoiceOver.

## Integrated macOS main-window titlebar

The main ledger shell on macOS retains the real AppKit close, minimize and
zoom/full-screen controls and the underlying `Nestworth Gio` window title.
`desktop/window.go` receives the public Gio `AppKitViewEvent`; the Darwin-only
adapter in `desktop/titlebar_darwin.{go,m}` changes the window's full-size-content,
title visibility, transparent titlebar and appearance on AppKit's main queue.
Gio v0.10.3 reports `Config.Decorated=false` whenever
`FullSizeContentView` is set; leaving Gio's decoration request enabled creates
its unwanted client-side material titlebar and offsets the app frame. After
the native attachment preflight and the first ledger frame, the adapter uses
the public `Window.Option(app.Decorated(false))` to relinquish that fallback,
then immediately restores all **three native AppKit buttons** through
`Window.Run` on the native event thread. The option alone would hide them.
The adapter does not replace the delegate or swizzle Gio classes; it reconciles
native style/buttons after Gio config, remounts, resize/screen changes and
full-screen transitions. The existing accessibility bridge is independent.

The handshake is accepted only when the actual AppKit backing view size
equals Gio's full FrameEvent size (no client-side decoration offset), full-size
content is present, and all three standard buttons are visible in the normal
window. A transient mismatch disables native drag regions; a persistent
mismatch or unavailable controls rolls back to `Decorated(true)` and the
ordinary native titlebar. The first integrated frame preserves the previous
content size rather than adding the native titlebar height. Startup-blocked windows, onboarding
(before the ledger shell) and other platforms retain ordinary decorations.

The adapter reports native button extent and safe-area insets in AppKit points.
`desktop/titlebar.go` converts these to the current Gio pixel metric. The
sidebar and page backgrounds continue to the top using the current palette.
The toggle sits after the native buttons. Back and Forward sit at the right
edge of the expanded sidebar. When the sidebar collapses, the buttons move into
the page toolbar and the whole titlebar uses the page background. The toolbar
keeps its absolute popup anchors and focus. In full screen the
layout drops the traffic-light reservation when AppKit hides them, retaining
the reported safe area. Only explicit blank rectangles of the rendered
toolbar accept native window drag; they are disabled while a Gio sheet/menu
is open or when the native frame geometry is stale. Double click respects
the system titlebar preference (Zoom, Minimize, None and, for Fill, public
screen/frame APIs with a restore frame). Native double-click behavior,
especially macOS window tiling/Fill, must still be checked on the target
macOS version.

### Reproduce application-layer evidence (Linux or macOS headless)

These tests seed an isolated synthetic **Harbor Sample Household**, never the
default profile. Ordinary tests verify control geometry, click routing,
Recent menu dismissal/focus, theme switching, sidebar state, scale and safe
area. The opt-in GPU snapshots sample actual rendered colors and save PNGs
for Indigo, Lavender, Mint, Sky and Peach, light/dark, expanded/collapsed,
plus a 640dp 2x narrow window and simulated full-screen safe area.

```sh
go -C experiments/gio test -mod=readonly -count=1 \
  -run '^TestIntegratedTitlebar($|Geometry$|HostContract$)' ./internal/desktop
shots=$(mktemp -d)
NESTWORTH_GIO_SNAPSHOT_DIR="$shots" go -C experiments/gio test -mod=readonly -count=1 \
  -run '^TestIntegratedTitlebarSnapshots$' ./internal/desktop
printf '%s\n' "$shots"
```

On Linux with Mesa, `EGL_PLATFORM=surfaceless LIBGL_ALWAYS_SOFTWARE=1` may be
used for headless GPU rendering. These snapshots are Gio app-layer frames with
representative **synthetic native geometry**: the blank area at the left is
intentional. They do not draw or validate macOS traffic lights, native titlebar
hit testing, window dragging, full-screen animations or VoiceOver.

### Native and launcher QA (isolated synthetic data)

Gio CI runs the full Linux unit suite only. Build and verify the macOS preview
bundle locally with `sh experiments/gio/preview-macos.sh --build-only` and run
the focused titlebar layout tests above on macOS when native evidence is needed.

From the repository root on a Mac, use the existing Gio app ID and explicit
disposable paths. The seed export requires a new empty directory and refuses
existing files.

```sh
gio_run=$(mktemp -d)
NESTWORTH_GIO_TITLEBAR_FIXTURE_DIR="$gio_run" go -C experiments/gio test \
  -mod=readonly -count=1 -run '^TestExportIntegratedTitlebarFixture$' -v ./internal/desktop
test "$(sqlite3 -readonly "$gio_run/nestworth.db" 'SELECT name FROM households;')" = "Harbor Sample Household" || exit 1
test -f "$gio_run/settings.json" || exit 1
NESTWORTH_DATABASE_PATH="$gio_run/nestworth.db" \
NESTWORTH_SETTINGS_PATH="$gio_run/settings.json" \
  sh experiments/gio/preview-macos.sh
```

For Linux launcher QA, substitute `preview-linux.sh` (ordinary platform
decorations are expected). On macOS, verify all of the following on the
actual bundle, not a headless snapshot:

- Let Overview settle, then check the synthetic profile's
  `$gio_run/logs/nestworth.log` for **Gio titlebar native handshake verified**.
  `gio_frame_px` must equal `appkit_view_px`, `native_buttons=3`,
  `native_full_size=true` and `gio_decorated_requested=false`; the log also
  records the actual outer window frame in points. A rejection/unavailable log
  means ordinary system-titlebar fallback, not integrated acceptance.
- Native lights remain functional (verify accessibility close/minimize/full
  screen and actual clicks), including close, minimize, zoom and full-screen;
  the original title is not painted but remains in the Window menu.
  No blue-purple Gio client decoration bar or right-side window buttons may
  appear. Overview/Back/Forward/Recent and Toggle Sidebar must remain visible
  and interactive at the top.
- Each of the five themes in light and dark, and live switching (including
  system appearance), has no separate titlebar-colored strip.
- Collapse/expand at wide and minimum widths; move between Retina and
  non-Retina screens; enter/exit full screen including a notched display and
  hover-revealed native controls; confirm no control is hidden.
- Drag the blank toolbar sections, not the toggle/nav/history controls.
  Check system titlebar double-click preferences, window activation and
  keyboard focus, Recent menu anchor and dismissal, and VoiceOver navigation.
- Close normally and reopen with the same explicit paths. Confirm the
  synthetic household and the window size persist without growth or a restored
  duplicate titlebar.

## Visual design system

`internal/ui` carries the Wails design tokens: OKLCH colors converted to sRGB
(`oklch.go`, `theme.go`), radii, control heights, type scale and shadow levels
(`tokens.go`), and the animation primitives (`motion.go`). Shared controls
draw their own states: buttons come in six variants and four sizes with
animated hover, a press scale and a focus ring; text fields, selects and
pickers share one field frame; cards and floating layers share one surface
with shadows. Motion runs only while a tween is moving, so an idle window
requests no frames. `ui.SetReducedMotion` turns every tween into a jump.

Fonts are system fonts only. Gio uses Avenir Next and Helvetica Neue for body
text, rates, and dense tables. Headlines and prominent monetary figures,
including totals inside chart rings, use Iowan Old Style or Charter. On macOS,
Gio prefers PingFang SC for Simplified
Chinese, reading the installed system font asset when available. Hiragino Sans
GB covers gaps in Han text. If the asset is unavailable, Gio tries Heiti SC
after PingFang SC. Apple Color Emoji covers emoji. Plus Jakarta Sans is not
bundled. Icons are Lucide. After changing the icon list in
`tools/lucidegen`, regenerate the tables from `experiments/gio`:

```sh
go run ./tools/lucidegen -out internal/ui/lucide/icons_gen.go
```

The generator reads `frontend/node_modules/lucide-react`, so run `npm ci` in
`frontend` first. The directory icon picker still uses Material icons.

## Directory

The **Members**, **Institutions** and **Groups** tabs each keep their own name
search and archive filter. **Members** opens by default. **Show archived**
includes active and archived entries. Confirm **Archive** to archive an
active entry, or choose **Restore** from an archived row.

The Add action opens a side sheet and leaves the list's search, archive filter
and scroll position in place. Closing or saving returns to Add. Edit replaces
the selected row with name and icon controls, and Save or Cancel returns to
that row. The picker uses the same selectable icon keys and translated names
as Wails. The service
rejects archiving a member who is a live account's only active owner or the
household's last active member. Archiving a group preserves existing account
references to that group.

**Add an institution** takes a name and type. The type sets the default icon, and
**Icon** searches generic symbols and bank logos by name or alias. **Edit**
can save the name and icon together. The list and object view display the
saved icon, including historical wordmarks.

**View** opens a read-only destination for a member, institution or group.
**Back** and **Forward** in the page bar traverse the current window's visits.
Back from an object returns to its list with the tab, filters, scroll and
available source focus restored. **Recent** shows up to 20 distinct departures
from this session. Reopening one adds a visit and can replace the forward
branch when you have gone Back. Object views reread the stored ID on entry and
offer **Retry** after a read failure. The trail and Recent start fresh after a
restart.

Directory rereads the list after each write. If the write succeeds and the
list fails to reload, **Retry reload** reads the list again without repeating
the write. The next launch opens the same synthetic ledger with active entries
and an empty search.

## Persistent test data

The application ID is `com.nestworth.gio`.

| Platform | Default data directory |
| --- | --- |
| macOS | `~/Library/Application Support/com.nestworth.gio/data/` |
| Linux | `$XDG_CONFIG_HOME/com.nestworth.gio/data/`, or `~/.config/com.nestworth.gio/data/` |

Gio uses the Wails SQLite format, instance lock, schema migrations, startup
restore reconciliation and settings store. An empty profile opens household
setup. An existing ledger opens and saves to the Gio profile. The
`nestworth.db.instance-lock` file can remain after quit. Its operating-system
lock is released with the session.

### Paired development QA on synthetic Wails-format copies

Use the fixed development bundles and the [shared fixture exporter](docs/stage6-desktop-qa.md)
to prepare independent closed synthetic copies. Do not copy a real Wails
installation into the Gio preview for this acceptance. Keep production
data, credentials, sidecars and release apps outside the run.

```sh
qa_root=$(mktemp -d)
NESTWORTH_STAGE6_QA_DIR="$qa_root" go -C experiments/gio test -mod=readonly \
  -run '^TestExportStage6DesktopFixtures$' -count=1 -v ./internal/desktop
sh experiments/gio/preview-macos.sh --build-only
```

Follow the [fixed-identity native QA procedure](../../docs/development/local-workflow.md#isolated-native-development-qa)
and [Stage 7 entry-specific reports](docs/stage7-parity-acceptance.md#candidate-test-evidence-and-native-handoff).
Verify both override paths and the synthetic household before launching;
retain them across quit and reopen. Migration and production cutover are
separate, deferred gates.

### Run an independent onboarding test

Use the same database and settings overrides as Wails to give a synthetic
test a fresh directory. Keep the explicit overrides throughout the QA
run, including relaunch.

```sh
gio_run=$(mktemp -d)
NESTWORTH_DATABASE_PATH="$gio_run/nestworth.db" \
NESTWORTH_SETTINGS_PATH="$gio_run/settings.json" \
sh experiments/gio/preview-linux.sh
```

Use `preview-macos.sh` in the same command on macOS. An empty ledger opens
household setup. Enter a synthetic household name and an initial member,
and choose the History civil day/timezone. Creation opens Accounts with
History Origin committed atomically. Reopening the same
database loads the saved household.

## Wealth History

Open **Insights → Wealth history** to view Allocation for the previous month
end, or the first closed History date when History started later. Switch
between asset classes and currencies. Select a chart category or its text
row to filter Accounts. **Return to allocation** restores the chart or row
focus and scroll position. **Compare dates** and **Compare with current**
offer paired category values for assets and liabilities.
**Category comparison** charts adjacent A and B amounts on one scale.
**Change** ranks comparable account balance changes and keeps other accounts
available for inspection. Open valuation details for both endpoints and their
components, or follow **View in Ledger activity** with the captured scope.
**Reconciliation evidence** shows the shared supported contributions, residual
and component records.

Choose **Trend** to read daily net worth, assets and liabilities in the saved
household base currency. Trend starts with the last closed day in the History
timezone. Select **From date** and **Through date**, then choose **Load range**
for up to 31 closed dates. The table shows
available totals, known subtotals, missing inputs and quote coverage. Tab past
the range and metric controls to reach the chart, then the table. Change the
chart between net worth, assets and liabilities. Use the arrow keys and Enter
on a chart date to set a range endpoint or open that day's Accounts. In the
table, use arrows, Page Up, Page Down, Home and End to move through rows.

**Refresh range** uses the existing ledger and stored quotes. After a read failure,
**Retry** repeats the selected range and the previous capture remains visible
until a new read succeeds.
[Wealth History scope and verification](docs/roadmap.md#read-only-wealth-history)

## Overview

Overview reads net worth, assets and liabilities from the shared Go service.
It shows the household base currency, local read time and available quote
dates. When values are missing, the page identifies affected accounts or
instruments and labels available figures as known contributions or subtotals.
An empty household has its own state. Valuation updates after ledger changes.
A failed read keeps the previous figures and their original read time visible
with a retry action.

Drag across a read-only text field or amount to select part of it. Use
**Command+C** on macOS or **Ctrl+C** on Linux to copy the selection. Selection
spans one amount, paragraph or other text label at a time.

**Household net worth trend** shows the shared daily series. Choose a period or
expand **Daily valuation data** to read the values by date. Coverage links
open Data health for the period or day. **Open Wealth history** goes to
the analysis page. Current household setup creates History Origin before
the ledger workspace is reachable.

In **Data health**, inspect a snapshot finding to see its dates and blocking
inputs. A ready finding offers **Preview snapshot repair**. Confirm to rebuild
the displayed closed dates from saved data. **Stop after current batch** keeps
completed work, and Retry starts at the batch that failed.

In **Manage → Market data**, choose **Set price** on an instrument or
**Add manual FX quote** on FX rates. Data Health can open the same form with
the finding's item and date filled in. Leave the date blank to save with
the current time. The saved observation preserves the existing quote source.

The asset and liability composition cards use the household's base currency.
Institution, account type, member and group breakdowns appear below the chart.
Open a row to see the matching accounts. The toolbar Back restores the
Overview row and its focus.

**Asset composition Sankey** shows each positive allocation by asset class,
institution and account. It shows the known subtotal for incomplete coverage
and counts of missing and zero-value components. Use arrows and Enter in the
diagram to open an account. **View allocation details** expands the shared,
keyboard-scrollable chart table beneath the diagram. Every account path is
available in the table.
[Overview allocation scope and verification](docs/roadmap.md#overview-asset-composition-sankey)

## Accounts

Accounts groups rows by institution. From a Directory institution's detail,
**View accounts** opens that institution's list. Select an account to read its
owners, institution, group and available values. Account currency and household
currency are shown separately when they differ. Known subtotals, missing
prices or exchange rates, and stale cached quotes carry their own labels.

**Show archived** includes archived records. If a simple archived account has
a recorded value in its own currency, that value remains visible. **Back to
accounts** restores the preceding account list, including its institution
scope, archive filter, scroll and available row focus. Account data is read
when opening the list or an account, and after ledger changes.

In the account list of an active institution, choose **Add bank account**.
Enter a name, currency and opening balance, choose active owners, and review
the amount, equal ownership shares and net-worth inclusion before confirming.
The standard bank account tracks its total balance in one currency. After
creation, the new account opens by ID. **Back to accounts** returns to the
institution's list, and the next visit to **Overview** refreshes the valuation.
If the new account's details fail to load, **Retry** only reads its details.

Open a standard bank account's **Account settings** to change its name,
institution, group, icon, net-worth inclusion, or ownership. Choose equal
shares or enter positive shares totaling 100%. **Archive account** keeps
the recorded balance and ledger history. Turn on **Show archived** to find
the archived account, then use **Restore account** in its detail. A failed
refresh after a confirmed change can be retried without repeating the change.

From **Accounts** with all institutions shown, choose **Add liability account** to
create a credit card, loan, or other liability. **Add asset account** offers
cash on hand, a bank account, a digital wallet, a receivable, or another
asset. These forms record one total in the selected account currency. Choose
an existing institution or leave the account unassigned. Enter opening debt
as a positive amount. Detail shows the liability sign and any unavailable
household-currency conversion.

**Account settings** can change the type to another total-balance type with
the same asset or liability role. The account ID, currency and recorded
balance stay fixed. The institution-scoped **Add bank account** entry keeps
its existing quick form.

## Ledger activity

Open **Activity → Ledger activity** (简体中文 **活动 → 账务记录**) to browse
recorded activities in service order. Each row shows the activity label,
recorded local date and optional note. The first request reads up to 50 rows.
If the service returns a continuation, load the next page to see older rows.
A failed read offers a retry and keeps previously displayed rows available.

Opening a ledger with no recorded activity shows the empty state. **Record
change** opens reviewed supported posting workflows. Existing records expose
eligible repeat, correction and reversal; linked/product records preserve
their owning workflow and guarded historical evidence.

## macOS

On Apple Silicon with Python 3, the repository's pinned Go/Xcode, Node,
pnpm and Wails CLI toolchains, run the first-time frontend setup if needed.
The preview builds the current shared mobile React assets before embedding
them in the Gio executable; this does not build or replace the shipping
Wails application. Follow the synthetic override procedure above:

```sh
sh experiments/gio/preview-macos.sh
```

The launcher builds and opens `bin/gio/Nestworth Gio.app` with the fixed
`com.nestworth.gio` identity. Use `--build-only` to build without launching.
For QA relaunch with verified synthetic overrides (Finder launch alone does
not preserve shell overrides). Do not use the release bundle path.

## Linux

Use Go 1.27.4 or newer, Python 3, a C compiler, and pkg-config. The default build includes
X11 and Wayland support and needs their development libraries as well as EGL
and Vulkan headers. [Gio Linux requirements](https://gioui.org/doc/install/linux)

For example, on Debian 13 with Mesa:

```sh
sudo apt install gcc pkg-config python3 libwayland-dev libx11-dev \
  libx11-xcb-dev libxkbcommon-x11-dev libxcursor-dev libxfixes-dev \
  libegl-dev libvulkan-dev libgles2 libegl-mesa0 libgl1-mesa-dri
```

From the repository root, build and run the Gio tests without a desktop session:

```sh
sh experiments/gio/preview-linux.sh --build-only
CGO_ENABLED=1 go -C experiments/gio test -mod=readonly ./...
```

To open the preview, run the launcher from the repository root in a Wayland
or X11 desktop session with a working graphics driver:

```sh
sh experiments/gio/preview-linux.sh
```

The launcher prints the installed executable path under `bin/gio/`.
The normal Linux Go-only preview remains available. For controlled mobile
QA, add `--with-mobile-assets` to build the shared frontend first. A
source-only build without mobile assets fails closed for mobile pairing.
Keep synthetic path overrides on direct executable relaunch.

### Optional X11 troubleshooting

If the graphics backend cannot load `libGLESv2.so.2`, check the GLES runtime
package (`libgles2` on Debian). If Mesa reports
`Failed to attach to x11 shm` and the window is blank, try a nested X11 display
with software rendering. Install Xephyr and xauth (`xserver-xephyr` and
`xauth` on Debian), choose an unused display number, and start it from a
terminal on the host display. The example uses `:23`. [Xephyr manual](https://manpages.debian.org/trixie/xserver-xephyr/Xephyr.1.en.html)

```sh
nested_dir=$(mktemp -d)
nested_auth="$nested_dir/Xauthority"
touch "$nested_auth"
xauth -f "$nested_auth" add :23 . "$(mcookie)"
Xephyr :23 -screen 1280x900 -nolisten tcp -auth "$nested_auth" -extension MIT-SHM &
nested_pid=$!
```

Once the Xephyr window opens, run the preview in the same terminal. The
display and rendering overrides apply to this launch. [Mesa environment variables](https://docs.mesa3d.org/envvars.html)

```sh
env -u WAYLAND_SOCKET WAYLAND_DISPLAY="$nested_dir/no-wayland" \
  DISPLAY=:23 XAUTHORITY="$nested_auth" LIBGL_ALWAYS_SOFTWARE=1 \
  sh experiments/gio/preview-linux.sh
kill "$nested_pid"
```
