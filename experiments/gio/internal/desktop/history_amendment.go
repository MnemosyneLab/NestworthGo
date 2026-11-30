package desktop

import (
	"errors"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
)

type investmentAmendmentDraft struct {
	history.AmendableInvestment
	ordinary            *history.OrdinaryAmendment
	quantity, note      ui.TextField
	quote               tradeQuoteState
	kind                ui.Select
	selectors           [6]ui.Select
	secondaryAmount     ui.TextField
	adjustmentDirection [2]widget.Clickable
	command             historyapi.ChangeCommandRequest
	initial             historyapi.ChangeCommandRequest
	sources             history.InvestmentReplacementSources
	loading             <-chan historyResult[history.InvestmentReplacementSources]
	readFailed          bool
	reload              widget.Clickable
	typeFocus           bool
}

type historyAmendmentDraft struct {
	action      history.AmendmentAction
	movement    history.AmendableCash
	custody     *custodyAmendmentDraft
	investment  *investmentAmendmentDraft
	amount      ui.TextField
	received    ui.TextField
	fee         ui.TextField
	scroll      widget.List
	review      *history.ReviewedAmendment
	preview     <-chan historyResult[history.ReviewedAmendment]
	commit      <-chan historyResult[domain.ChangePreview]
	problem     i18n.MessageID
	uncertain   bool
	focus       bool
	reviewFocus bool

	cancel, prepare, confirm, edit, replacementType widget.Clickable
}

func (r *historyReads) startAmendment(action history.AmendmentAction) {
	d := r.detail
	if d.record == nil || !d.record.Amendable || (action == history.ReverseActivity && !d.record.Reversible) {
		return
	}
	movement, supported := history.CashAmendment(d.record.Activity)
	custody, isCustody := history.CustodyAmendment(d.record.Activity)
	investment, isInvestment := history.InvestmentAmendment(d.record.Activity)
	ordinary, isOrdinary := history.OrdinaryAmendmentOf(d.record.Activity)
	generic := d.record.GenericAmendment && isOrdinary
	if !supported && !isCustody && !isInvestment && !generic {
		return
	}
	form := &historyAmendmentDraft{
		action: action, movement: movement, focus: action == history.CorrectActivity,
		amount: ui.NewTextField(true), received: ui.NewTextField(true), fee: ui.NewTextField(true),
		scroll: widget.List{List: layout.List{Axis: layout.Vertical}},
	}
	d.amendment = form
	switch {
	case isCustody:
		form.custody = newCustodyAmendment(custody, d.record.Activity.Note)
		form.amount.Editor.SetText(custody.From.Quantity.Canonical())
		if action == history.CorrectActivity {
			r.loadCustodyAmendment(form)
		}
	case isInvestment || generic:
		form.investment = &investmentAmendmentDraft{
			AmendableInvestment: investment,
			quantity:            ui.NewTextField(true), note: ui.NewTextField(false),
		}
		if generic {
			for _, id := range ordinary.Holdings {
				if account := d.record.HoldingAccounts[id]; account != "" && !ordinary.Includes(account) {
					ordinary.IDs = append(ordinary.IDs, account)
				}
			}
			form.investment.ordinary = &ordinary
			form.investment.initial = ordinary.Initial
		} else {
			form.investment.initial, _ = history.InvestmentReplacementInitial(d.record.Activity)
		}
		form.amount.Editor.SetText(investment.Amount)
		form.fee.Editor.SetText(investment.Fee)
		form.investment.quantity.Editor.SetText(investment.Quantity)
		if note := d.record.Activity.Note; note != nil {
			form.investment.note.Editor.SetText(*note)
		}
		if action == history.CorrectActivity {
			form.investment.command = form.investment.initial
			form.investment.secondaryAmount = ui.NewTextField(true)
			form.seedReplacementFields()
			r.loadInvestmentReplacement(form)
		}
	default:
		form.amount.Editor.SetText(movement.Principal.Money.CanonicalAmount())
	}
	if supported && movement.Paired() {
		form.received.Editor.SetText(movement.Received.Money.CanonicalAmount())
		if movement.Fee.Money != nil {
			form.fee.Editor.SetText(movement.Fee.Money.CanonicalAmount())
		}
	}
	if action == history.CorrectActivity && d.contextual && d.record.Reversible && supported && movement.Paired() &&
		d.record.Activity.Kind == domain.ActivityCashTransfer && movement.Principal.Money.Currency() == movement.Received.Money.Currency() {
		r.useGenericReplacement()
	}
	if action == history.ReverseActivity {
		r.previewAmendment()
	}
}

