package desktop

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type tradeQuoteReader interface {
	CurrentInstrumentQuote(context.Context, domain.InstrumentID) (*domain.InstrumentQuote, error)
}
type tradeQuoteRefresher interface {
	RefreshInstrument(context.Context, domain.InstrumentID) (application.RefreshResult, error)
}
type tradeQuoteState struct {
	instrument                domain.InstrumentID
	currency                  domain.CurrencyCode
	value                     *domain.InstrumentQuote
	pending                   <-chan historyResult[*domain.InstrumentQuote]
	cancel                    context.CancelFunc
	failed                    bool
	calculate, reload, update widget.Clickable
	problem                   i18n.MessageID
	inputs                    [2]string
}
type tradeQuoteContext struct {
	ctx        context.Context
	service    any
	workers    *sync.WaitGroup
	invalidate func()
}

func (q *tradeQuoteState) stop() {
	if q.cancel != nil {
		q.cancel()
	}
	q.pending, q.cancel = nil, nil
}
func (q *tradeQuoteState) sync(run tradeQuoteContext, instrument domain.Instrument) {
	if q.instrument == instrument.ID && q.currency == instrument.QuoteCurrency {
		return
	}
	q.stop()
	q.instrument, q.currency, q.value, q.failed, q.problem = instrument.ID, instrument.QuoteCurrency, nil, false, i18n.NoMessage
	if instrument.ID != "" {
		q.read(run, false)
	}
}
func (q *tradeQuoteState) read(run tradeQuoteContext, refresh bool) {
	r, ok := run.service.(tradeQuoteReader)
	if !ok || q.instrument == "" || q.pending != nil {
		return
	}
	id := q.instrument
	ctx, cancel := context.WithCancel(run.ctx)
	q.cancel, q.failed = cancel, false
	q.pending = runHistoryRead(run.workers, run.invalidate, func() (*domain.InstrumentQuote, error) {
		if refresh {
			if updater, ok := run.service.(tradeQuoteRefresher); ok {
				result, err := updater.RefreshInstrument(ctx, id)
				if err != nil {
					return nil, err
				}
				for _, item := range result.Items {
					if item.Status == application.RefreshFailed || item.Status == application.RefreshRateLimited {
						return nil, &domain.Error{Code: domain.ErrUnavailable}
					}
				}
			}
		}
		return r.CurrentInstrumentQuote(ctx, id)
	})
}
func (q *tradeQuoteState) poll() {
	select {
	case result := <-q.pending:
		q.stop()
		q.failed = result.err != nil
		q.value = result.value
		if q.value != nil && (q.value.InstrumentID != q.instrument || q.value.Currency != q.currency) {
			q.value = nil
		}
	default:
	}
}
func (q *tradeQuoteState) fill(quantity, gross *ui.TextField, restricted bool) {
	if q.value == nil || q.failed {
		return
	}
	q.inputs = [2]string{quantity.Text(), gross.Text()}
	q.problem = i18n.NoMessage
	isPositiveQuantity := func(s string) bool {
		v, e := domain.ParseQuantity(strings.TrimSpace(s))
		return e == nil && !v.IsZero()
	}
	isPositiveMoney := func(s string) bool {
		v, e := domain.ParseMoney(strings.TrimSpace(s), q.currency)
		return e == nil && !v.IsZero()
	}
	hasQuantity, hasGross := isPositiveQuantity(q.inputs[0]), isPositiveMoney(q.inputs[1])
	switch {
	case hasQuantity && hasGross:
		q.problem = i18n.TransferQuoteBothAmounts
	case !hasQuantity && !hasGross:
		q.problem = i18n.TransferQuoteOneAmount
	default:
		units, amount, err := history.TradeReferenceAmount(q.inputs[0], q.inputs[1], q.currency, *q.value)
		if err != nil || restricted && units != "" {
			q.problem = i18n.TransferQuoteAmountUnavailable
			return
		}
		if units != "" {
			quantity.Editor.SetText(units)
		}
		if amount != "" {
			gross.Editor.SetText(amount)
		}
	}
}
func (q *tradeQuoteState) layout(gtx layout.Context, view ui.View, run tradeQuoteContext, instrument domain.Instrument, quantity, gross *ui.TextField, restricted, busy bool) layout.Dimensions {
	if _, ok := run.service.(tradeQuoteReader); !ok {
		return layout.Dimensions{}
	}
	q.sync(run, instrument)
	q.poll()
	if instrument.ID == "" {
		return layout.Dimensions{}
	}
	l := view.Language
	var rows []ui.ColumnChild
	if q.pending != nil {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.TradeReferenceLoading), view.Colors.SecondaryInk)))
	} else if q.failed {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.TradeReferenceFailed), view.Colors.ErrorInk)))
		if !busy && q.reload.Clicked(gtx) {
			q.read(run, false)
		}
		rows = append(rows, tradeQuoteButton(view, &q.reload, i18n.TransferQuoteRetry, busy))
	} else if q.value == nil {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.TradeReferenceMissing), view.Colors.SecondaryInk)))
		switch instrument.QuoteSource {
		case domain.QuoteSourceManual:
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.TradeReferenceManual), view.Colors.SecondaryInk)))
		case domain.QuoteSourceAgent:
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.TradeReferenceAgent), view.Colors.SecondaryInk)))
		default:
			if _, ok := run.service.(tradeQuoteRefresher); ok {
				if !busy && q.update.Clicked(gtx) {
					q.read(run, true)
				}
				rows = append(rows, tradeQuoteButton(view, &q.update, i18n.TradeReferenceUpdate, busy))
			}
		}
	} else {
		rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.TradeReferencePrice), instrumentCurrentQuotePrice(view, instrument, *q.value)), view.Colors.Ink)), ui.Rigid(view.Message(instrumentCurrentQuoteEvidence(view, *q.value), view.Colors.SecondaryInk)))
	}
	// The button fills only the draft. The form's established Review action
	// still validates amounts, dates, available balance and reconciliation.
	if q.value != nil && !q.failed {
		if !busy && q.calculate.Clicked(gtx) {
			q.fill(quantity, gross, restricted)
			gtx.Execute(op.InvalidateCmd{})
		}
		rows = append(rows, tradeQuoteButton(view, &q.calculate, i18n.TradeReferenceCalculate, busy))
	}
	if q.problem != i18n.NoMessage && q.inputs == ([2]string{quantity.Text(), gross.Text()}) {
		rows = append(rows, ui.Rigid(view.Message(l.Text(q.problem), view.Colors.SecondaryInk)))
	}
	return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
}
func (d *accountInvestmentDraft) tradeInstrument() domain.Instrument {
	if d.sources != nil && (d.kind == domain.ActivityBuy || d.kind == domain.ActivitySell) {
		for _, instrument := range d.sources.Instruments {
			if instrument.ID == d.instrument {
				return instrument
			}
		}
	}
	return domain.Instrument{}
}

func tradeQuoteButton(view ui.View, button *widget.Clickable, label i18n.MessageID, disabled bool) ui.ColumnChild {
	return ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		if disabled {
			gtx = gtx.Disabled()
		}
		return layout.W.Layout(gtx, view.Button(button, view.Language.Text(label)))
	})
}
