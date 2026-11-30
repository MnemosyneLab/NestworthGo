# Stage 7 desktop settings and AI configuration acceptance

Baseline: `15216c35e5be5293beaf6340a4a87acad1f84057` (paired #310
acceptance and the #311 CI boundary). The Wails reference is the current
[settings tab inventory](../../../frontend/src/features/settings/sections.ts)
and [SettingsPage](../../../frontend/src/features/settings/SettingsPage.tsx).
The former "advanced settings" shorthand refers to its current AI · MCP,
Mobile access and Data sections, not to a separate Advanced tab.

## Entry inventory and current behavior

| Wails entry | Gio disposition and owner | Evidence |
| --- | --- | --- |
| Appearance | Existing shared draft, explicit Save/Discard/Reset including confirmation, system appearance/language, four languages, date/number/time formats, ledger timezone and read-only household currency. | [#310 analysis and setup report](../../../docs/qa/gio-analysis-maintenance-parity-2026-11-30/report.md); `TestSettingsTabsSharePreferenceDraft`. |
| Market data | Existing FX provider and cache duration, independent CoinGecko credential save/replace/remove with masked new input; preference draft remains independent. | `TestSettingsCoinGeckoKeyUsesItsOwnSave`, `TestSettingsMarketTabMovesFocusToPanelAndBack`. |
| AI · MCP → Built-in AI credentials | New separate editor showing public configured/missing/unavailable status only, new input masked by default, explicit reveal of *new* input, save/replace/remove, cancel and secret retirement on tab/route exit. Shared `assistant.Runtime`, SQLite credential repository and host epoch authorization. Save does not initiate a provider request or enable AI. | `TestSettingsAICredentialsAndModelConfigThroughFrameAndReopen`. |
| AI · MCP → Model configuration | Shared offline catalogue, selected/custom exact model IDs validated by `assistant.ModelConfig.Valid`, explicit model opt-in, disable, consent/provider billing and backup copy. Uses the shared epoch/revision check. Model configuration and credential actions never submit the general preference draft. | Same frame/SQLite test; stale configuration must be refused before retry. |
| AI · MCP → Usage · tokens | Local usage report via shared runtime, date range, conversation/model, group by day/conversation/model/request kind, timezone, refresh and clear; expandable grouped counts, exact reported token and USD values, missing and partial coverage, unpriced requests, request outcomes, price basis and source link. Unlike the compact Wails count abbreviations, Gio displays exact localized totals to retain the visible audit value in a native frame without a tooltip. | `TestSettingsAIUsageFiltersAndMissingValues`; actual local usage store with synthetic known/unknown records. |
| AI · MCP → external Agent/MCP | See the MCP acceptance record, not an AI credential operation. | Separate local runtime/contract tests. |
| Mobile access | Separate pairing configuration and runtime workflow. The general preference footer is hidden on its clean tab, as in Wails. | Separate mobile acceptance record. |
| Data | Local backup/restore/export, existing derived-data rebuild, continuous backup and history-retention entries owned by their shared adapters. | Separate backup/restore/retention acceptance; `TestSettingsDataRebuildMatchesWailsAndPreservesPreferences` retains the old rebuild/reference behavior. |
| Diagnostics and About | Existing logging level/path and About version/license, separate native-menu acceptance. | `TestSettingsTabsSharePreferenceDraft`. |

All seven tabs follow Wails order. Gio wraps narrow tabs rather than forcing
horizontal scrolling; Arrow/Home/End choose tabs and Tab/Shift+Tab enters or
returns from the selected integration panel. The active section retains the
general preference draft; security operations lock tab/route navigation and
general Save/Reset until completion. Cross-operation guards in Data prevent
backup/restore, rebuild and cloud cleanup from overlapping ordinary UI
actions. Long-running background retention does not prevent navigation. No
new presentation-layer financial, authentication, model capability or usage
accounting rules were introduced.

## Cloud evidence and verification limits

Use the existing cloud Go caches and workspace-local Linux development
libraries. No CI definition changed. No real credential or real household is
used. The focused entry-point tests drive the ordinary shell's Settings
route through Gio frame events and use the existing SQLite-backed AI
credential store, private conversation state and local usage store; a
provider factory that fails the test if ever invoked prevents online model
calls. The source and native screenshots are separate evidence.

- `go -C experiments/gio test -mod=readonly -count=1 ./internal/i18n` passed
  including complete four-language keys and the presentation-copy guard.
- `go test -mod=readonly -count=1 ./internal/wailsapi/airuntime ./internal/infrastructure/aicredentials`
  passed in the cloud.
- Focused Linux frame run passed AI usage (two synthetic calls, exact
  123 reported tokens, one missing total and two unpriced calls; model
  grouping, four languages at compact dark size), existing Data rebuild,
  shared preference draft, Market keyboard and CoinGecko separate-save
  cases. An initial AI credential/model run caught a stale hitbox when
  adding or removing a custom model. The candidate consumes those events
  before measuring rows. The consolidated focused rerun passed
  `TestSettingsAICredentialsAndModelConfigThroughFrameAndReopen` (0.27 s)
  including invalid-key refusal, key save/replace/cancel, tab-exit
  retirement, stale-config refusal, successful activation retry and
  durable reopen/removal; `TestSettingsAIUsageFiltersAndMissingValues`
  also passed (0.22 s). No live AI provider was invoked.

Focused rerun:

```sh
go -C experiments/gio test -mod=readonly -count=1 ./internal/desktop \
  -run '^TestSettings(AI|Tabs|MarketTab|CoinGecko|DataRebuild)' -v
```

## Native macOS procedure (Saul)

Use the PR's final candidate SHA and the
[isolated native development QA](../../../docs/development/local-workflow.md#isolated-native-development-qa)
procedure. Use the existing `Nestworth Gio.app` / `com.nestworth.gio` bundle,
verify its actual plist and explicit synthetic database/settings overrides
before each launch, and use a disposable synthetic household and matching
closed backup copy. Never copy in real AI keys or cloud credentials.

1. Open Settings. Exercise all seven tabs at wide and 665×480 logical size,
   light/dark and all four locales. Keyboard Arrow/Home/End and
   Tab/Shift+Tab enter and leave AI · MCP, Mobile access and Data. Confirm
   tab and Back focus; retain one unsaved Appearance/Market preference.
2. AI · MCP: enter invented `invalid fixture key` and Save; status stays
   missing. Enter invented `synthetic-ai-settings-key` (not an actual key),
   optionally Show new input, Save. Check masked configured status with no
   recoverable stored plaintext. Replace, type another invented value,
   Cancel; repeat and leave the tab. Return and confirm no replacement
   occurred until an explicit subsequent Save. No provider call is needed.
3. Select one listed model and add custom `fixture-model`; explicitly Save
   model configuration. Check provider opt-in text, activate only with
   the synthetic key, and **do not send a model request**. Quit and reopen
   the same synthetic files; verify key and selected model status, separate
   preference persistence, no Full grant. Disable then remove the key;
   quit/reopen again and confirm missing key and inactive configuration.
4. Open Usage on the stock synthetic profile, check empty/unavailable
   distinctions and date/model/conversation/group/timezone controls and
   keyboard access. The nonempty report and partial/unknown amounts are
   exercised by the automated local usage fixture rather than a real
   provider account. If testing a nonempty native report, seed the shared
   local usage store with the same test-only fabricated calls.
5. Do not authorize real billing, financial writes by a model, release
   signing/notarization, or switching the shipping Wails shell. Native
   visual, focus, clipboard and window behavior remains separate from the
   cloud frame assertions.

## Older inventory claims

The Wails Record change form uses [the current reason options](../../../frontend/src/features/history/RecordChangeForm.tsx)
from [the shared domain](../../../internal/domain/change.go), as Gio does.
There is no separate expense category editor, and spending *analysis*
already groups by account. Do not turn that old proposed category into a
parity gap. Both desktop onboarding routes call
[`CompleteOnboarding`](../../../internal/application/service.go), which
creates the household, members and history origin in one transaction.
[Schema verification](../../../internal/infrastructure/sqlite/schema_verify.go)
rejects a persisted household without origin. Wails History and account
actions no longer expose a separate Starting Point editor; absent origin
is a blocked/error state. The roadmap's older no-history/Starting Point
milestones are historical evidence, not currently supported additional
routes.
