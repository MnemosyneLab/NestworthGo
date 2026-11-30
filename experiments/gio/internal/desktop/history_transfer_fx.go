package desktop

import (
	"context"
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/format"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type cashMovementService interface {
	history.CashMovementLedger
	CurrentFXQuote(context.Context, domain.CurrencyCode, domain.CurrencyCode) (*domain.FXQuote, error)
}

type transferPair struct {
	from, to domain.CurrencyCode
}

type transferQuoteRefreshService interface {
	WithRead(context.Context, func(context.Context) error) error
	ListFXPreferences(context.Context) ([]domain.FXPreference, error)
	SetFXPreference(context.Context, string, string, string) (domain.FXPreference, error)
	RefreshFX(context.Context, string, string) (application.RefreshResult, error)
}

type transferQuoteSnapshot struct {
	value         *domain.FXQuote
	source        domain.QuoteSourceKind
	canRefresh    bool
	refreshFailed bool
}

type transferQuote struct {
	pair                                                                transferPair
	value                                                               *domain.FXQuote
	source                                                              domain.QuoteSourceKind
	pending                                                             <-chan historyResult[transferQuoteSnapshot]
	cancel                                                              context.CancelFunc
	loadFailed                                                          bool
	canRefresh, refreshing, cancelling, refreshFailed, refreshCancelled bool

	calculate, reload, update, cancelUpdate widget.Clickable
	lastInputs                              [2]string
	problem                                 i18n.MessageID
}

func (d *cashMovementDraft) transferQuotePair() transferPair {
	if d.currency == "" || d.toCurrency == "" || d.currency == d.toCurrency {
		return transferPair{}
	}
	switch d.movement {
	case history.CashTransfer:
		if !d.canSelectDestination(d.destination) {
			return transferPair{}
		}
	case history.CashConversion:
		// Account-scoped and linked conversions share the same sold/bought
		// draft, but have no destination account. The quote remains only
		// a local reference, never an executed rate or a posting authority.
		account, found := d.accountByID(d.account)
		if !found || account.TrackingMode != domain.TrackingHoldings {
			return transferPair{}
		}
	default:
		return transferPair{}
	}
	return transferPair{d.currency, d.toCurrency}
}

func (p *historyCashMovements) syncTransferQuote() {
	d := p.draft
	q := &d.fx
	pair := d.transferQuotePair()
	if q.pair == pair {
		return
	}
	q.stop()
	q.pair, q.value, q.pending, q.loadFailed, q.problem = pair, nil, nil, false, i18n.NoMessage
	q.source, q.canRefresh, q.refreshing, q.cancelling, q.refreshFailed, q.refreshCancelled = "", false, false, false, false, false
	if pair != (transferPair{}) {
		p.readTransferQuote()
	}
}

func (p *historyCashMovements) readTransferQuote() {
	q := &p.draft.fx
	pair := q.pair
	ctx, cancel := context.WithCancel(p.ctx)
	q.loadFailed, q.cancel, q.refreshFailed, q.refreshCancelled = false, cancel, false, false
	q.pending = runHistoryRead(&p.workers, p.invalidate, func() (transferQuoteSnapshot, error) {
		return readTransferQuoteSnapshot(ctx, p.service, pair)
	})
}

func transferQuoteSourceFor(ctx context.Context, service transferQuoteRefreshService, pair transferPair) (domain.QuoteSourceKind, error) {
	a, b, err := domain.NormalizeFXPair(pair.from, pair.to)
	if err != nil {
		return "", err
	}
	preferences, err := service.ListFXPreferences(ctx)
	if err != nil {
		return "", err
	}
	for _, preference := range preferences {
		if preference.CurrencyA == a && preference.CurrencyB == b {
			return preference.SourceKind, nil
		}
	}
	return "", nil
}

func readTransferQuoteSnapshot(ctx context.Context, service cashMovementService, pair transferPair) (transferQuoteSnapshot, error) {
	// The Wails calculator uses a current local observation, independent
	// of the selected posting day. Reading the source never fetches quotes.
	quote, err := service.CurrentFXQuote(ctx, pair.from, pair.to)
	out := transferQuoteSnapshot{value: quote}
	if err != nil {
		return out, err
	}
	if refresh, ok := service.(transferQuoteRefreshService); ok {
		out.canRefresh = true
		out.source, err = transferQuoteSourceFor(ctx, refresh, pair)
	}
	return out, err
}

