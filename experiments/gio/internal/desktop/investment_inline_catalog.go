package desktop

import (
	"errors"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func (f *accountInvestment) canCreateInlineInstrument(d *accountInvestmentDraft) bool {
	return f.catalogHost != nil && f.catalogHost.catalog.ledger != nil && d.account.ID != "" &&
		d.sources != nil && d.custody == nil && d.adjustment == nil && d.link == nil &&
		(d.kind == domain.ActivityBuy || d.kind == domain.ActivityPositionTransfer)
}

func (f *accountInvestment) inlineInstrumentAction(gtx layout.Context, view ui.View) layout.Dimensions {
	d := f.draft
	if d.focusCreate && gtx.Enabled() {
		d.focusCreate = false
		gtx.Execute(key.FocusCmd{Tag: &d.createInstrument})
	}
	if d.previewing != nil {
		gtx = gtx.Disabled()
	}
	if d.createInstrument.Clicked(gtx) && d.inlineCatalog == nil {
		d.quote.stop()
		d.inlineCatalog = newPortfolioCatalogDraft(domain.Instrument{QuoteCurrency: d.account.DefaultCurrency}, &d.createInstrument)
		d.inlineCatalog.focusName = true
		view.RestorePageScroll(0)
		gtx.Execute(op.InvalidateCmd{})
	}
	return view.Button(&d.createInstrument, view.Language.Text(i18n.PortfolioCatalogAdd))(gtx)
}

func (d *accountInvestmentDraft) retireInlineCatalog() {
	if d.inlineCatalog != nil {
		d.inlineCatalog.config.retireReads()
		d.inlineCatalog = nil
	}
}

func (f *accountInvestment) cancelInlineCatalog(gtx layout.Context) {
	d := f.draft
	if d.inlinePending != nil {
		return
	}
	d.retireInlineCatalog()
	d.focusCreate = true
	viewFocus := &d.createInstrument
	gtx.Execute(key.FocusCmd{Tag: viewFocus})
	gtx.Execute(op.InvalidateCmd{})
}

// The same catalog editor owns field types, provider routing, source rules,
// identity conversion, lookup and metal evidence as Investment Assets. The
// outer trade retains its draft while the separate directory write is reviewed
// and submitted. Only its returned ID is selected after authoritative reread.
func (f *accountInvestment) layoutInlineCatalog(gtx layout.Context, view ui.View, run investmentRuntime) layout.Dimensions {
	d := f.draft
	catalog, l := d.inlineCatalog, view.Language
	catalog.config.poll()
	if d.inlinePending == nil && catalog.cancel.Clicked(gtx) {
		f.cancelInlineCatalog(gtx)
		view.RestorePageScroll(0)
		return layout.Dimensions{}
	}
	busy := d.inlinePending != nil
	if catalog.focusName && !busy && gtx.Enabled() {
		catalog.focusName = false
		catalog.fields[portfolioInstrumentName].Focus(gtx)
		view.RestorePageScroll(0)
	}
	origin := view.Origin
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fieldPosition(gtx, &origin, tradeTitle(view, i18n.PortfolioCatalogAdd))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fieldPosition(gtx, &origin, view.Message(l.Text(i18n.LedgerInlineInstrumentHelp), view.Colors.SecondaryInk))
		}),
	}
	if catalog.issue != i18n.NoMessage && catalog.issue != i18n.PortfolioCatalogNameRequired {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fieldPosition(gtx, &origin, view.Message(l.Text(catalog.issue), view.Colors.ErrorInk))
		}))
	}
	rows = append(rows,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if busy {
				gtx = gtx.Disabled()
			}
			view.Origin = origin
			return f.catalogHost.layoutCatalogEditor(gtx, view, catalog)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if busy {
				gtx = gtx.Disabled()
			}
			label := i18n.PortfolioCatalogAdd
			if busy {
				label = i18n.SettingsPending
			}
			if !busy && catalog.save.Clicked(gtx) {
				input := catalog.createInput()
				catalog.issue = i18n.NoMessage
				catalog.config.retireReads()
				service := f.catalogHost.catalog.ledger
				d.inlinePending = runHistoryRead(run.workers, run.invalidate, func() (domain.Instrument, error) {
					return service.CreateInstrument(run.ctx, input)
				})
				gtx = gtx.Disabled()
				label = i18n.SettingsPending
			}
			return layout.Flex{Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Rigid(view.Button(&catalog.cancel, l.Text(i18n.InstitutionsCancel))),
				layout.Rigid(view.PrimaryButton(&catalog.save, l.Text(label))))
		}),
	)
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space8)}.Layout(gtx, rows...)
}

func (f *accountInvestment) pollInlineCatalog(run investmentRuntime) {
	d := f.draft
	select {
	case result := <-d.inlinePending:
		d.inlinePending = nil
		if result.err != nil || result.value.ID == "" {
			d.inlineCatalog.issue = i18n.PortfolioCatalogWriteFailed
			var problem *domain.Error
			if errors.As(result.err, &problem) && problem.Code == domain.ErrValidation {
				d.inlineCatalog.issue = catalogInstrumentValidation(problem.Field)
				d.inlineCatalog.focusName = d.inlineCatalog.issue == i18n.PortfolioCatalogNameRequired
			}
			return
		}
		d.pendingInstrument = result.value.ID
		d.retireInlineCatalog()
		f.loadSources(run)
	default:
	}
}

func (d *accountInvestmentDraft) selectCreatedInstrument() bool {
	if d.pendingInstrument == "" || d.sources == nil {
		return false
	}
	id := d.pendingInstrument
	d.pendingInstrument = ""
	for _, instrument := range d.sources.Instruments {
		if instrument.ID == id {
			d.chooseInstrument(id)
			d.focusInput = true
			return true
		}
	}
	d.chooseInstrument("")
	d.problem = i18n.BuyInstrumentUnavailable
	d.focusInput = true
	return true
}
