package desktop

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/shopspring/decimal"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const (
	wealthCaptureDateWidth          = 210
	wealthCaptureInlineRefreshWidth = 470
)

func (p *wealthHistoryPage) layoutWealthTabs(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	comparing := p.accounts.draft.mode != wealthSingleDay
	accessibility.RegisterPageActivate(gtx, &p.allocationTab, func() {
		if p.lens != wealthAllocationLens {
			p.returnToAllocation(view)
			gtx.Execute(op.InvalidateCmd{})
		}
	})
	accessibility.RegisterPageActivate(gtx, &p.accountsTab, func() {
		if p.lens != wealthAccountsLens {
			p.selectEndpointLens(wealthAccountsLens)
			gtx.Execute(op.InvalidateCmd{})
		}
	})
	accessibility.RegisterPageActivate(gtx, &p.trendTab, func() {
		if p.lens != wealthTrendLens {
			p.selectTrend()
			gtx.Execute(op.InvalidateCmd{})
		}
	})
	if comparing {
		accessibility.RegisterPageActivate(gtx, &p.changeTab, func() {
			if p.lens != wealthChangeLens {
				p.selectEndpointLens(wealthChangeLens)
				gtx.Execute(op.InvalidateCmd{})
			}
		})
	}
	allocationLabel := i18n.WealthAllocationTab
	if comparing {
		allocationLabel = i18n.WealthAllocationCompare
	}
	type tab struct {
		button   *widget.Clickable
		label    i18n.MessageID
		selected bool
	}
	tabs := []tab{
		{&p.allocationTab, allocationLabel, p.lens == wealthAllocationLens},
		{&p.accountsTab, i18n.WealthAccountTab, p.lens == wealthAccountsLens},
		{&p.trendTab, i18n.WealthTrendTab, p.lens == wealthTrendLens},
	}
	if comparing {
		tabs = append([]tab{{&p.changeTab, i18n.WealthChangeTab, p.lens == wealthChangeLens}}, tabs...)
	}
	return view.TabTrack(gtx, len(tabs), func(gtx layout.Context, index int) layout.Dimensions {
		t := tabs[index]
		return view.TabSegment(t.button, l.Text(t.label), t.selected)(gtx)
	})
}

const wealthSummaryBeforeLensWidth = 900

