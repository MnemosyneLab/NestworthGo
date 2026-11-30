package desktop

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

var healthSections = [...]i18n.MessageID{i18n.HealthExecutable, i18n.HealthPrerequisites, i18n.HealthReported, i18n.HealthSnapshotDependencies}

var healthKinds = map[string]i18n.MessageID{
	application.HealthKindMissingInstrumentHistory: i18n.HealthInstrumentHistory,
	application.HealthKindMissingFXHistory:         i18n.HealthFXHistory,
	application.HealthKindMissingManualPrice:       i18n.HealthManualPrice,
	application.HealthKindMissingManualFX:          i18n.HealthManualFX,
	application.HealthKindMissingAgentPrice:        i18n.HealthAgentPrice,
	application.HealthKindMissingAgentFX:           i18n.HealthAgentFX,
	application.HealthKindMissingProviderKey:       i18n.HealthProviderKey,
	application.HealthKindMissingBinding:           i18n.HealthBinding,
	application.HealthKindInitialAnchorMissing:     i18n.HealthAnchor,
	application.HealthKindUnsupportedCoverage:      i18n.HealthUnsupported,
	application.HealthKindStaleAccountValue:        i18n.HealthStaleValue,
	application.HealthKindMissingAccountValue:      i18n.HealthMissingValue,
	application.HealthKindIncompleteValuation:      i18n.HealthIncompleteValuation,
	application.HealthKindHistoryPending:           i18n.HealthPending,
	application.HealthKindValuationProvisional:     i18n.HealthProvisional,
	application.HealthKindSnapshotIncomplete:       i18n.HealthSnapshotIncomplete,
	application.HealthKindSnapshotMissing:          i18n.HealthSnapshotMissing,
	application.HealthKindSnapshotOutdated:         i18n.HealthSnapshotOutdated,
	application.HealthKindSyncFailure:              i18n.HealthSyncFailure,
}

var healthSeverities = map[string]i18n.MessageID{
	application.HealthSeverityBlocking: i18n.HealthBlocking,
	application.HealthSeverityWarning:  i18n.HealthWarning,
	application.HealthSeverityInfo:     i18n.HealthInfo,
}

