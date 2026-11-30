package application

import (
	"context"
	"time"

	"github.com/waltwang/nestworth-go/internal/domain"
)

type correctionPlan struct {
	inverse     domain.ChangePreview
	replacement domain.ChangePreview
	projections []domain.ActivityProjection
	current     []domain.EndpointView
}

// Rewind to the original transaction, replace it, then validate every following
// event. Inverting the purchase against today's sold-down position is unsafe.
func (s *Service) replayCorrection(ctx context.Context, original domain.Activity, command any) (correctionPlan, error) {
	auditOriginal := original
	state, err := s.changeState(ctx)
	if err != nil {
		return correctionPlan{}, err
	}
	if err := validateClosedArchivedTradeCorrection(state, original.TradeDetail, command); err != nil {
		return correctionPlan{}, err
	}
	activities, err := s.repository.ListActivitiesUntil(ctx, original.HouseholdID, s.clock())
	if err != nil {
		return correctionPlan{}, err
	}
	index := -1
	for i, a := range activities {
		if a.ID == original.ID {
			index = i
			original = a
			break
		}
	}
	if index < 0 {
		return correctionPlan{}, &domain.Error{Code: domain.ErrCannotFixChange, Message: "the change is no longer active"}
	}
	origin, err := s.HistoryOrigin(ctx)
	if err != nil {
		return correctionPlan{}, err
	}
	components, err := s.repository.ListHistoryOriginComponents(ctx, origin.ID)
	if err != nil {
		return correctionPlan{}, err
	}
	state = correctionOriginState(state, components)
	for _, a := range activities[:index] {
		state, _, err = domain.ApplyEffects(state, a.Effects)
		if err != nil {
			return correctionPlan{}, err
		}
	}
	// The reversal is audit evidence. Its original magnitudes may now be a
	// no-op economically (for example after an earlier balance correction).
	inverse := correctionReversal(auditOriginal, original, s.clock())
	// Only endpoints of this original record may bypass today's archive flag.
	// Quantities/balances remain those replayed at the original effective time.
	state = correctionOriginalEndpoints(state, original)
	command = correctionTransferFee(command, original)
	replacement, err := previewCorrectionAt(state, command, original.EffectiveAt, original.Kind == domain.ActivityValueUpdate)
	if err != nil {
		return correctionPlan{}, err
	}
	replacement.Review = state.ReviewEndpoints(replacement.Resulting)
	inverse.Activity.EffectiveAt = original.EffectiveAt
	inverse.Activity.EffectiveLocalDate = original.EffectiveLocalDate
	replacement.Activity.Resulting = replacement.Resulting
	hypothetical := append([]domain.Activity{}, activities...)
	hypothetical[index] = replacement.Activity
	hypothetical, err = domain.ReplayMoneyEffects(hypothetical, components)
	if err != nil {
		return correctionPlan{}, err
	}
	projections := []domain.ActivityProjection{}
	for _, a := range hypothetical[index:] {
		var views []domain.EndpointView
		state, views, err = domain.ApplyEffects(state, a.Effects)
		if err != nil {
			return correctionPlan{}, &domain.Error{Code: domain.ErrCannotFixChange, Message: "the correction would invalidate a later balance or holding quantity"}
		}
		if len(views) == 0 && a.Kind == domain.ActivityValueUpdate {
			views = a.Resulting
		}
		projections = append(projections, domain.ActivityProjection{Activity: a, Resulting: views})
	}
	inverse.Resulting = correctionEndpointViews(state, inverse.Effects)
	current := correctionEndpointViews(state, append(append([]domain.ActivityEffect{}, inverse.Effects...), replacement.Effects...))
	return correctionPlan{inverse: inverse, replacement: replacement, projections: projections, current: current}, nil
}

// Check closeout scope against today's state before the replay lifts the
// archive flag on the original trade's endpoints.
func validateClosedArchivedTradeCorrection(state domain.ChangeState, original *domain.TradeDetail, command any) error {
	if original == nil {
		return nil
	}
	holding := state.Holdings[original.HoldingID]
	if !holding.Archived || !holding.Current.IsZero() {
		return nil
	}
	trade, ok := command.(domain.TradeInput)
	if !ok || trade.Side != original.Side || trade.HoldingID != original.HoldingID || trade.SettlementAccountID != holding.AccountID ||
		trade.InstrumentID != original.InstrumentID || trade.Gross.Currency() != original.Gross.Currency() ||
		!trade.Quantity.Decimal().Equal(original.Quantity.Decimal()) {
		return &domain.Error{Code: domain.ErrConflict, Field: "holdingId", Message: "a correction to a closed archived holding must keep the original trade's side, account, instrument, currency and quantity"}
	}
	return nil
}

func correctionEndpointViews(state domain.ChangeState, effects []domain.ActivityEffect) []domain.EndpointView {
	views := []domain.EndpointView{}
	for _, e := range effects {
		v := domain.EndpointView{Target: e.Target, AccountID: e.AccountID, HoldingID: e.HoldingID}
		if e.HoldingID != nil {
			h := state.Holdings[*e.HoldingID]
			v.Name = h.InstrumentName
			v.Quantity = h.Current.Canonical()
		} else if e.AccountID != nil {
			a := state.Accounts[*e.AccountID]
			v.Name = a.Name
			amount := a.Current
			if e.Target == domain.EffectTargetAccountCash {
				amount = state.Cash[*e.AccountID][e.Money.Currency()]
			}
			v.Amount = amount.CanonicalAmount()
			v.Currency = amount.Currency()
		}
		duplicate := false
		for _, old := range views {
			if old.Target == v.Target && ((old.HoldingID != nil && v.HoldingID != nil && *old.HoldingID == *v.HoldingID) || (old.AccountID != nil && v.AccountID != nil && *old.AccountID == *v.AccountID && old.Currency == v.Currency)) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			views = append(views, v)
		}
	}
	return views
}