func (p *wealthHistoryPage) layoutWealthAccounts(gtx layout.Context, view ui.View, now time.Time) layout.Dimensions {
	p.updateAccounts()
	a, l := &p.accounts, view.Language
	if a.category.active {
		if p.allocation.back.Clicked(gtx) {
			p.returnToAllocation(view)
			gtx.Execute(op.InvalidateCmd{})
		} else if p.allocation.clear.Clicked(gtx) {
			a.category = wealthAllocationFilter{}
			a.list.Position = layout.Position{}
			p.allocation.focus, p.allocation.restore = nil, nil
			gtx.Execute(key.FocusCmd{Tag: &p.accountsTab})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for index := range a.modes {
		accessibility.RegisterPageActivate(gtx, &a.modes[index], func() {
			dates := a.draft
			dates.mode = wealthAccountMode(index)
			p.selectAccountDates(dates, now)
			gtx.Execute(op.InvalidateCmd{})
		})
		if a.modes[index].Clicked(gtx) {
			dates := a.draft
			dates.mode = wealthAccountMode(index)
			p.selectAccountDates(dates, now)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if a.draft.mode == wealthCompareDate {
		accessibility.RegisterPageActivate(gtx, &a.swap, func() {
			dates := a.draft
			dates.from, dates.to = dates.to, dates.from
			p.selectAccountDates(dates, now)
			gtx.Execute(op.InvalidateCmd{})
		})
	}
	if a.draft.mode == wealthCompareDate && a.swap.Clicked(gtx) {
		dates := a.draft
		dates.from, dates.to = dates.to, dates.from
		p.selectAccountDates(dates, now)
		gtx.Execute(op.InvalidateCmd{})
	}
	valid := p.validAccountDates(a.draft, now)
	if a.reload.Clicked(gtx) && valid && a.request == nil {
		p.readAccounts(a.draft)
		gtx.Execute(op.InvalidateCmd{})
	}
	width := gtx.Constraints.Max.X
	last := p.origin.lastClosed(now).Format(time.DateOnly)
	controls := ui.Place(gtx, view, image.Point{}, width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
			padding := gtx.Dp(ui.Space20)
			view.Origin = view.Origin.Add(image.Pt(padding, padding))
			return p.layoutWealthCaptureControls(gtx, view, now, last)
		})
	})
	offset := controls.Size.Y + gtx.Dp(ui.Space12)
	body := ui.Place(gtx, view, image.Pt(0, offset), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		var rows []ui.ColumnChild
		// Wails places the concise single-date summary before its lenses.
		// Keep tabs within reach before the potentially tall comparison
		// summary, and on narrower windows where controls already wrap.
		lens := ui.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutWealthTabs(gtx, view) })
		summaryFirst := width >= gtx.Dp(wealthSummaryBeforeLensWidth) && a.draft.mode == wealthSingleDay
		if !summaryFirst {
			rows = append(rows, lens)
		}
		result := a.visibleCapture()
		if !p.validAccountDates(a.draft, now) {
			result = nil
		}
		if a.err != nil {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.WealthAccountFailed), view.Colors.ErrorInk)))
			if result != nil {
				rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.WealthHistoryRetained), view.Colors.SecondaryInk)))
			}
		}
		if result != nil {
			if captured, err := time.Parse(time.RFC3339Nano, result.CapturedAt); err == nil {
				note := valuationReadTime(view, captured) + " · " + l.Text(i18n.WealthCaptureRefreshHint)
				rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, note, view.Colors.SecondaryInk)))
			}
			rows = append(rows, p.wealthAccountSummary(view, result)...)
			if result.Reconciliation != nil {
				rows = append(rows, ui.Rigid(p.reconciliationSummary(view, result)))
			}
		}
		if summaryFirst {
			rows = append(rows, lens)
		}
		if result != nil {
			switch p.lens {
			case wealthAllocationLens:
				rows = append(rows, p.allocationRows(gtx, view, *result)...)
			case wealthChangeLens:
				rows = append(rows, p.changeRows(gtx, view, result)...)
			default:
				if a.category.active {
					name := wealthAllocationName(l, a.category.key, a.category.currency)
					rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.WealthAllocationFilter), name), view.Colors.Ink)),
						ui.Rigid(func(gtx layout.Context) layout.Dimensions {
							if p.allocation.focusAccounts && gtx.Enabled() {
								p.allocation.focusAccounts = false
								gtx.Execute(key.FocusCmd{Tag: &p.allocation.clear})
							}
							buttons := []layout.Widget{
								returnMonthButton(view, &p.allocation.clear, i18n.WealthAllocationClearFilter, nil, true),
								returnMonthButton(view, &p.allocation.back, i18n.WealthAllocationBack, nil, true),
							}
							return (ui.Wrap{Gap: 8}).Layout(gtx, len(buttons), func(gtx layout.Context, index int) layout.Dimensions {
								return buttons[index](gtx)
							})
						}))
				}
				rows = append(rows, p.accountRows(gtx, view, result)...)
			}
		}
		return (ui.Column{Gap: 10, MinFill: 310}).Layout(gtx, rows...)
	})
	return layout.Dimensions{Size: image.Pt(width, offset+body.Size.Y)}
}

