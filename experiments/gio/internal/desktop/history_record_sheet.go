package desktop

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type historyRecordSheet struct {
	trigger, trade widget.Clickable
	actions        [len(cashMovementLabels)]widget.Clickable
	sheet          analysisSheet
	overlay        ui.Overlay
	open           bool
	restoreFocus   bool
	reviewedCash   *cashMovementDraft
}

func (s *shell) historyRecordOpen() bool {
	return s.activeRoute() == historyRoute && s.historyPage != nil && s.historyPage.record.open
}

func (p *historyPage) canRecord() bool {
	return p != nil && p.cashMovements != nil && p.reads != nil && p.reads.detail == nil
}

func (p *historyPage) updateRecordTrigger(gtx layout.Context) {
	if !p.canRecord() || p.record.open || !p.record.trigger.Clicked(gtx) {
		return
	}
	p.openRecord()
}

func (p *historyPage) openRecord() {
	if !p.canRecord() || p.record.open {
		return
	}
	p.record.open = true
	p.record.sheet = newAnalysisSheet()
	p.record.reviewedCash = nil
	p.record.sheet.width, p.record.sheet.modal = 576, true
	p.cashMovements.start(history.CashContribution)
	// Opening the sheet focuses Close. A later account read must not steal focus.
	p.cashMovements.draft.focusAmount = false
}

func (p *historyPage) layoutRecordTrigger(gtx layout.Context, view ui.View) layout.Dimensions {
	if p.record.restoreFocus && gtx.Enabled() {
		p.record.restoreFocus = false
		gtx.Execute(key.FocusCmd{Tag: &p.record.trigger})
	}
	if p.canRecord() && !p.record.open {
		accessibility.RegisterPageFullActivate(gtx, &p.record.trigger, p.openRecord)
	}
	return view.PrimaryButton(&p.record.trigger, view.Language.Text(i18n.HistoryRecordChange))(gtx)
}

func (p *historyPage) closeRecord() {
	p.record.open = false
	p.record.reviewedCash = nil
	p.record.overlay = ui.Overlay{}
	if p.cashMovements.draft != nil {
		p.cashMovements.discard()
	}
	if p.investment != nil {
		if p.investment.draft != nil {
			p.investment.draft.quote.stop()
			p.investment.draft.retireInlineCatalog()
		}
		p.investment.draft, p.investment.restore = nil, nil
	}
}

func (p *historyPage) recordPosted(activity domain.Activity, notice i18n.MessageID, focus event.Tag) {
	if p.record.open {
		p.closeRecord()
		focus = &p.record.trigger
	}
	p.showPosted(activity, notice, focus)
}

func (p *historyPage) layoutRecord(gtx layout.Context, view ui.View) {
	r := &p.record
	cash, investments := p.cashMovements, p.investment
	view.Overlay = &r.overlay
	r.overlay.BeginFrame(gtx)
	canClose := !cash.writing() && !investments.unresolved()
	if r.overlay.Trigger == nil {
		dismiss := r.sheet.dismissed(gtx)
		for {
			e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			dismiss = dismiss || e.(key.Event).State == key.Press
		}
		if dismiss && canClose {
			if investments != nil && investments.draft != nil && investments.draft.inlineCatalog != nil {
				investments.draft.inlineCatalog.cancel.Click()
				gtx.Execute(op.InvalidateCmd{})
			} else {
				p.dismissRecord(gtx)
				return
			}
		}
	}
	// Reveal the newly generated review underneath the frozen form. This
	// makes the review and its explicit confirmation reachable even when the
	// draft is taller than the viewport, without hiding the preceding fields.
	reviewing := cash.draft != nil && cash.draft.review != nil
	if reviewing && canClose && !cash.draft.uncertain && r.overlay.Trigger == nil {
		// All original draft controls are now frozen. Keep both Tab
		// boundaries inside the live review: Close through Confirm.
		catalogSheetWrapFocus(gtx, &r.sheet.close, &cash.draft.post)
	}
	r.sheet.list.ScrollToEnd = false
	if reviewing && r.reviewedCash != cash.draft {
		r.reviewedCash = cash.draft
		r.sheet.list.ScrollToEnd = true
		r.sheet.list.Position.BeforeEnd = false
	} else if !reviewing && r.reviewedCash != nil {
		r.reviewedCash = nil
		r.sheet.list.Position = layout.Position{}
	}
	title := view.Language.Text(i18n.HistoryRecordChange)
	r.sheet.layoutPanel(gtx, view, title, func(gtx layout.Context, v ui.View) layout.Dimensions {
		bounds := image.Rectangle{Min: v.Origin, Max: v.Origin.Add(gtx.Constraints.Max)}
		v = v.WithScrollAnchors(&r.sheet.list)
		r.overlay.ScrollOutsidePanel(gtx, &r.sheet.list, bounds)
		dims := v.List(&r.sheet.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			return p.layoutRecordForm(gtx, v)
		})
		r.overlay.OffsetScrollAnchor(&r.sheet.list, bounds)
		return dims
	}, nil, canClose)
	if cash.draft == nil && (investments == nil || investments.draft == nil) {
		p.dismissRecord(gtx)
		return
	}
	r.overlay.Layout(gtx, view)
}