func previewCorrectionAt(state domain.ChangeState, command any, at time.Time, existingValueObservation bool) (domain.ChangePreview, error) {
	switch input := command.(type) {
	case domain.MoneyAddedInput:
		input.EffectiveAt = at
		command = input
	case domain.MoneyRemovedInput:
		input.EffectiveAt = at
		command = input
	case domain.CashDividendInput:
		input.EffectiveAt = at
		command = input
	case domain.CashTransferInput:
		input.EffectiveAt = at
		command = input
	case domain.FXConversionInput:
		input.EffectiveAt = at
		command = input
	case domain.PositionTransferInput:
		input.EffectiveAt = at
		command = input
	case domain.PositionAdjustmentInput:
		input.EffectiveAt = at
		command = input
	case domain.PositionCostAdjustmentInput:
		input.EffectiveAt = at
		command = input
	case domain.TradeInput:
		input.EffectiveAt = at
		command = input
	case domain.ValueUpdateInput:
		input.EffectiveAt = at
		if existingValueObservation {
			return domain.PreviewValueUpdateCorrection(state, input)
		}
		command = input
	case domain.DebtDrawInput:
		input.EffectiveAt = at
		command = input
	case domain.DebtPaymentInput:
		input.EffectiveAt = at
		command = input
	}
	return domain.PreviewChange(state, command)
}

func correctionOriginState(state domain.ChangeState, components []domain.HistoryOriginComponent) domain.ChangeState {
	for id, a := range state.Accounts {
		a.Current, _ = domain.ParseMoney("0", a.Currency)
		state.Accounts[id] = a
	}
	state.Cash = make(map[domain.AccountID]map[domain.CurrencyCode]domain.Money)
	for id, h := range state.Holdings {
		h.Current, _ = domain.ParseQuantity("0")
		state.Holdings[id] = h
	}
	for _, c := range components {
		switch c.Kind {
		case domain.HistoryOriginAccountValue:
			if c.AccountID != nil && c.Amount != nil {
				a := state.Accounts[*c.AccountID]
				a.Current = *c.Amount
				state.Accounts[*c.AccountID] = a
			}
		case domain.HistoryOriginAccountCash:
			if c.AccountID != nil && c.Amount != nil {
				if state.Cash[*c.AccountID] == nil {
					state.Cash[*c.AccountID] = map[domain.CurrencyCode]domain.Money{}
				}
				state.Cash[*c.AccountID][c.Amount.Currency()] = *c.Amount
			}
		case domain.HistoryOriginHoldingQuantity:
			if c.HoldingID != nil && c.Quantity != nil {
				h := state.Holdings[*c.HoldingID]
				h.Current = *c.Quantity
				state.Holdings[*c.HoldingID] = h
			}
		}
	}
	return state
}

func correctionReversal(audit, effective domain.Activity, now time.Time) domain.ChangePreview {
	activity := domain.Activity{ID: domain.NewActivityID(), HouseholdID: audit.HouseholdID, Kind: domain.ActivityReversal, Reason: domain.ReasonOther, EffectiveAt: effective.EffectiveAt, EffectiveLocalDate: effective.EffectiveLocalDate, CreatedAt: now, ReversesActivityID: &audit.ID}
	effects := make([]domain.ActivityEffect, 0, len(audit.Effects))
	for i := len(audit.Effects) - 1; i >= 0; i-- {
		effect := audit.Effects[i]
		effect.ID = domain.NewActivityEffectID()
		effect.ActivityID = activity.ID
		effect.Sequence = len(effects) + 1
		if effect.Direction == domain.EffectAdded {
			effect.Direction = domain.EffectRemoved
		} else {
			effect.Direction = domain.EffectAdded
		}
		effects = append(effects, effect)
	}
	activity.Effects = effects
	return domain.ChangePreview{Activity: activity, Effects: effects}
}

// A missing fee on a correction retains the recorded source fee. Explicit zero
// clears it; a positive value replaces it. New transactions retain their normal
// validation and optional-fee semantics.
func correctionTransferFee(command any, original domain.Activity) any {
	input, ok := command.(domain.CashTransferInput)
	if !ok || original.Kind != domain.ActivityCashTransfer {
		return command
	}
	if input.Fee == nil {
		for _, effect := range original.Effects {
			if effect.Role == domain.EffectRoleFee {
				input.Fee = effect.Money
				break
			}
		}
	} else if input.Fee.IsZero() && input.Fee.Currency() == input.Sent.Currency() {
		input.Fee = nil
	}
	return input
}

func correctionOriginalEndpoints(state domain.ChangeState, original domain.Activity) domain.ChangeState {
	effects := original.RecordedEffects
	if effects == nil {
		effects = original.Effects
	}
	for _, effect := range effects {
		if effect.AccountID != nil {
			if account, ok := state.Accounts[*effect.AccountID]; ok {
				account.Archived = false
				state.Accounts[account.ID] = account
			}
		}
		if effect.HoldingID != nil {
			if holding, ok := state.Holdings[*effect.HoldingID]; ok {
				holding.Archived = false
				state.Holdings[holding.ID] = holding
				if account, ok := state.Accounts[holding.AccountID]; ok {
					account.Archived = false
					state.Accounts[account.ID] = account
				}
			}
		}
	}
	return state
}