func (p *wealthHistoryPage) layoutWealthCaptureControls(gtx layout.Context, view ui.View, now time.Time, last string) layout.Dimensions {
	a, l := &p.accounts, view.Language
	width, gap := gtx.Constraints.Max.X, gtx.Dp(ui.Space8)
	labels := [...]i18n.MessageID{i18n.WealthAccountSingle, i18n.WealthAccountCompareDate, i18n.WealthAccountCompareCurrent}
	modes := view.TabTrack(gtx, len(labels), func(gtx layout.Context, index int) layout.Dimensions {
		view.Focus.Watch(gtx, &a.modes[index])
		return view.TabSegment(&a.modes[index], l.Text(labels[index]), a.draft.mode == wealthAccountMode(index))(gtx)
	})
	label := i18n.WealthAccountCapture
	if p.lens == wealthAllocationLens {
		label = i18n.WealthAllocationCapture
	}
	switch {
	case a.request != nil:
		label = i18n.WealthAccountLoading
	case a.err != nil:
		label = i18n.HistoryRetry
	case a.visibleCapture() != nil:
		label = i18n.WealthRefreshDate
		if a.draft.mode != wealthSingleDay {
			label = i18n.WealthRefreshComparison
		}
	}
	reload := returnMonthButton(view, &a.reload, label, nil, p.validAccountDates(a.draft, now) && a.request == nil)
	inlineReload := a.draft.mode == wealthSingleDay && width >= gtx.Dp(wealthCaptureInlineRefreshWidth)
	offset := modes.Size.Y + gap
	dates := ui.Place(gtx, view, image.Pt(0, offset), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		options := ui.DateOptions{Today: last, Min: p.origin.first, Max: last, Format: view.DateFormat, WeekStart: time.Monday}
		if view.WeekStart == "sunday" {
			options.WeekStart = time.Sunday
		}
		label := i18n.WealthAccountDateA
		if a.draft.mode == wealthSingleDay {
			label = i18n.WealthAccountDate
		}
		fields := []analysisFilterField{analysisDate(&a.earlier, label, options, a.draft.from, func(value string) {
			dates := a.draft
			dates.from = value
			p.selectAccountDates(dates, now)
			gtx.Execute(op.InvalidateCmd{})
		})}
		if a.draft.mode == wealthCompareDate {
			fields = append(fields, analysisDate(&a.later, i18n.WealthAccountDateB, options, a.draft.to, func(value string) {
				dates := a.draft
				dates.to = value
				p.selectAccountDates(dates, now)
				gtx.Execute(op.InvalidateCmd{})
			}))
		} else if a.draft.mode == wealthCompareCurrent {
			fields = append(fields, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return (ui.Column{Gap: ui.Space4}).Layout(gtx,
					ui.Rigid(view.Body(ui.TextCaptionStrong, l.Text(i18n.WealthAccountDateB), view.Colors.SecondaryInk)),
					ui.Rigid(func(gtx layout.Context) layout.Dimensions {
						return view.Badge(gtx, ui.BadgeNeutral, l.Text(i18n.WealthCapturedCurrent))
					}))
			})
		}
		if a.draft.mode == wealthSingleDay {
			arrows := p.wealthCaptureShortcutWidgets(view, now)
			// Date arrows stay beside their date in both wide and narrow layouts;
			// the refresh action shares the row only when there's enough space.
			const arrowWidth = 32
			dateWidth := min(gtx.Dp(wealthCaptureDateWidth), max(gtx.Dp(100), width-gtx.Dp(2*arrowWidth+16)))
			dateRow := func(g layout.Context) layout.Dimensions {
				leftWidth := g.Dp(arrowWidth)
				return layout.Flex{Alignment: layout.End, Gap: g.Dp(ui.Space4)}.Layout(g,
					layout.Rigid(func(g layout.Context) layout.Dimensions {
						g.Constraints.Min.X, g.Constraints.Max.X = leftWidth, leftWidth
						return arrows[0](g)
					}),
					layout.Rigid(func(g layout.Context) layout.Dimensions {
						g.Constraints.Min.X, g.Constraints.Max.X = dateWidth, dateWidth
						v := view
						v.Origin.X += leftWidth + g.Dp(ui.Space4)
						return fields[0](g, v)
					}),
					layout.Rigid(func(g layout.Context) layout.Dimensions {
						g.Constraints.Min.X, g.Constraints.Max.X = leftWidth, leftWidth
						return arrows[1](g)
					}))
			}
			if inlineReload {
				return layout.Flex{Alignment: layout.End, Gap: gtx.Dp(ui.Space8)}.Layout(gtx, layout.Rigid(dateRow),
					layout.Flexed(1, func(g layout.Context) layout.Dimensions { return layout.E.Layout(g, reload) }))
			}
			return dateRow(gtx)
		}
		const dateGap = ui.Space8
		dateWidth := len(fields)*gtx.Dp(wealthCaptureDateWidth) + (len(fields)-1)*gtx.Dp(dateGap)
		return ui.Place(gtx, view, image.Point{}, min(width, dateWidth), func(gtx layout.Context, view ui.View) layout.Dimensions {
			return (ui.Grid{MinColumn: wealthCaptureDateWidth, MaxColumns: 2, Gap: dateGap}).Layout(gtx, view, len(fields),
				func(gtx layout.Context, view ui.View, index int) layout.Dimensions { return fields[index](gtx, view) })
		})
	})
	offset += dates.Size.Y + gap
	shortcuts := ui.Place(gtx, view, image.Pt(0, offset), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		var actions []layout.Widget
		if a.draft.mode == wealthCompareDate {
			actions = append(actions, returnMonthButton(view, &a.swap, i18n.WealthAccountSwap, nil, a.draft.from != a.draft.to))
		}
		if !inlineReload {
			actions = append(actions, reload)
		}
		return p.layoutWealthCaptureShortcuts(gtx, view, now, actions...)
	})
	offset += shortcuts.Size.Y + gap
	availability := fmt.Sprintf(l.Text(i18n.WealthAccountAvailableDates), healthDateRange(view, p.origin.first, last), p.origin.location)
	availability += " · " + l.Text(i18n.WealthCaptureReadOnly)
	if a.draft.mode != wealthSingleDay {
		availability += " · " + l.Text(i18n.WealthAccountDelta)
	}
	note := ui.Place(gtx, view, image.Pt(0, offset), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.Body(ui.TextCaption, availability, view.Colors.SecondaryInk)(gtx)
	})
	return layout.Dimensions{Size: image.Pt(width, offset+note.Size.Y)}
}