func (p *historyCashMovements) refreshTransferQuote() {
	q := &p.draft.fx
	service, ok := p.service.(transferQuoteRefreshService)
	if !ok || q.pending != nil || q.value != nil || q.pair == (transferPair{}) ||
		(q.source != "" && q.source != domain.QuoteSourceProvider) {
		return
	}
	pair := q.pair
	ctx, cancel := context.WithCancel(p.ctx)
	q.cancel, q.refreshing, q.refreshFailed, q.refreshCancelled, q.cancelling = cancel, true, false, false, false
	q.pending = runHistoryRead(&p.workers, p.invalidate, func() (transferQuoteSnapshot, error) {
		allowed := false
		// Check and choose Provider only for an unset pair under the
		// shared serial gate. An independent manual/Agent choice wins.
		// Do not hold that permit through a provider request.
		updateErr := service.WithRead(ctx, func(locked context.Context) error {
			if err := locked.Err(); err != nil {
				return err
			}
			source, err := transferQuoteSourceFor(locked, service, pair)
			if err != nil {
				return err
			}
			if source == "" {
				if _, err = service.SetFXPreference(locked, pair.from.String(), pair.to.String(), string(domain.QuoteSourceProvider)); err != nil {
					return err
				}
				source = domain.QuoteSourceProvider
			}
			allowed = source == domain.QuoteSourceProvider
			return nil
		})
		if updateErr == nil && allowed && ctx.Err() == nil {
			result, err := service.RefreshFX(ctx, pair.from.String(), pair.to.String())
			updateErr = err
			// A nil transport error can still report a per-pair failure.
			if err == nil && (len(result.Items) != 1 ||
				(result.Items[0].Status != application.RefreshFetched && result.Items[0].Status != application.RefreshCached)) {
				updateErr = &domain.Error{Code: domain.ErrUnavailable}
			}
		}
		out, readErr := readTransferQuoteSnapshot(ctx, p.service, pair)
		out.refreshFailed = updateErr != nil
		return out, readErr
	})
}

func (q *transferQuote) stop() {
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
}

func (q *transferQuote) poll() {
	select {
	case result := <-q.pending:
		q.stop()
		q.pending = nil
		if q.refreshing {
			q.refreshCancelled = q.cancelling
			q.refreshFailed = !q.cancelling && (result.err != nil || result.value.refreshFailed)
			q.refreshing, q.cancelling = false, false
			// A cancelled read may have no source snapshot. The explicit
			// source choice remains separate from financial posting.
			if result.err == nil {
				q.value, q.source, q.canRefresh = result.value.value, result.value.source, result.value.canRefresh
			}
		} else {
			q.value, q.source, q.canRefresh, q.loadFailed = result.value.value, result.value.source, result.value.canRefresh, result.err != nil
		}
	default:
	}
}

func (d *cashMovementDraft) fillFromTransferQuote() {
	q := &d.fx
	if q.value == nil || q.loadFailed || q.pair != d.transferQuotePair() {
		return
	}
	raw := [2]string{d.amount.Text(), d.received.Text()}
	q.lastInputs, q.problem = raw, i18n.NoMessage
	read := func(text string, code domain.CurrencyCode) (domain.Money, error) {
		if strings.TrimSpace(text) == "" {
			text = "0"
		}
		return domain.ParseMoney(strings.TrimSpace(text), code)
	}
	sent, sentErr := read(raw[0], q.pair.from)
	received, receivedErr := read(raw[1], q.pair.to)
	switch {
	case sentErr != nil || receivedErr != nil:
		q.problem = i18n.TransferQuoteInput
	case sent.IsZero() && received.IsZero():
		q.problem = i18n.TransferQuoteOneAmount
	case !sent.IsZero() && !received.IsZero():
		q.problem = i18n.TransferQuoteBothAmounts
	default:
		input, target, editor := sent, q.pair.to, &d.received.Editor
		if sent.IsZero() {
			input, target, editor = received, q.pair.from, &d.amount.Editor
		}
		suggested, err := history.TransferFXAmount(input, target, *q.value)
		if err != nil {
			q.problem = i18n.TransferQuoteAmountUnavailable
			return
		}
		editor.SetText(suggested.CanonicalAmount())
		d.problem = i18n.NoMessage
	}
}