func (p *dataHealthPage) layout(gtx layout.Context, view ui.View) layout.Dimensions {
	p.update()
	p.updateRepair()
	l := view.Language
	if p.request == nil && p.recheck.Clicked(gtx) {
		p.read()
		gtx.Execute(op.InvalidateCmd{})
	}
	rows := []ui.ColumnChild{ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		return (ui.Column{Gap: ui.Space16}).Layout(gtx,
			ui.Rigid(view.Body(ui.TextBody, l.Text(i18n.HealthDescription), view.Colors.SecondaryInk)),
			ui.Rigid(view.Hairline))
	})}
	if p.manualSaved.saved() {
		rows = append(rows, ui.Rigid(manualQuoteNotice(view, p.manualSaved)))
	}
	if p.focus.active() {
		var fields []string
		if p.focus.label != "" {
			fields = append(fields, p.focus.label)
		}
		if p.focus.from != "" {
			fields = append(fields, healthDateRange(view, p.focus.from, p.focus.to))
		}
		rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.HealthFocused), strings.Join(fields, " · ")), view.Colors.Ink)))
		if p.clearFocus != nil {
			if p.repair != nil {
				scope := fmt.Sprintf(l.Text(i18n.HealthFocusedRepairScope), l.Text(i18n.HealthShowAll))
				rows = append(rows, ui.Rigid(view.Message(scope, view.Colors.SecondaryInk)))
			}
			if p.clear.Clicked(gtx) {
				p.clearFocus(&p.clear)
				gtx.Execute(op.InvalidateCmd{})
			}
			rows = append(rows, ui.Rigid(returnMonthButton(view, &p.clear, i18n.HealthShowAll, nil, true)))
		}
	}
	healthyCard := p.report != nil && p.report.Healthy && !healthReportProvisional(p.report) && !p.focus.active() && p.err == nil
	if report := p.report; report != nil && !p.focus.active() {
		var repair layout.Widget
		reason := i18n.NoMessage
		if p.repair != nil && !report.Healthy {
			repair = func(gtx layout.Context) layout.Dimensions { return p.repairAction(gtx, view) }
			reason = p.repairUnavailableReason()
		}
		if healthyCard {
			rows = append(rows, ui.Rigid(func(g layout.Context) layout.Dimensions {
				return view.CardPadded(g, func(g layout.Context) layout.Dimensions {
					return layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
						g = ui.LimitWidth(g, 450)
						g.Constraints.Min.Y = 0
						text := l.Text(i18n.HealthHealthyEvidence)
						if report.CoverageThrough != "" {
							text = fmt.Sprintf(l.Text(i18n.HealthHealthyThrough), wealthDay(view, report.CoverageThrough))
						}
						return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: g.Dp(10)}.Layout(g,
							layout.Rigid(func(g layout.Context) layout.Dimensions {
								return view.IconTile(g, lucide.CircleCheck, 40, ui.Mix(view.Colors.Surface, view.Colors.Success, .16), view.Colors.Success)
							}),
							layout.Rigid(view.Body(ui.TextHeading, l.Text(i18n.HealthHealthyTitle), view.Colors.Ink)),
							layout.Rigid(view.Message(text, view.Colors.SecondaryInk)),
							layout.Rigid(func(g layout.Context) layout.Dimensions {
								if p.request != nil {
									g = g.Disabled()
								}
								return view.ButtonOf(&p.recheck, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: l.Text(i18n.HealthCheckAgain), Name: l.Text(i18n.HealthRecheck), ShortName: l.Text(i18n.HealthRecheck)})(g)
							}))
					})
				})
			}))
		} else {
			rows = append(rows, ui.Rigid(healthSummary(view, *report, repair, reason)))
		}
	}
	recheck := i18n.HealthRecheck
	if p.err != nil {
		recheck = i18n.HistoryRetry
	}
	if !healthyCard {
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.request != nil {
				gtx = gtx.Disabled()
			}
			view.Focus.Watch(gtx, &p.recheck)
			label := l.Text(recheck)
			return view.ButtonOf(&p.recheck, ui.ButtonSpec{Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Title: label, Name: label})(gtx)
		}))
	}
	if repair := p.repair; repair != nil && (repair.job.JobID != "" || repair.problem != i18n.NoMessage || repair.startRead != nil) {
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return p.repairProgress(gtx, view)
		}))
	}
	switch {
	case p.request != nil:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.HealthLoading), view.Colors.SecondaryInk)))
	case p.err != nil:
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.HealthFailed), view.Colors.ErrorInk)))
	}
	if p.report != nil {
		issues := p.findings
		if len(issues) != 0 {
			rows = append(rows, ui.Fill(func(gtx layout.Context) layout.Dimensions {
				return pageListGap(gtx, view, &p.list, l.Text(i18n.HealthFindings), len(issues), 0, func(gtx layout.Context, index int) layout.Dimensions {
					lastInGroup := index+1 == len(issues) || issues[index+1].startGroup || issues[index+1].startSection
					return p.issueRow(gtx, view, issues[index], lastInGroup, index == 0)
				})
			}))
		} else if p.focus.active() && p.request == nil && p.err == nil {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.HealthFocusedEmpty), view.Colors.SecondaryInk)))
		}
	}
	dims := (ui.Column{Gap: ui.Space16, MinFill: 250}).Layout(gtx, rows...)
	if p.snapshots.restore != nil && p.request == nil && gtx.Enabled() {
		p.snapshots.restore = nil
		gtx.Execute(key.FocusCmd{Tag: &p.recheck})
	}
	return dims
}