func wealthEndpointLabel(l i18n.Language, view ui.View, endpoint application.HistoricalOverviewState, index int) string {
	date := wealthDay(view, endpoint.Date)
	if endpoint.Current {
		date = l.Text(i18n.WealthAccountCurrent)
	}
	if index == 0 {
		return l.Text(i18n.WealthAccountSideA) + " · " + date
	}
	return l.Text(i18n.WealthAccountSideB) + " · " + date
}

func (p *wealthHistoryPage) accountRows(gtx layout.Context, view ui.View, result *application.HistoricalOverviewResult) []ui.ColumnChild {
	a := &p.accounts
	l := view.Language
	var rows []ui.ColumnChild
	if result.Right != nil {
		if a.changes.Clicked(gtx) {
			a.changesOnly = !a.changesOnly
			a.list.Position = layout.Position{}
			gtx.Execute(op.InvalidateCmd{})
		}
		change := l.Text(i18n.OverviewNoValue)
		if result.Change != nil && result.Left.Currency == result.Right.Currency {
			change = wealthExactMoney(view, result.Change.NetWorth, result.Left.Currency, false, true)
		}
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.WealthAccountNetChange)+" · "+change, view.Colors.Ink)),
			ui.Rigid(analysisToggle(view, &a.changes, l.Text(i18n.WealthAccountChanges), a.changesOnly)))
	}
	if a.expanded == nil {
		a.expanded = make(map[string]bool)
		a.toggles = make(map[string]*widget.Clickable)
	}
	var visible []application.HistoricalOverviewRow
	accounts := make(map[string]bool)
	matched := make(map[string]bool)
	if a.category.active {
		for _, row := range result.Rows {
			if row.ParentKey != "" && a.category.matches(row) {
				matched[row.ParentKey] = true
			}
		}
	}
	for _, row := range result.Rows {
		if row.Kind == "account" && (result.Right == nil || !a.changesOnly || row.Changed) &&
			(!a.category.active || matched[row.Key]) {
			accounts[row.Key] = true
		}
	}
	for _, row := range result.Rows {
		if accounts[row.Key] || accounts[row.ParentKey] && a.expanded[row.ParentKey] && a.category.matches(row) {
			visible = append(visible, row)
		}
	}
	if len(visible) == 0 {
		return append(rows, ui.Rigid(view.Message(l.Text(i18n.WealthAccountEmpty), view.Colors.SecondaryInk)))
	}
	return append(rows, ui.Fill(func(gtx layout.Context) layout.Dimensions {
		return analysisResultList(gtx, view, &a.list, l.Text(i18n.WealthAccountTab), len(visible), func(gtx layout.Context, index int) layout.Dimensions {
			return p.accountRow(gtx, view, result, visible[index], true)
		})
	}))
}