var transferQuoteSource = map[domain.QuoteSourceKind]i18n.MessageID{
	domain.QuoteSourceManual:   i18n.TransferQuoteManual,
	domain.QuoteSourceProvider: i18n.TransferQuoteProvider,
	domain.QuoteSourceAgent:    i18n.TransferQuoteAgent,
}

func (p *historyCashMovements) layoutTransferQuote(gtx layout.Context, view ui.View) layout.Dimensions {
	d, l := p.draft, view.Language
	q := &d.fx
	var rows []layout.FlexChild
	switch {
	case q.pending != nil:
		if q.refreshing {
			label := i18n.MarketUpdatingLatest
			if q.cancelling {
				label = i18n.MarketStoppingLatest
			}
			rows = append(rows, layout.Rigid(view.Message(l.Text(label), view.Colors.SecondaryInk)))
			if !q.cancelling {
				if q.cancelUpdate.Clicked(gtx) {
					q.cancelling = true
					q.stop()
				}
				rows = append(rows, layout.Rigid(view.Button(&q.cancelUpdate, l.Text(i18n.MarketCancelLatest))))
			}
		} else {
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.TransferQuoteLoading), view.Colors.SecondaryInk)))
		}
	case q.loadFailed:
		if q.reload.Clicked(gtx) {
			p.readTransferQuote()
		}
		rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.TransferQuoteFailed), view.Colors.ErrorInk)),
			layout.Rigid(view.Button(&q.reload, l.Text(i18n.TransferQuoteRetry))))
	case q.value == nil:
		rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.TransferQuoteMissing), view.Colors.SecondaryInk)))
		switch q.source {
		case domain.QuoteSourceManual:
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.TransferQuoteManualHelp), view.Colors.SecondaryInk)))
		case domain.QuoteSourceAgent:
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.TransferQuoteAgentHelp), view.Colors.SecondaryInk)))
		default:
			if q.canRefresh {
				if q.update.Clicked(gtx) {
					p.refreshTransferQuote()
					gtx.Execute(op.InvalidateCmd{})
				}
				rows = append(rows, layout.Rigid(view.Button(&q.update, l.Text(i18n.MarketUpdateTarget))))
			}
		}
		if q.refreshFailed {
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.MarketFailedLatest), view.Colors.ErrorInk)))
		}
		if q.refreshCancelled {
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.MarketLatestCancelled), view.Colors.SecondaryInk)))
		}
	default:
		quote := *q.value
		rate := fmt.Sprintf(l.Text(i18n.TransferQuoteRate), quote.BaseCurrency, quote.Rate.Canonical(), quote.QuoteCurrency)
		rows = append(rows, layout.Rigid(view.Message(rate, view.Colors.Ink)),
			layout.Rigid(view.Message(transferQuoteEvidence(view, quote), view.Colors.SecondaryInk)),
			layout.Rigid(view.Button(&q.calculate, l.Text(i18n.TransferQuoteCalculate))))
		if q.calculate.Clicked(gtx) {
			d.fillFromTransferQuote()
			gtx.Execute(op.InvalidateCmd{})
		}
		if q.problem != i18n.NoMessage && q.lastInputs == ([2]string{d.amount.Text(), d.received.Text()}) {
			rows = append(rows, layout.Rigid(view.Message(l.Text(q.problem), view.Colors.SecondaryInk)))
		}
		if q.refreshFailed {
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.MarketFailedLatest), view.Colors.ErrorInk)))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(4)}.Layout(gtx, rows...)
}

func transferQuoteEvidence(view ui.View, quote domain.FXQuote) string {
	source := view.Language.Text(transferQuoteSource[quote.SourceKind])
	if quote.SourceKey != "" && quote.SourceKey != string(quote.SourceKind) {
		source += " · " + quote.SourceKey
	}
	if day, ok := ui.ParseCivilDay(quote.EffectiveDate); ok && quote.TimestampBasis == "date_label" {
		return source + " · " + ui.FormatDay(day, view.Language, view.DateFormat)
	}
	at := format.LocalDateTime(quote.QuotedAt.In(view.TimeLocation), settings.Settings{
		DateFormat: view.DateFormat, TimeFormat: view.TimeFormat,
	}, settings.Language(view.Language))
	return source + " · " + at
}
