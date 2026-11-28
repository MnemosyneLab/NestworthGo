package desktop

import (
	"context"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type assetCategorySheet struct {
	analysisSheet
	row     application.CategoryRow
	query   domain.AnalysisQuery
	kind    application.AnalysisCategoryType
	trigger event.Tag
	cancel  context.CancelFunc
	request <-chan historyResult[application.CategoryDetailResult]
	value   *application.CategoryDetailResult
	err     error
	links   []widget.Clickable
}

func (p *assetChangesPage) categoryButton(gtx layout.Context, view ui.View, row application.CategoryRow) layout.Dimensions {
	if p.categoryButtons == nil {
		p.categoryButtons = make(map[string]*widget.Clickable)
	}
	button := portfolioButton(p.categoryButtons, row.Key)
	view.Focus.Watch(gtx, button)
	if gtx.Enabled() && p.categoryFocus == button {
		p.categoryFocus = nil
		gtx.Execute(key.FocusCmd{Tag: button})
	}
	name := p.categoryName(view.Language, row.Key, row.AccountID, row.InstrumentID)
	if button.Clicked(gtx) {
		p.categoryDetail = &assetCategorySheet{analysisSheet: newAnalysisSheet(), row: row,
			query: p.current.query, kind: p.categoryType(), trigger: button}
		p.categoryDetail.modal = true
		p.readCategoryDetail(p.categoryDetail)
		gtx.Execute(op.InvalidateCmd{})
	}
	money := assetSignedMoney(view, row.Amount)
	return ui.Bleed(gtx, ui.Space12, view.ButtonOf(button, ui.ButtonSpec{Name: name + " · " + money, Variant: ui.ButtonGhost, Fill: true,
		Content: valueRow(view, name, money, "")}))
}

func (p *assetChangesPage) categoryName(l i18n.Language, categoryKey, accountID, instrumentID string) string {
	for _, id := range []string{accountID, instrumentID, categoryKey} {
		if name := p.refs.names[id]; name != "" {
			return name
		}
	}
	if categoryKey == domain.BucketCash {
		return l.Text(i18n.AccountCash)
	}
	return l.Text(i18n.OverviewEvidenceUnavailable)
}

func (p *assetChangesPage) readCategoryDetail(sheet *assetCategorySheet) {
	ctx, cancel := context.WithCancel(p.ctx)
	sheet.cancel, sheet.err = cancel, nil
	sheet.request = runHistoryRead(&p.workers, p.invalidate, func() (application.CategoryDetailResult, error) {
		return p.reader.CategoryDetail(ctx, sheet.query, sheet.kind, sheet.row.Key)
	})
}

func (p *assetChangesPage) closeCategoryDetail(sheet *assetCategorySheet) {
	sheet.cancel()
	p.categoryDetail, p.categoryFocus = nil, sheet.trigger
}

func (p *assetChangesPage) layoutCategorySheet(gtx layout.Context, view ui.View) {
	sheet := p.categoryDetail
	var focusedLink []event.Tag
	for i := range sheet.links {
		if gtx.Focused(&sheet.links[i]) {
			focusedLink = append(focusedLink, &sheet.links[i])
			break
		}
	}
	if sheet.dismissed(gtx, focusedLink...) {
		p.closeCategoryDetail(sheet)
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	select {
	case result := <-sheet.request:
		sheet.cancel()
		sheet.request, sheet.err = nil, result.err
		if result.err == nil {
			sheet.value = &result.value
			sheet.links = make([]widget.Clickable, len(result.value.ActivityRefs))
		}
	default:
	}
	if sheet.err != nil && sheet.retry.Clicked(gtx) {
		p.readCategoryDetail(sheet)
		gtx.Execute(key.FocusCmd{Tag: &sheet.close})
		gtx.Execute(op.InvalidateCmd{})
	}
	title := p.categoryName(view.Language, sheet.row.Key, sheet.row.AccountID, sheet.row.InstrumentID)
	sheet.layoutPanel(gtx, view, title, func(gtx layout.Context, view ui.View) layout.Dimensions {
		return assetDetailList(gtx, view, &sheet.list, title, p.categoryDetails(view, sheet))
	}, nil, true)
}

func (p *assetChangesPage) categoryDetails(view ui.View, sheet *assetCategorySheet) []layout.Widget {
	l := view.Language
	dateRange := wealthDay(view, sheet.query.From) + " – " + wealthDay(view, sheet.query.To)
	rows := []layout.Widget{view.Message(dateRange, view.Colors.SecondaryInk)}
	if sheet.request != nil {
		return append(rows, view.Message(l.Text(i18n.AssetLoading), view.Colors.SecondaryInk))
	}
	if sheet.err != nil {
		return append(rows, view.Message(l.Text(i18n.AssetFailed), view.Colors.ErrorInk), view.Button(&sheet.retry, l.Text(i18n.HistoryRetry)))
	}

	data := sheet.value
	if data == nil {
		return append(rows, view.Message(l.Text(i18n.AssetCategoryNoRecords), view.Colors.SecondaryInk))
	}
	rows = append(rows, assetDetailTotal(view, i18n.AssetCategoryTotal, sheet.row.Amount))
	rows = append(rows, assetDetailAvailability(view, data.AnalysisAvailability)...)
	if len(data.Children) > 0 {
		rows = append(rows, view.Body(ui.TextLabel, l.Text(i18n.AssetCategoryComponents), view.Colors.Ink))
		for _, item := range data.Children {
			label := p.categoryName(l, item.Key, item.AccountID, item.InstrumentID)
			amount := assetSignedMoney(view, item.Amount)
			rows = append(rows, labeledRow(view, label+" · "+amount, label, amount, view.Colors.Ink))
		}
	}
	rows = append(rows, view.Body(ui.TextLabel, l.Text(i18n.AssetCategoryRecords), view.Colors.Ink))
	if len(data.ActivityRefs) == 0 {
		return append(rows, view.Message(l.Text(i18n.AssetCategoryNoRecords), view.Colors.SecondaryInk))
	}
	for i, ref := range data.ActivityRefs {
		day, amount := wealthDay(view, ref.Date), assetSignedMoney(view, ref.Amount)
		if p.openHistory == nil {
			rows = append(rows, assetDetailRecord(view, day, amount, nil, false))
			continue
		}
		button := &sheet.links[i]
		action := view.ButtonOf(button, ui.ButtonSpec{
			Title: l.Text(i18n.ContributionOpenHistory), Description: day + " · " + amount, Variant: ui.ButtonLink, Size: ui.ButtonSmall,
		})
		record := assetDetailRecord(view, day, amount, action, false)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			if button.Clicked(gtx) {
				p.closeCategoryDetail(sheet)
				p.openHistory(history.Filters{From: ref.Date, To: ref.Date, Account: domain.AccountID(ref.AccountID),
					Instrument: domain.InstrumentID(ref.InstrumentID)}, domain.ActivityID(ref.ActivityID), sheet.trigger)
				gtx.Execute(op.InvalidateCmd{})
			}
			return record(gtx)
		})
	}
	return rows
}