func wealthRowName(l i18n.Language, row application.HistoricalOverviewRow) string {
	name := row.Name
	if row.Kind == "balance" {
		name = l.Text(i18n.WealthAccountBalance)
	}
	if row.Kind == "cash" {
		name = l.Text(i18n.AccountCash) + " · " + name
	}
	if name == "" || name == row.HoldingID || name == row.AccountID || name == row.Key && row.Kind != "account" {
		name = l.Text(i18n.OverviewEvidenceUnavailable)
	}
	return name
}

func (p *wealthHistoryPage) accountRow(gtx layout.Context, view ui.View, result *application.HistoricalOverviewResult, row application.HistoricalOverviewRow, canExpand bool) layout.Dimensions {
	a, l := &p.accounts, view.Language
	name := wealthRowName(l, row)
	controls := []ui.ColumnChild{}
	if canExpand && row.Kind == "account" {
		button := portfolioButton(a.toggles, row.Key)
		if button.Clicked(gtx) {
			a.expanded[row.Key] = !a.expanded[row.Key]
			gtx.Execute(op.InvalidateCmd{})
		}
		controls = append(controls, ui.Rigid(view.ButtonOf(button, ui.ButtonSpec{
			Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Title: name,
			Description: l.Text(i18n.WealthAccountComponents), Toggle: true, Selected: a.expanded[row.Key],
		})))
	}
	detailLabel := name
	if canExpand && row.Kind == "account" {
		detailLabel = l.Text(i18n.WealthRowDetails)
	}
	controls = append(controls, ui.Rigid(p.wealthDetailButton(view, result, row, detailLabel)))
	liability := row.Role == string(domain.RoleLiability)
	sides := []layout.Widget{wealthEndpointCell(view, l.Text(i18n.WealthAccountSideA), result.Left.Currency, row.Left, liability, false)}
	if result.Right != nil {
		sides = append(sides, wealthEndpointCell(view, l.Text(i18n.WealthAccountSideB), result.Right.Currency, row.Right, liability, false))
		delta := l.Text(i18n.WealthAccountIncomparable)
		if row.Left != nil && row.Right != nil && result.Left.Currency == result.Right.Currency {
			if amount := wealthRowDelta(row); amount != nil {
				delta = wealthExactMoney(view, amount, result.Left.Currency, liability, true)
			}
		}
		sides = append(sides, view.Message(l.Text(i18n.WealthAccountDelta)+" · "+delta, view.Colors.Ink))
	}
	controls = append(controls, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		return (ui.Grid{MinColumn: 165, MaxColumns: 3, Gap: 8}).Layout(gtx, view, len(sides),
			func(gtx layout.Context, _ ui.View, index int) layout.Dimensions { return sides[index](gtx) })
	}))
	inset := layout.UniformInset(10)
	if row.ParentKey != "" {
		inset.Left = 24
	}
	return view.Card(gtx, func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return (ui.Column{Gap: 6}).Layout(gtx, controls...)
		})
	})
}