func (p *historyPage) dismissRecord(gtx layout.Context) {
	p.closeRecord()
	p.record.restoreFocus = true
	gtx.Execute(op.InvalidateCmd{})
}

func (p *historyPage) layoutRecordForm(gtx layout.Context, view ui.View) layout.Dimensions {
	cash, investments := p.cashMovements, p.investment

	if investments != nil && investments.draft != nil && (investments.draft.review != nil || investments.draft.inlineCatalog != nil) {
		return investments.layoutForm(gtx, view, p.investmentRuntime())
	}
	var choicesHeight int
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(16)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if cash.draft != nil && cash.draft.review != nil {
				gtx = gtx.Disabled()
			}
			dims := p.layoutRecordChoices(gtx, view)
			choicesHeight = dims.Size.Y
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			view.Origin.Y += choicesHeight + gtx.Dp(16)
			if cash.draft != nil {
				return cash.layoutForm(gtx, view)
			}
			return investments.layoutForm(gtx, view, p.investmentRuntime())
		}),
	)
}

func (p *historyPage) layoutRecordChoices(gtx layout.Context, view ui.View) layout.Dimensions {
	cash, investments := p.cashMovements, p.investment
	l := view.Language
	group := func(title i18n.MessageID, buttons []layout.Widget) layout.FlexChild {
		return layout.Rigid(func(g layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(4)}.Layout(g,
				layout.Rigid(view.Body(ui.TextLabel, l.Text(title), view.Colors.SecondaryInk)),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					return (ui.Grid{MinColumn: 165, Gap: 6, MaxColumns: 3}).Layout(g, view, len(buttons), func(g layout.Context, _ ui.View, i int) layout.Dimensions { return buttons[i](g) })
				}))
		})
	}
	card := func(g layout.Context, button *widget.Clickable, label, name i18n.MessageID, glyph ui.Glyph, selected bool) layout.Dimensions {
		variant := ui.ButtonOutline
		ink := view.Colors.Accent
		switch label {
		case i18n.HistoryCashIn:
			ink = view.Colors.Success
		case i18n.HistoryCashOut:
			ink = view.Colors.Destructive
		case i18n.HistoryCashTransfer, i18n.LedgerBuyOrSell:
			ink = view.Colors.Category[0]
		case i18n.HistoryFXConversion:
			ink = view.Colors.Category[7]
		case i18n.HistoryCashDividend:
			ink = view.Colors.Category[3]
		case i18n.HistoryValueUpdate, i18n.HistoryPositionTransfer, i18n.LedgerQuantityAdjustment, i18n.LedgerInvestmentQuantityAdjustment:
			ink = view.Colors.Category[4]
		case i18n.HistoryDebtDraw, i18n.HistoryDebtPayment:
			ink = view.Colors.Category[6]
		}
		if selected {
			variant = ui.ButtonSoft
		}
		return view.ButtonOf(button, ui.ButtonSpec{Variant: variant, Size: ui.ButtonDefault, Title: l.Text(label), Name: l.Text(name), Fill: true, Toggle: true, Selected: selected,
			Content: func(g layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(6)}.Layout(g,
					layout.Rigid(func(g layout.Context) layout.Dimensions {
						return view.IconTile(g, glyph, 26, ui.Mix(view.Colors.Surface, ink, .15), ink)
					}),
					layout.Flexed(1, view.Body(ui.TextCaptionStrong, l.Text(label), view.Colors.Ink)))
			}})(g)
	}
	movement := func(kind history.CashMovement, label i18n.MessageID, glyph ui.Glyph) layout.Widget {
		button := &p.record.actions[kind]
		return func(g layout.Context) layout.Dimensions {
			selected := cash.draft != nil && cash.draft.movement == kind
			if kind == history.CashContribution || kind == history.CashWithdrawal {
				accessibility.RegisterPageFullActivate(g, button, func() {
					if cash.draft == nil || cash.draft.movement != kind {
						p.replaceRecordDraft(g)
						cash.start(kind)
						g.Execute(op.InvalidateCmd{})
					}
				})
			}
			if g.Enabled() && button.Clicked(g) && !selected {
				p.replaceRecordDraft(g)
				cash.start(kind)
				selected = true
			}
			return card(g, button, label, cashMovementLabels[kind].action, glyph, selected)
		}
	}
	groups := []layout.FlexChild{layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.LedgerChangeType), view.Colors.Ink)), group(i18n.HistoryEntryCash, []layout.Widget{
		movement(history.CashContribution, i18n.HistoryCashIn, lucide.ArrowDownRight),
		movement(history.CashWithdrawal, i18n.HistoryCashOut, lucide.ArrowUpRight),
		movement(history.CashTransfer, i18n.HistoryCashTransfer, lucide.GitCompareArrows),
		movement(history.CashConversion, i18n.HistoryFXConversion, lucide.Coins),
		movement(history.CashValueUpdate, i18n.HistoryValueUpdate, lucide.Pencil),
	})}
	if p.positionActionsAvailable() {
		position := func(button *widget.Clickable, label, name i18n.MessageID, glyph ui.Glyph, start func(investmentRuntime, positionScope)) layout.Widget {
			return func(g layout.Context) layout.Dimensions {
				selected := investments.draft != nil && investments.action(investments.draft) == button
				if g.Enabled() && button.Clicked(g) && !selected {
					p.replaceRecordDraft(g)
					start(p.investmentRuntime(), positionScope{})
					selected = true
				}
				return card(g, button, label, name, glyph, selected)
			}
		}
		trade := func(g layout.Context) layout.Dimensions {
			selected := investments.draft != nil && (investments.draft.kind == domain.ActivityBuy || investments.draft.kind == domain.ActivitySell)
			if g.Enabled() && p.record.trade.Clicked(g) && !selected {
				p.replaceRecordDraft(g)
				investments.startLedgerInvestment(p.investmentRuntime(), domain.ActivityBuy)
				selected = true
			}
			return card(g, &p.record.trade, i18n.LedgerBuyOrSell, i18n.LedgerBuyOrSell, lucide.TrendingUp, selected)
		}
		groups = append(groups, group(i18n.HistoryEntryInvestments, []layout.Widget{
			trade,
			position(&investments.dividend, i18n.HistoryCashDividend, i18n.DividendOpen, lucide.Coins, func(run investmentRuntime, _ positionScope) {
				investments.startLedgerInvestment(run, domain.ActivityCashDividend)
			}),
			position(&investments.custodyOpen, i18n.HistoryPositionTransfer, i18n.CustodyOpen, lucide.GitCompareArrows, investments.startCustody),
			position(&investments.adjustmentOpen, i18n.LedgerInvestmentQuantityAdjustment, i18n.QuantityAdjustOpen, lucide.Pencil, investments.startAdjustment),
		}))
	}
	groups = append(groups, group(i18n.HistoryEntryDebt, []layout.Widget{
		movement(history.CashDebtDraw, i18n.HistoryDebtDraw, lucide.Banknote),
		movement(history.CashDebtPayment, i18n.HistoryDebtPayment, lucide.ReceiptText),
	}))
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx, groups...)
}

func (p *historyPage) replaceRecordDraft(gtx layout.Context) {
	if p.cashMovements.draft != nil {
		p.cashMovements.discard()
	}
	if p.investment != nil {
		if p.investment.draft != nil {
			p.investment.draft.quote.stop()
			p.investment.draft.retireInlineCatalog()
		}
		p.investment.draft, p.investment.restore = nil, nil
	}
	p.record.overlay.Close()
	p.record.sheet.list.Position = layout.Position{}
	gtx.Execute(op.InvalidateCmd{})
}