// Preserve the compact same-kind editor as the default for established cash
// and custody journeys. A deliberate type-change action opens the same
// generic correction form already used for investment and other activities.
func (r *historyReads) useGenericReplacement() bool {
	d := r.detail
	form := d.amendment
	ordinary, ok := history.OrdinaryAmendmentOf(d.record.Activity)
	if !ok || form.investment != nil || form.action != history.CorrectActivity || form.review != nil {
		return false
	}
	for _, id := range ordinary.Holdings {
		if account := d.record.HoldingAccounts[id]; account != "" && !ordinary.Includes(account) {
			ordinary.IDs = append(ordinary.IDs, account)
		}
	}
	initial := ordinary.Initial
	draft := &investmentAmendmentDraft{
		ordinary: &ordinary, initial: initial, command: initial,
		quantity: ui.NewTextField(true), note: ui.NewTextField(false), secondaryAmount: ui.NewTextField(true),
		typeFocus: true,
	}
	if note := d.record.Activity.Note; note != nil {
		draft.note.Editor.SetText(*note)
	}
	// Carry the user's same-kind draft when switching, not a saved write.
	switch initial.Kind {
	case historyapi.ChangeMoneyAdded, historyapi.ChangeMoneyRemoved:
		draft.command.Amount = form.amount.Text()
	case historyapi.ChangeCashTransfer:
		draft.command.Sent, draft.command.Received, draft.command.Fee = form.amount.Text(), form.received.Text(), form.fee.Text()
	case historyapi.ChangeFXConversion:
		draft.command.Sold, draft.command.Bought, draft.command.Fee = form.amount.Text(), form.received.Text(), form.fee.Text()
	case historyapi.ChangePositionTransfer:
		draft.command.FromHoldingID, draft.command.ToHoldingID = form.custody.from.String(), form.custody.to.String()
		draft.command.Quantity = form.amount.Text()
		draft.note.Editor.SetText(form.custody.note.Text())
	}
	form.custody, form.investment = nil, draft
	form.focus, form.problem = false, i18n.NoMessage
	form.scroll.Position = layout.Position{}
	form.seedReplacementFields()
	r.loadInvestmentReplacement(form)
	return true
}

func (r *historyReads) loadInvestmentReplacement(form *historyAmendmentDraft) {
	original := r.detail.record.Activity
	form.investment.readFailed = false
	form.investment.loading = runHistoryRead(&r.workers, r.invalidate, func() (history.InvestmentReplacementSources, error) {
		if form.investment.ordinary != nil {
			return history.LoadOrdinaryReplacementSources(r.ctx, r.service, original)
		}
		return history.LoadInvestmentReplacementSources(r.ctx, r.service, original)
	})
}

func (r *historyReads) previewAmendment() {
	d := r.detail
	form := d.amendment
	if form.preview != nil || form.review != nil || form.commit != nil {
		return
	}
	at := r.clock().UTC()
	amounts := history.AmendmentInput{Amount: form.amount.Text(), Received: form.received.Text(), Fee: form.fee.Text()}
	if c := form.custody; c != nil && form.action == history.CorrectActivity {
		if !c.selected() || strings.TrimSpace(amounts.Amount) == "" {
			return
		}
		amounts.From, amounts.To, amounts.Note = c.from, c.to, c.note.Text()
	}
	if form.investment != nil && form.action == history.CorrectActivity {
		replacement, ready := investmentReplacementRequest(form)
		if !ready {
			return
		}
		amounts.Replacement = &replacement
	}
	form.problem = i18n.NoMessage
	form.preview = runHistoryRead(&r.workers, r.invalidate, func() (history.ReviewedAmendment, error) {
		return history.ReviewAmendment(r.ctx, r.service, form.action, d.id, amounts, at)
	})
}

func (r *historyReads) commitAmendment() {
	form := r.detail.amendment
	if form.commit != nil || form.review == nil {
		return
	}
	review := *form.review
	form.commit = runHistoryRead(&r.workers, r.invalidate, func() (domain.ChangePreview, error) {
		return review.Commit(r.ctx, r.service)
	})
}

func (p *historyPage) amendmentUnresolved() bool {
	if p.reads == nil || p.reads.detail == nil || p.reads.detail.amendment == nil {
		return false
	}
	form := p.reads.detail.amendment
	return form.commit != nil || form.uncertain
}