func wealthEndpointCell(view ui.View, side, currency string, cell *application.HistoricalOverviewCell, liability, detailedEvidence bool) layout.Widget {
	l := view.Language
	if cell == nil {
		return view.Message(side+" · "+l.Text(i18n.WealthAccountAbsent), view.Colors.SecondaryInk)
	}
	base := wealthExactMoney(view, cell.BaseAmount, currency, liability, false)
	switch {
	case cell.DisplayValuation.Total != nil:
		base = valuationMoney(view, *cell.DisplayValuation.Total, liability)
	case cell.DisplayValuation.KnownSubtotal != nil:
		base = l.Text(i18n.OverviewKnownSubtotal) + " · " + valuationMoney(view, *cell.DisplayValuation.KnownSubtotal, liability)
	}
	rows := []ui.ColumnChild{ui.Rigid(view.Message(side+" · "+base, view.Colors.Ink))}
	if cell.NativeAmount != nil && cell.Currency != currency {
		native := wealthExactMoney(view, cell.NativeAmount, cell.Currency, liability, false)
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.AnalysisNative)+" · "+native, view.Colors.SecondaryInk)))
	}
	if cell.Quantity != nil {
		rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.AccountQuantity), portfolioDecimal(view, *cell.Quantity)), view.Colors.SecondaryInk)))
	}
	var statuses []string
	if !cell.Included {
		statuses = append(statuses, l.Text(i18n.WealthAccountExcluded))
	}
	if !cell.Complete {
		statuses = append(statuses, l.Text(i18n.OverviewIncomplete))
	}
	if cell.Status == "archived" {
		statuses = append(statuses, l.Text(i18n.DirectoryArchived))
	}
	if len(statuses) > 0 {
		rows = append(rows, ui.Rigid(view.Message(strings.Join(statuses, " · "), view.Colors.SecondaryInk)))
	}
	for _, missing := range cell.MissingDetails {
		if message, known := overviewMissing[domain.MissingInputKind(missing.Kind)]; known {
			parts := []string{l.Text(message)}
			if missing.BaseCurrency != "" && missing.QuoteCurrency != "" {
				parts = append(parts, missing.BaseCurrency+" / "+missing.QuoteCurrency)
			}
			if missing.Source != "" {
				parts = append(parts, marketSourceLabel(l, domain.QuoteSourceKind(missing.Source)))
			}
			rows = append(rows, ui.Rigid(view.Message(strings.Join(parts, " · "), view.Colors.SecondaryInk)))
		}
	}
	for _, evidence := range []*application.HistoricalOverviewEvidence{cell.Price, cell.FX} {
		if evidence == nil {
			continue
		}
		if detailedEvidence {
			for _, line := range wealthEndpointQuoteDetails(view, *evidence) {
				rows = append(rows, ui.Rigid(view.Message(line, view.Colors.SecondaryInk)))
			}
		} else {
			rows = append(rows, ui.Rigid(view.Message(wealthEndpointQuote(view, *evidence), view.Colors.SecondaryInk)))
		}
	}
	return func(gtx layout.Context) layout.Dimensions { return (ui.Column{Gap: 4}).Layout(gtx, rows...) }
}

func wealthEndpointQuote(view ui.View, quote application.HistoricalOverviewEvidence) string {
	at, _ := time.Parse(time.RFC3339Nano, quote.EffectiveAt)
	source := domain.QuoteSourceKind(quote.Source)
	key := quote.SourceKey
	if source == domain.QuoteSourceAgent || key == quote.Source {
		key = ""
	}
	label := marketSourceLabel(view.Language, source) + portfolioQuoteStamp(view, key, quote.MarketDate, at)
	if value := wealthEndpointQuoteValue(view, quote); value != "" {
		label = value + " · " + label
	}
	return label
}

func wealthEndpointQuoteValue(view ui.View, quote application.HistoricalOverviewEvidence) string {
	if quote.Value == nil {
		return ""
	}
	value := portfolioDecimal(view, *quote.Value)
	if quote.BaseCurrency != "" && quote.QuoteCurrency != "" {
		return fmt.Sprintf(view.Language.Text(i18n.WealthAccountRate), quote.BaseCurrency, value, quote.QuoteCurrency)
	}
	if quote.Currency != "" {
		return quote.Currency + " " + value
	}
	return value
}

func wealthExactMoney(view ui.View, value *string, currency string, liability, delta bool) string {
	if value == nil {
		return view.Language.Text(i18n.OverviewNoValue)
	}
	amount := *value
	if delta {
		parsed, err := decimal.NewFromString(amount)
		if liability && err == nil {
			parsed = parsed.Neg()
			amount = parsed.String()
		}
		formatted := valuationMoney(view, domain.MoneyView{Currency: domain.CurrencyCode(currency), Amount: amount}, false)
		if err == nil && parsed.IsPositive() {
			return "+" + formatted
		}
		return formatted
	}
	return valuationMoney(view, domain.MoneyView{Currency: domain.CurrencyCode(currency), Amount: amount}, liability)
}
