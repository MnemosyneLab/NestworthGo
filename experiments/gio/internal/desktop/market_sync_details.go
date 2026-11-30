package desktop

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type marketSyncRange struct {
	provider, start, end string
}

func syncRange(provider, start, end string) marketSyncRange {
	if end == "" {
		end = start
	}
	return marketSyncRange{provider: provider, start: start, end: end}
}

type marketSyncLine struct {
	dates          marketSyncRange
	status, reason i18n.MessageID
	latest         bool
}

type marketSyncIssueLine struct {
	reason   i18n.MessageID
	latest   bool
	provider string
	dates    []marketSyncRange
}

type marketSyncTarget struct {
	key, label, symbol string
	issues             []application.SyncBlocker
	datedIssues        []marketSyncLine
	work               []marketSyncLine
}

type marketSyncViewDetails struct {
	targets  []marketSyncTarget
	affected int
}

func groupMarketSyncDetails(current *application.SyncItemProgress, items []application.SyncItemProgress, blockers []application.SyncBlocker) marketSyncViewDetails {
	var groups []marketSyncTarget
	index := make(map[string]int)
	target := func(key, label, symbol string) *marketSyncTarget {
		identity := key
		if identity == "" && (label != "" || symbol != "") {
			identity = label + "\x00" + symbol
		}
		if i, ok := index[identity]; ok {
			group := &groups[i]
			if group.label == "" {
				group.label = label
			}
			if group.symbol == "" {
				group.symbol = symbol
			}
			return group
		}
		index[identity] = len(groups)
		groups = append(groups, marketSyncTarget{key: key, label: label, symbol: symbol})
		return &groups[len(groups)-1]
	}
	// Put targets needing attention first, preserving the order within each set.
	for _, blocker := range blockers {
		blocker.TargetKey = marketSyncTargetKey(blocker.TargetKey)
		if blocker.TargetKey == string(application.RefreshFXTarget) && validMarketSyncPair(blocker.Label) {
			blocker.TargetKey += ":" + blocker.Label
		}
		group := target(blocker.TargetKey, blocker.Label, "")
		group.issues = append(group.issues, blocker)
	}
	affected := len(groups)
	addWork := func(item application.SyncItemProgress) {
		status := marketWorkStatus(item.Status)
		if status == i18n.NoMessage {
			return
		}
		group := target(marketSyncTargetKey(item.TargetKey), item.Label, item.Symbol)
		dates := syncRange(item.Provider, item.StartDate, item.EndDate)
		var latest bool
		switch item.Kind {
		case "latest_instrument", "latest_fx":
			latest = true
		case string(application.RefreshInstrumentTarget), string(application.RefreshFXTarget):
			latest = dates.start == ""
		}
		line := marketSyncLine{dates: dates, status: status, latest: latest}
		switch item.Status {
		case "failed", "blocked", "rate_limited", "skipped":
			reason := marketSyncReason(item.Detail, "")
			if item.Status == "blocked" && dates.start != "" && reason == i18n.MarketSyncNoHistoricalClose &&
				slices.ContainsFunc(group.issues, func(issue application.SyncBlocker) bool {
					return pendingSyncIssueNeedsDates(issue, dates.provider)
				}) {
				group.datedIssues = append(group.datedIssues, marketSyncLine{dates: dates, reason: reason})
				return
			}
			if slices.ContainsFunc(group.issues, func(issue application.SyncBlocker) bool {
				return syncIssueDescribesWork(issue, item, dates)
			}) {
				return
			}
			line.reason = reason
		}
		if !slices.Contains(group.work, line) {
			group.work = append(group.work, line)
		}
	}
	if current != nil {
		addWork(*current)
	}
	for _, item := range items {
		addWork(item)
	}
	return marketSyncViewDetails{targets: groups, affected: affected}
}

func marketSyncTargetKey(key string) string {
	kind, suffix, found := strings.Cut(key, "/")
	if found && (kind == string(application.RefreshInstrumentTarget) || kind == string(application.RefreshFXTarget)) {
		return kind + ":" + suffix
	}
	return key
}

func syncIssueDescribesWork(issue application.SyncBlocker, item application.SyncItemProgress, dates marketSyncRange) bool {
	issueDates := syncRange(issue.Provider, issue.StartDate, issue.EndDate)
	if (issueDates.provider != "" && issueDates.provider != dates.provider) || issueDates.start != dates.start || issueDates.end != dates.end {
		return false
	}
	return (item.Detail != "" && (item.Detail == issue.Code || item.Detail == issue.Reason)) ||
		(item.Detail == "" && item.Status == "blocked") ||
		(item.Status == "rate_limited" && marketSyncReason(issue.Reason, issue.Code) == i18n.MarketWorkRateLimited)
}

func pendingSyncIssueNeedsDates(issue application.SyncBlocker, provider string) bool {
	return issue.StartDate == "" && (issue.Provider == "" || issue.Provider == provider) &&
		marketSyncReason(issue.Reason, issue.Code) == i18n.MarketSyncNoHistoricalClose
}

func (group marketSyncTarget) displayLabel(l i18n.Language) string {
	switch group.key {
	case "snapshots", "snapshot":
		return l.Text(i18n.MarketSyncSnapshotTarget)
	case "latest":
		return l.Text(i18n.MarketUpdateLatest)
	}
	if group.label != "" {
		return group.label
	}
	if group.symbol != "" {
		return group.symbol
	}
	if group.key == "fx" {
		return l.Text(i18n.MarketFX)
	}
	if kind, pair, present := strings.Cut(group.key, ":"); present {
		switch kind {
		case string(application.RefreshFXTarget):
			if validMarketSyncPair(pair) {
				return pair
			}
			return l.Text(i18n.MarketFX)
		case string(application.RefreshInstrumentTarget):
			return l.Text(i18n.MarketSyncUnknownInstrument)
		}
	}
	return l.Text(i18n.MarketSyncRepair)
}

