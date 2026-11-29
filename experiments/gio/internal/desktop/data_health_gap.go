package desktop

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
)

func healthIssueFocus(issue application.HealthIssue, label string, parent healthFindingFocus) healthFindingFocus {
	focus := healthFindingFocus{
		id: issue.ID, kind: issue.Kind, action: issue.Action, reason: issue.Reason, provider: issue.Provider,
		account: issue.AccountID, instrument: issue.InstrumentID, currencyA: issue.CurrencyA, currencyB: issue.CurrencyB,
		label: label, from: issue.RangeStart, to: issue.RangeEnd,
	}
	if from, to, ok := snapshotWindow(issue, parent); ok {
		focus.from, focus.to = from, to
	}
	return focus
}

func (p *dataHealthPage) gapAction(gtx layout.Context, view ui.View, issue application.HealthIssue, label string) layout.Widget {
	if p.viewGap == nil || isSnapshotFinding(issue) || issue.Action == application.HealthActionProviderSettings {
		return nil
	}
	if _, valid := healthManualTarget(issue, healthFindingFocus{}); !valid {
		return nil
	}
	if p.gapActions == nil {
		p.gapActions = make(map[string]*widget.Clickable)
	}
	button := portfolioButton(p.gapActions, issue.ID)
	ready := p.request == nil && p.err == nil
	if button.Clicked(gtx) && ready {
		p.viewGap(healthIssueFocus(issue, label, p.focus), button)
		gtx.Execute(op.InvalidateCmd{})
	}
	return returnMonthButton(view, button, i18n.HealthViewGap, nil, ready)
}

func layoutMarketFindingContext(gtx layout.Context, view ui.View, finding healthFindingFocus) layout.Dimensions {
	l := view.Language
	var rows []ui.ColumnChild
	if finding.kind != "" && finding.label != "" {
		rows = append(rows, ui.Rigid(view.Body(ui.TextLabel, finding.label, view.Colors.Ink)))
	}
	if finding.from != "" {
		window := healthDateRange(view, finding.from, finding.to)
		label := fmt.Sprintf(l.Text(i18n.MarketFindingWindow), window)
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, label, view.Colors.SecondaryInk)))
	}
	if reason := healthReason(finding.reason); reason != i18n.NoMessage {
		rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(reason), view.Colors.SecondaryInk)))
	}
	return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
}