func healthSummary(view ui.View, report application.MarketDataHealthReport, repair layout.Widget, reason i18n.MessageID) layout.Widget {
	l := view.Language
	title := l.Text(i18n.HealthHealthy)
	pending := report.Healthy && healthReportProvisional(&report)
	var details []string
	switch {
	case pending:
		title = l.Text(i18n.HealthAwaitingUpdate)
		details = append(details, l.Text(i18n.HealthProvisional))
	case report.Healthy:
		if day := report.CoverageThrough; day != "" {
			details = append(details, fmt.Sprintf(l.Text(i18n.HealthCompleteThrough), wealthDay(view, day)))
		}
	default:
		title = l.Text(i18n.HealthIncomplete)
		if day := report.IncompleteSince; day != "" {
			title = fmt.Sprintf(l.Text(i18n.HealthIncompleteSince), wealthDay(view, day))
		}
		details = append(details, fmt.Sprintf(l.Text(i18n.HealthGapCount), report.IssueCount))
		if report.SnapshotDays != 0 {
			details = append(details, fmt.Sprintf(l.Text(i18n.HealthSnapshotCount), report.SnapshotDays))
		}
		if report.PrerequisiteCount != 0 {
			details = append(details, fmt.Sprintf(l.Text(i18n.HealthPrerequisiteCount), report.PrerequisiteCount))
		}
	}
	for _, issue := range report.Issues {
		if issue.Collapsed {
			details = append(details, l.Text(i18n.HealthGrouped))
			break
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		colors := view.Colors
		icon, fill, ink := lucide.TriangleAlert, ui.Mix(colors.Surface, colors.Warning, 0.18), colors.WarningInk
		if report.Healthy && !pending {
			icon, fill, ink = lucide.CircleCheck, ui.Mix(colors.Surface, colors.Success, 0.16), colors.Success
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
			tile := func(gtx layout.Context) layout.Dimensions { return view.IconTile(gtx, icon, 36, fill, ink) }
			text := func(gtx layout.Context) layout.Dimensions {
				items := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextHeading, title, colors.Ink))}
				if len(details) != 0 {
					items = append(items, ui.Rigid(view.Body(ui.TextBody, strings.Join(details, " · "), colors.SecondaryInk)))
				}
				return (ui.Column{Gap: ui.Space8}).Layout(gtx, items...)
			}
			summary := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Start, Gap: gtx.Dp(ui.Space12)}.Layout(gtx,
					layout.Rigid(tile), layout.Flexed(1, text))
			}
			header := func(gtx layout.Context) layout.Dimensions {
				switch {
				case repair == nil:
					return summary(gtx)
				case ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, 480):
					return layout.Flex{Alignment: layout.Start, Gap: gtx.Dp(ui.Space16)}.Layout(gtx,
						layout.Flexed(1, summary), layout.Rigid(repair))
				default:
					return (ui.Column{Gap: ui.Space12}).Layout(gtx, ui.Rigid(summary), ui.Rigid(repair))
				}
			}
			rows := []ui.ColumnChild{ui.Rigid(header)}
			if reason != i18n.NoMessage {
				rows = append(rows, ui.Rigid(view.Body(ui.TextBody, l.Text(reason), colors.SecondaryInk)))
			}
			return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
		})
	}
}

func (p *dataHealthPage) issueRow(gtx layout.Context, view ui.View, row healthIssueRow, lastInGroup, firstInList bool) layout.Dimensions {
	l := view.Language
	kind := healthKinds[row.issue.Kind]
	if kind == i18n.NoMessage {
		kind = i18n.HealthFinding
	}
	group := func(gtx layout.Context) layout.Dimensions {
		return view.RowCard(gtx, row.startGroup, lastInGroup, func(gtx layout.Context) layout.Dimensions {
			top, bottom := ui.Space4, ui.Space4
			if row.startGroup {
				top = ui.Space16
			}
			if lastInGroup {
				bottom = ui.Space16
			}
			return layout.Inset{Top: top, Bottom: bottom, Left: ui.Space16, Right: ui.Space16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				finding := ui.Rigid(func(gtx layout.Context) layout.Dimensions {
					return p.issueCard(gtx, view, row, l.Text(kind))
				})
				if !row.startGroup {
					return (ui.Column{}).Layout(gtx, finding)
				}
				header := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
						layout.Flexed(1, view.Body(ui.TextHeading, l.Text(kind), view.Colors.Ink)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return view.Badge(gtx, ui.BadgeNeutral, strconv.Itoa(row.groupCount))
						}))
				}
				return (ui.Column{Gap: ui.Space12}).Layout(gtx, ui.Rigid(header), finding)
			})
		})
	}
	var rows []ui.ColumnChild
	if row.startSection {
		top := ui.Space16
		if firstInList {
			top = ui.Space4
		}
		heading := view.Body(ui.TextHeading, l.Text(healthSections[row.section]), view.Colors.Ink)
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: top}.Layout(gtx, heading)
		}))
	} else if row.startGroup {
		unpadded := group
		group = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: ui.Space12}.Layout(gtx, unpadded)
		}
	}
	rows = append(rows, ui.Rigid(group))
	return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
}