func (p *historyPage) pollAmendment() {
	d := p.reads.detail
	if d == nil || d.amendment == nil {
		return
	}
	form := d.amendment
	if c := form.custody; c != nil {
		select {
		case result := <-c.loading:
			c.loading = nil
			c.sources, c.readFailed = result.value, result.err != nil
		default:
		}
	}
	if investment := form.investment; investment != nil {
		select {
		case result := <-investment.loading:
			investment.loading = nil
			investment.sources, investment.readFailed = result.value, result.err != nil
		default:
		}
	}
	select {
	case result := <-form.preview:
		form.preview = nil
		if result.err != nil {
			form.problem = form.amendmentProblem(result.err, i18n.HistoryAmendmentPreviewFailed)
		} else {
			form.review = &result.value
			form.reviewFocus = form.custody != nil || form.investment != nil
			form.scroll.Position = layout.Position{}
		}
	default:
	}
	select {
	case result := <-form.commit:
		form.commit = nil
		// The shared fix path can return the saved replacement with an
		// error from its subsequent historical snapshot refresh.
		if result.value.Activity.ID != "" {
			notice := i18n.HistoryReversalSaved
			focus := &d.reverse
			if form.action == history.CorrectActivity {
				notice, focus = i18n.HistoryCorrectionSaved, &d.correct
				if result.err != nil {
					notice = i18n.HistoryCorrectionSavedRefreshFailed
				}
			}
			if form.custody != nil || form.investment != nil {
				focus = &d.linked[2]
				if form.action == history.CorrectActivity {
					focus = &d.linked[3]
				}
			}
			if form.investment != nil {
				form.investment.quote.stop()
			}
			d.amendment = nil
			p.showPosted(result.value.Activity, notice, focus)
			return
		}
		problem := form.amendmentProblem(result.err, i18n.NoMessage)
		if problem != i18n.NoMessage {
			form.review, form.uncertain, form.problem = nil, false, problem
			if form.action == history.CorrectActivity {
				form.focus = form.custody != nil || form.investment != nil
				if form.custody != nil && problem == i18n.HistoryAmendmentStale {
					p.reads.loadCustodyAmendment(form)
				}
			}
			form.scroll.Position = layout.Position{}
		} else {
			form.uncertain = true
			form.reviewFocus = form.custody != nil || form.investment != nil
		}
	default:
	}
}

func (form *historyAmendmentDraft) amendmentProblem(err error, fallback i18n.MessageID) i18n.MessageID {
	var issue *domain.Error
	if !errors.As(err, &issue) {
		return fallback
	}
	if form.investment != nil && form.investment.command.Kind == historyapi.ChangeCashDividend && issue.Field == "amount" &&
		(issue.Code == domain.ErrValidation || issue.Code == domain.ErrInvalidChange) {
		return i18n.DividendInvalidAmount
	}
	if form.investment != nil && (issue.Code == domain.ErrValidation || issue.Code == domain.ErrInvalidTrade) {
		switch issue.Field {
		case "quantity":
			return i18n.BuyInvalidQuantity
		case "gross":
			return i18n.BuyInvalidGross
		case "fee":
			return i18n.BuyInvalidFee
		}
	}
	switch issue.Code {
	case domain.ErrStalePreview:
		return i18n.HistoryAmendmentStale
	case domain.ErrNoChange:
		return i18n.HistoryAmendmentNoChange
	case domain.ErrInsufficientBalance:
		return i18n.CashMovementInsufficient
	case domain.ErrInsufficientQuantity:
		return i18n.SellInsufficientQuantity
	case domain.ErrTransferMismatch:
		if issue.Field == "quantity" {
			return i18n.CustodyAmendmentInvalidQuantity
		}
		return i18n.HistoryAmendmentRefused
	case domain.ErrAlreadyUndone, domain.ErrNotFound:
		return i18n.HistoryAmendmentUnavailable
	case domain.ErrArchivedTradeCorrectionScope:
		return i18n.HistoryReplacementArchivedTrade
	case domain.ErrInvalidChange:
		if issue.Field == "activityId" {
			return i18n.HistoryAmendmentUnavailable
		}
		return i18n.HistoryAmendmentRefused
	case domain.ErrConflict:
		if issue.Field == "accountId" {
			return i18n.HistoryReversalArchived
		}
		return i18n.HistoryAmendmentRefused
	case domain.ErrCannotFixChange, domain.ErrInvalidChangeTime, domain.ErrReconciliationLinkedActivity:
		return i18n.HistoryAmendmentRefused
	case domain.ErrValidation:
		switch issue.Field {
		case "amount":
			return i18n.ContributionInvalidAmount
		case "received":
			return i18n.TransferInvalidReceived
		case "fee":
			return i18n.TransferInvalidFee
		case "quantity":
			return i18n.CustodyAmendmentInvalidQuantity
		}
		return i18n.HistoryAmendmentRefused
	default:
		return fallback
	}
}