func validMarketSyncPair(pair string) bool {
	a, b, present := strings.Cut(pair, "/")
	if !present {
		return false
	}
	base, aErr := domain.ParseCurrency(a)
	quote, bErr := domain.ParseCurrency(b)
	return aErr == nil && bErr == nil && base != quote
}

func (group marketSyncTarget) issueLines() []marketSyncIssueLine {
	lines := make([]marketSyncIssueLine, 0, len(group.issues))
	addLine := func(line marketSyncLine) {
		i := slices.IndexFunc(lines, func(existing marketSyncIssueLine) bool {
			return existing.reason == line.reason && existing.provider == line.dates.provider && existing.latest == line.latest
		})
		if i < 0 {
			i = len(lines)
			lines = append(lines, marketSyncIssueLine{reason: line.reason, provider: line.dates.provider, latest: line.latest})
		}
		if line.dates.start != "" && !slices.Contains(lines[i].dates, line.dates) {
			lines[i].dates = append(lines[i].dates, line.dates)
		}
	}
	for _, issue := range group.issues {
		matchedDates := false
		for _, dated := range group.datedIssues {
			if pendingSyncIssueNeedsDates(issue, dated.dates.provider) {
				matchedDates = true
				addLine(dated)
			}
		}
		if matchedDates {
			continue
		}
		reason := marketSyncReason(issue.Reason, issue.Code)
		if reason == i18n.NoMessage {
			reason = i18n.MarketSyncReasonUnknown
		}
		addLine(marketSyncLine{
			dates:  syncRange(issue.Provider, issue.StartDate, issue.EndDate),
			reason: reason,
			latest: issue.Reason == "latest_failed",
		})
	}
	return lines
}

func marketOperationList(view ui.View, list *widget.List, title string, summary []string, details marketSyncViewDetails, option layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return analysisResultList(gtx, view, list, title, 1+len(details.targets), func(gtx layout.Context, i int) layout.Dimensions {
			if i > 0 {
				return layoutMarketSyncTarget(gtx, view, details.targets[i-1])
			}
			rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions { return healthRepairLines(gtx, view, summary) })}
			if details.affected > 0 {
				rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(view.Language.Text(i18n.MarketSyncAttentionCount), details.affected), view.Colors.WarningInk)))
			}
			if option != nil {
				rows = append(rows, ui.Rigid(option))
			}
			return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
		})
	}
}

func layoutMarketSyncTarget(gtx layout.Context, view ui.View, group marketSyncTarget) layout.Dimensions {
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextLabel, group.displayLabel(view.Language), view.Colors.Ink))}
	for _, issue := range group.issueLines() {
		rows = append(rows, ui.Rigid(layoutMarketSyncIssue(view, issue)))
	}
	for _, work := range group.work {
		rows = append(rows, ui.Rigid(marketSyncLineWidget(view, work)))
	}
	return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
}

func layoutMarketSyncIssue(view ui.View, issue marketSyncIssueLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		reason := view.Language.Text(issue.reason)
		if issue.latest {
			reason = view.Language.Text(i18n.MarketSyncLatestTarget) + " · " + reason
		}
		rows := []ui.ColumnChild{ui.Rigid(view.Message(reason, view.Colors.WarningInk))}
		evidence := make([]string, 0, len(issue.dates)+1)
		for _, dates := range issue.dates {
			evidence = append(evidence, healthDateRange(view, dates.start, dates.end))
		}
		if provider := syncProviderLabel(view.Language, issue.provider); provider != "" {
			evidence = append(evidence, provider)
		}
		if len(evidence) > 0 {
			rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, strings.Join(evidence, " · "), view.Colors.SecondaryInk)))
		}
		return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
	}
}

func marketSyncLineWidget(view ui.View, line marketSyncLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var rows []ui.ColumnChild
		if line.status != i18n.NoMessage && line.status != line.reason {
			status := view.Language.Text(line.status)
			if line.latest {
				status = view.Language.Text(i18n.MarketSyncLatestTarget) + " · " + status
			}
			rows = append(rows, ui.Rigid(view.Message(status, view.Colors.Ink)))
		}
		if line.reason != i18n.NoMessage {
			reason := view.Language.Text(line.reason)
			if line.latest && (line.status == i18n.NoMessage || line.status == line.reason) {
				reason = view.Language.Text(i18n.MarketSyncLatestTarget) + " · " + reason
			}
			rows = append(rows, ui.Rigid(view.Message(reason, view.Colors.WarningInk)))
		}
		if evidence := line.dates.evidence(view); evidence != "" {
			rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, evidence, view.Colors.SecondaryInk)))
		}
		return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
	}
}

func (dates marketSyncRange) evidence(view ui.View) string {
	var evidence []string
	if dates.start != "" {
		evidence = append(evidence, healthDateRange(view, dates.start, dates.end))
	}
	if provider := syncProviderLabel(view.Language, dates.provider); provider != "" {
		evidence = append(evidence, provider)
	}
	return strings.Join(evidence, " · ")
}

func syncProviderLabel(l i18n.Language, provider string) string {
	if provider == application.FrankfurterProviderKey {
		return l.Text(i18n.SettingsFrankfurter)
	}
	return instrumentProviderLabel(l, provider)
}