func (p *dataHealthPage) issueCard(gtx layout.Context, view ui.View, row healthIssueRow, kind string) layout.Dimensions {
	l, issue := view.Language, row.issue
	name := healthIssueName(issue)
	if name == "" {
		name = kind
	}
	if isSnapshotFinding(issue) && issue.AccountID != "" {
		account := p.accountNames[issue.AccountID]
		if account == "" {
			account = l.Text(i18n.OverviewAllocationUnknownAccount)
		}
		name = account + " · " + name
	}
	var actions []layout.Widget
	if action := p.gapAction(gtx, view, issue, name); action != nil {
		actions = append(actions, action)
	}
	if action := p.issueAction(gtx, view, issue, name); action != nil {
		actions = append(actions, action)
	}
	if p.quoteHistory != nil {
		if target, ok := quoteHistoryFinding(issue, name); ok {
			if p.historyActions == nil {
				p.historyActions = make(map[string]*widget.Clickable)
			}
			actions = append(actions, p.quoteHistory(gtx, view, target, portfolioButton(p.historyActions, issue.ID), p.request == nil && p.err == nil))
		}
	}
	actions = append(actions, p.snapshotActions(gtx, view, row, name)...)
	colors := view.Colors
	tone := ui.BadgeNeutral
	switch issue.Severity {
	case application.HealthSeverityBlocking:
		tone = ui.BadgeDestructive
	case application.HealthSeverityWarning:
		tone = ui.BadgeWarning
	}
	severity := healthSeverities[issue.Severity]
	return view.Surface(gtx, ui.SurfaceSpec{Fill: ui.Mix(colors.Surface, colors.HoverSurface, 0.55)}, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: ui.Space12, Bottom: ui.Space12, Left: ui.Space16, Right: ui.Space16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			title := func(gtx layout.Context) layout.Dimensions {
				return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, 1+boolInt(severity != i18n.NoMessage), func(gtx layout.Context, i int) layout.Dimensions {
					if i == 0 {
						return view.Body(ui.TextLabel, name, colors.Ink)(gtx)
					}
					return view.Badge(gtx, tone, l.Text(severity))
				})
			}
			details := []ui.ColumnChild{ui.Rigid(title)}
			if evidence := healthIssueEvidenceText(view, issue, false); evidence != "" {
				details = append(details, ui.Rigid(view.Message(evidence, colors.SecondaryInk)))
			}
			if row.combined {
				details = append(details, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.HealthSnapshotAffected), issue.RangeCount), colors.SecondaryInk)))
			}
			if isSnapshotFinding(issue) && issue.Collapsed {
				details = append(details, ui.Rigid(view.Message(l.Text(i18n.HealthSnapshotBlocked), colors.WarningInk)))
			}
			if message := healthIssueAction(issue); message != i18n.NoMessage {
				details = append(details, ui.Rigid(view.Message(l.Text(message), colors.SecondaryInk)))
			}
			info := func(gtx layout.Context) layout.Dimensions { return (ui.Column{Gap: ui.Space4}).Layout(gtx, details...) }
			if len(actions) == 0 {
				return info(gtx)
			}
			buttons := func(gtx layout.Context) layout.Dimensions {
				return (ui.Wrap{Gap: ui.Space6}).Layout(gtx, len(actions), func(gtx layout.Context, i int) layout.Dimensions { return actions[i](gtx) })
			}
			if ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, 680) {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space16)}.Layout(gtx,
					layout.Flexed(1, info),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(340))
						return layout.E.Layout(gtx, buttons)
					}))
			}
			return (ui.Column{Gap: ui.Space8}).Layout(gtx, ui.Rigid(info), ui.Rigid(buttons))
		})
	})
}

func healthIssueEvidence(view ui.View, issue application.HealthIssue) string {
	return healthIssueEvidenceText(view, issue, true)
}

// healthIssueEvidenceText joins the facts of a finding; a row that shows its
// severity as a badge leaves the severity word out.
func healthIssueEvidenceText(view ui.View, issue application.HealthIssue, withSeverity bool) string {
	l := view.Language
	var evidence []string
	if severity := healthSeverities[issue.Severity]; withSeverity && severity != i18n.NoMessage {
		evidence = append(evidence, l.Text(severity))
	}
	if issue.RangeStart != "" {
		date := wealthDay(view, issue.RangeStart)
		if end := issue.RangeEnd; end != "" && end != issue.RangeStart {
			date += " – " + wealthDay(view, end)
		}
		evidence = append(evidence, date)
	}
	if issue.Provider != "" && issue.Provider != issue.Label {
		evidence = append(evidence, issue.Provider)
	}
	reason := healthReason(issue.Reason)
	if reason != i18n.NoMessage && reason != healthKinds[issue.Kind] {
		evidence = append(evidence, l.Text(reason))
	}
	return strings.Join(evidence, " · ")
}

func healthReason(reason string) i18n.MessageID {
	switch reason {
	case "opening_anchor_missing", application.HealthKindInitialAnchorMissing:
		return i18n.HealthAnchor
	case "missing_current_input":
		return i18n.HealthCurrentMissing
	case "agent_data_required":
		return i18n.HealthAgentNeeded
	case "provider_not_configured", application.ProviderConfigMissingKey:
		return i18n.HealthProviderKey
	case "valuation_coverage_pending", "daily_reference_pending":
		return i18n.HealthPending
	case "snapshot_inputs_ready":
		return i18n.HealthInputsReady
	case "holding_amount_out_of_range":
		return i18n.HealthHoldingOutOfRange
	case "manual_value_older_than_180_days":
		return i18n.HealthStaleValue
	case "instrument_type_unsupported", "history_capability_unavailable", "market_not_supported_for_session_policy", "coingecko_history_limit_365_days":
		return i18n.HealthUnsupported
	}
	return i18n.NoMessage
}

func healthIssueAction(issue application.HealthIssue) i18n.MessageID {
	switch issue.Action {
	case application.HealthActionRepair:
		if issue.Executable && !issue.Collapsed {
			return i18n.HealthRepairAvailable
		}
		if !issue.Collapsed && issue.Severity != application.HealthSeverityInfo {
			return i18n.HealthCannotAutoRepair
		}
	case application.HealthActionInstrumentEditor:
		return i18n.HealthCheckInstrument
	case application.HealthActionManualEntry:
		return i18n.HealthEnterManual
	case application.HealthActionNone:
		if issue.Kind == application.HealthKindMissingAgentFX || issue.Kind == application.HealthKindMissingAgentPrice {
			return i18n.HealthAgentNeeded
		}
		if issue.Severity != application.HealthSeverityInfo {
			return i18n.HealthCannotAutoRepair
		}
	}
	return i18n.NoMessage
}

func (p *dataHealthPage) issueAction(gtx layout.Context, view ui.View, issue application.HealthIssue, name string) layout.Widget {
	l := view.Language
	switch {
	case p.openAgentEvidence != nil && (issue.Kind == application.HealthKindMissingAgentPrice ||
		issue.Kind == application.HealthKindMissingAgentFX || issue.Reason == "agent_data_required"):
		target, valid := quoteHistoryFinding(issue, name)
		if !valid {
			return nil
		}
		button := p.issueButton(issue.ID)
		ready := p.request == nil && p.err == nil
		if ready && button.Clicked(gtx) {
			p.openAgentEvidence(target, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return returnMonthButton(view, button, i18n.AgentEvidenceOpen, nil, ready)
	case issue.Action == application.HealthActionInstrumentEditor && p.openInstrumentSource != nil:
		id, err := domain.ParseInstrumentID(issue.InstrumentID)
		if err != nil {
			return nil
		}
		button := p.issueButton(issue.ID)
		ready := p.request == nil && p.err == nil && (p.repair == nil || !p.repair.inProgress())
		if ready && button.Clicked(gtx) {
			p.openInstrumentSource(id, name, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return returnMonthButton(view, button, i18n.InstrumentBindingOpen, nil, ready)
	case issue.Executable && issue.Action == application.HealthActionRepair && p.previewQuoteRepair != nil:
		scope, valid := healthQuoteRepairScope(issue)
		if !valid {
			return nil
		}
		button := p.issueButton(issue.ID)
		ready := p.request == nil && p.err == nil && !p.repair.inProgress()
		if button.Clicked(gtx) && ready {
			p.previewQuoteRepair(scope, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return returnMonthButton(view, button, i18n.MarketPreviewTarget, nil, ready)
	case issue.Action == application.HealthActionManualEntry && p.openManual != nil:
		target, valid := healthManualTarget(issue, p.focus)
		if !valid {
			return nil
		}
		button := p.issueButton(issue.ID)
		ready := p.request == nil && p.err == nil && (p.repair == nil || !p.repair.inProgress())
		if button.Clicked(gtx) && ready {
			p.openManual(target, healthIssueFocus(issue, name, p.focus), button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return returnMonthButton(view, button, i18n.MarketManualAdd, nil, ready)
	case issue.Action == application.HealthActionProviderSettings && p.openSettings != nil:
		button := p.issueButton(issue.ID)
		ready := p.request == nil && p.err == nil
		if ready && button.Clicked(gtx) {
			p.openSettings(issue.Provider, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return returnMonthButton(view, button, i18n.HealthOpenSettings, nil, ready)
	case issue.Action == "account_value" && p.openAccount != nil:
		id, err := domain.ParseAccountID(issue.AccountID)
		if err != nil {
			return nil
		}
		button := p.issueButton(issue.ID)
		if button.Clicked(gtx) {
			p.openAccount(id, name, button)
			gtx.Execute(op.InvalidateCmd{})
		}
		return func(gtx layout.Context) layout.Dimensions {
			view.Focus.Watch(gtx, button)
			return view.Button(button, fmt.Sprintf(l.Text(i18n.HistoryOpenAccount), name))(gtx)
		}
	}
	return nil
}

func (p *dataHealthPage) issueButton(id string) *widget.Clickable {
	if p.issueActions == nil {
		p.issueActions = make(map[string]*widget.Clickable)
	}
	return portfolioButton(p.issueActions, id)
}

func quoteHistoryFinding(issue application.HealthIssue, label string) (marketQuoteHistoryTarget, bool) {
	found, valid := healthManualTarget(issue, healthFindingFocus{})
	focus := healthFindingFocus{from: issue.RangeStart, to: issue.RangeEnd, id: issue.ID, label: label}
	return marketQuoteHistoryTarget{instrument: found.instrumentID, name: label,
		pair: marketFXPair{found.base, found.quote}, finding: focus}, valid
}

func healthQuoteRepairScope(issue application.HealthIssue) (application.SyncRequest, bool) {
	if isSnapshotFinding(issue) {
		return application.SyncRequest{}, false
	}
	target, valid := healthManualTarget(issue, healthFindingFocus{})
	if !valid {
		return application.SyncRequest{}, false
	}
	if target.instrumentID != "" {
		return application.SyncRequest{Scope: application.SyncScopeInstrument, InstrumentID: target.instrumentID.String()}, true
	}
	return application.SyncRequest{Scope: application.SyncScopeFX, CurrencyA: target.base.String(), CurrencyB: target.quote.String()}, true
}
