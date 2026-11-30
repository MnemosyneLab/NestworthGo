package history

import (
	"context"
	"slices"
	"strings"

	"github.com/waltwang/nestworth-go/internal/domain"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
)

// OrdinaryAmendment holds the original input facts for a standalone ordinary
// money change, value observation, or debt movement. It does not reconstruct
// an absolute valuation from its delta, or permit a linked/managed/associated
// fee to be treated as an ordinary cash record.
type OrdinaryAmendment struct {
	Initial  historyapi.ChangeCommandRequest
	IDs      []domain.AccountID
	Holdings []domain.HoldingID
}

func (m OrdinaryAmendment) Includes(id domain.AccountID) bool {
	return slices.Contains(m.IDs, id)
}

func ordinaryMoneyShape(e domain.ActivityEffect, role domain.EffectRole, zeroAllowed bool) bool {
	return e.AccountID != nil && *e.AccountID != "" && e.Money != nil && (zeroAllowed || !e.Money.IsZero()) &&
		e.HoldingID == nil && e.InstrumentID == nil && e.Quantity == nil && e.CostUnitPrice == nil &&
		(e.Target == domain.EffectTargetAccountValue || e.Target == domain.EffectTargetAccountCash) &&
		e.Role == role && (e.Direction == domain.EffectAdded || e.Direction == domain.EffectRemoved)
}

func ordinaryMoneyReasons(kind domain.ActivityKind, liability bool) []domain.ActivityReason {
	if kind == domain.ActivityCashIn {
		if liability {
			return domain.LiabilityIncreaseReasons()
		}
		return domain.MoneyInReasons()
	}
	if liability {
		return domain.LiabilityDecreaseReasons()
	}
	return domain.MoneyOutReasons()
}

// OrdinaryAmendmentOf recognizes authoritative shape only, before account
// references are read. Account type, recorded class and linkage are checked
// by accounts below; actual replay/command eligibility belongs to application.
func OrdinaryAmendmentOf(activity domain.Activity) (OrdinaryAmendment, bool) {
	if activity.ReversesActivityID != nil || activity.ProductContext != nil ||
		activity.TradeDetail != nil || activity.DividendDetail != nil {
		return OrdinaryAmendment{}, false
	}
	effects := activity.Effects
	request := historyapi.ChangeCommandRequest{Reason: string(activity.Reason), Note: activity.Note}
	switch activity.Kind {
	case domain.ActivityCashIn, domain.ActivityCashOut:
		if len(effects) != 1 || !ordinaryMoneyShape(effects[0], domain.EffectRoleAmount, false) {
			return OrdinaryAmendment{}, false
		}
		e := effects[0]
		added := activity.Kind == domain.ActivityCashIn
		if (e.Direction == domain.EffectAdded) != added {
			return OrdinaryAmendment{}, false
		}
		if !(slices.Contains(ordinaryMoneyReasons(activity.Kind, false), activity.Reason) && e.Classification == domain.MoneyEffectClassification(activity.Reason, added, false)) &&
			!(slices.Contains(ordinaryMoneyReasons(activity.Kind, true), activity.Reason) && e.Classification == domain.MoneyEffectClassification(activity.Reason, added, true)) {
			return OrdinaryAmendment{}, false
		}
		request.Kind = historyapi.ChangeMoneyAdded
		if !added {
			request.Kind = historyapi.ChangeMoneyRemoved
		}
		request.AccountID, request.Amount, request.Currency = e.AccountID.String(), e.Money.CanonicalAmount(), e.Money.Currency().String()
		return OrdinaryAmendment{Initial: request, IDs: []domain.AccountID{*e.AccountID}}, true
	case domain.ActivityValueUpdate:
		if len(effects) > 1 || !slices.Contains(domain.ValueUpdateReasons(), activity.Reason) {
			return OrdinaryAmendment{}, false
		}
		var id domain.AccountID
		var currency domain.CurrencyCode
		if len(effects) == 1 {
			e := effects[0]
			if !ordinaryMoneyShape(e, domain.EffectRoleAmount, true) || e.Target != domain.EffectTargetAccountValue || e.Classification != domain.ClassificationRemeasurement {
				return OrdinaryAmendment{}, false
			}
			id, currency = *e.AccountID, e.Money.Currency()
		}
		var observation *domain.EndpointView
		for _, endpoint := range activity.Resulting {
			if endpoint.Target != domain.EffectTargetAccountValue || endpoint.AccountID == nil || *endpoint.AccountID == "" ||
				endpoint.Amount == "" || endpoint.Currency == "" || (id != "" && (id != *endpoint.AccountID || currency != endpoint.Currency)) {
				continue
			}
			if observation != nil { // never choose between contradictory absolute observations
				return OrdinaryAmendment{}, false
			}
			observation = &endpoint
		}
		if observation != nil {
			id, currency = *observation.AccountID, observation.Currency
			request.NewValue = observation.Amount
		}
		if id == "" || currency == "" {
			return OrdinaryAmendment{}, false
		}
		// A legacy record with a delta but no observation has an empty
		// NewValue, matching Wails' explicit-input path.
		request.Kind, request.AccountID, request.NewValueCurrency = historyapi.ChangeValueUpdate, id.String(), currency.String()
		return OrdinaryAmendment{Initial: request, IDs: []domain.AccountID{id}}, true
	case domain.ActivityDebtDraw, domain.ActivityDebtPayment:
		draw := activity.Kind == domain.ActivityDebtDraw
		if activity.Reason != domain.ReasonPrincipal || len(effects) < 2 || len(effects) > 3 || (draw && len(effects) != 2) {
			return OrdinaryAmendment{}, false
		}
		debt, cash := effects[0], effects[1]
		if !ordinaryMoneyShape(debt, domain.EffectRoleDebt, false) || !ordinaryMoneyShape(cash, domain.EffectRolePrincipal, false) ||
			debt.Target != domain.EffectTargetAccountValue || *debt.AccountID == *cash.AccountID ||
			debt.Classification != domain.ClassificationDebtPrincipal || cash.Classification != domain.ClassificationDebtPrincipal ||
			debt.Direction != cash.Direction || (debt.Direction == domain.EffectAdded) != draw ||
			debt.Money.Currency() != cash.Money.Currency() || debt.Money.CanonicalAmount() != cash.Money.CanonicalAmount() {
			return OrdinaryAmendment{}, false
		}
		request.Kind = historyapi.ChangeDebtDraw
		if !draw {
			request.Kind = historyapi.ChangeDebtPayment
		}
		request.DebtAccountID, request.CashAccountID = debt.AccountID.String(), cash.AccountID.String()
		request.Principal, request.PrincipalCurrency = debt.Money.CanonicalAmount(), debt.Money.Currency().String()
		request.Reason = ""
		if len(effects) == 3 {
			fee := effects[2]
			if !ordinaryMoneyShape(fee, domain.EffectRoleFee, false) || fee.Target != cash.Target || fee.Direction != domain.EffectRemoved ||
				fee.Classification != domain.ClassificationFee || *fee.AccountID != *cash.AccountID || fee.Money.Currency() != cash.Money.Currency() {
				return OrdinaryAmendment{}, false
			}
			request.InterestOrFee, request.InterestOrFeeCurrency = fee.Money.CanonicalAmount(), fee.Money.Currency().String()
		}
		return OrdinaryAmendment{Initial: request, IDs: []domain.AccountID{*debt.AccountID, *cash.AccountID}}, true
	case domain.ActivityCashTransfer, domain.ActivityFXConversion:
		movement, ok := CashAmendment(activity)
		if !ok || !movement.Paired() {
			return OrdinaryAmendment{}, false
		}
		from, to := movement.Principal, movement.Received
		request.Reason = ""
		ids := []domain.AccountID{*from.AccountID}
		if activity.Kind == domain.ActivityCashTransfer {
			request.Kind, request.FromAccountID, request.ToAccountID = historyapi.ChangeCashTransfer, from.AccountID.String(), to.AccountID.String()
			request.Sent, request.SentCurrency = from.Money.CanonicalAmount(), from.Money.Currency().String()
			request.Received, request.ReceivedCurrency = to.Money.CanonicalAmount(), to.Money.Currency().String()
			ids = append(ids, *to.AccountID)
		} else {
			request.Kind, request.AccountID = historyapi.ChangeFXConversion, from.AccountID.String()
			request.Sold, request.SoldCurrency = from.Money.CanonicalAmount(), from.Money.Currency().String()
			request.Bought, request.BoughtCurrency = to.Money.CanonicalAmount(), to.Money.Currency().String()
		}
		if movement.Fee.Money != nil {
			request.Fee, request.FeeCurrency = movement.Fee.Money.CanonicalAmount(), movement.Fee.Money.Currency().String()
		}
		return OrdinaryAmendment{Initial: request, IDs: ids}, true
	case domain.ActivityPositionTransfer:
		request.Reason = ""
		quantityLeg := func(e domain.ActivityEffect) bool {
			return e.Target == domain.EffectTargetHoldingQuantity && e.HoldingID != nil && *e.HoldingID != "" &&
				e.InstrumentID != nil && *e.InstrumentID != "" && e.Quantity != nil && !e.Quantity.IsZero() && e.AccountID == nil && e.Money == nil
		}
		if custody, ok := CustodyAmendment(activity); ok {
			from, to := custody.From, custody.To
			if !quantityLeg(from) || !quantityLeg(to) || from.Direction != domain.EffectRemoved || to.Direction != domain.EffectAdded ||
				from.Classification != domain.ClassificationInternalTransfer || to.Classification != domain.ClassificationInternalTransfer ||
				*from.HoldingID == *to.HoldingID || *from.InstrumentID != *to.InstrumentID ||
				from.Quantity.Canonical() != to.Quantity.Canonical() || from.CostUnitPrice != nil || to.CostUnitPrice != nil {
				return OrdinaryAmendment{}, false
			}
			request.Kind, request.FromHoldingID, request.ToHoldingID = historyapi.ChangePositionTransfer, from.HoldingID.String(), to.HoldingID.String()
			request.Quantity = from.Quantity.Canonical()
			return OrdinaryAmendment{Initial: request, Holdings: []domain.HoldingID{*from.HoldingID, *to.HoldingID}}, true
		}
		if len(effects) == 1 && activity.Reason == domain.ReasonReconciliation {
			e := effects[0]
			if !quantityLeg(e) || e.Role != domain.EffectRoleQuantity || e.Classification != domain.ClassificationRemeasurement ||
				(e.Direction != domain.EffectAdded && e.Direction != domain.EffectRemoved) ||
				(e.Direction == domain.EffectRemoved && e.CostUnitPrice != nil) {
				return OrdinaryAmendment{}, false
			}
			request.Kind, request.HoldingID, request.Quantity = historyapi.ChangePositionAdjustment, e.HoldingID.String(), e.Quantity.Canonical()
			request.Added = e.Direction == domain.EffectAdded
			if e.CostUnitPrice != nil {
				request.UnitCost = e.CostUnitPrice.Canonical()
			}
			return OrdinaryAmendment{Initial: request, Holdings: []domain.HoldingID{*e.HoldingID}}, true
		}
	}
	return OrdinaryAmendment{}, false
}

// The original endpoints may be archived for a historical correction. Undo
// requires current writable endpoints; the application performs the actual
// replay/undo and independently rejects every reconciliation-linked activity.
func (m OrdinaryAmendment) accounts(ctx context.Context, reader interface {
	reconciliationActivityReader
	holdingReferenceReader
}, activity domain.Activity, rows []domain.AccountRecord) (bool, bool, error) {
	if len(m.Holdings) != 0 {
		holdings, err := LoadHoldingReferences(ctx, reader, rows)
		if err != nil {
			return false, false, err
		}
		found := map[domain.HoldingID]domain.AccountID{}
		active := true
		for _, row := range rows {
			for _, holding := range holdings[row.Account.ID] {
				if slices.Contains(m.Holdings, holding.ID) {
					found[holding.ID] = row.Account.ID
					active = active && row.Account.ArchivedAt == nil && holding.ArchivedAt == nil
				}
			}
		}
		if len(found) != len(m.Holdings) {
			return false, false, nil
		}
		if len(m.Holdings) == 2 && found[m.Holdings[0]] == found[m.Holdings[1]] {
			return false, false, nil
		}
		for _, id := range found {
			linked, err := reader.HasReconciliationActivityLink(ctx, id, activity.ID)
			if err != nil || linked {
				return false, false, err
			}
		}
		return true, active, nil
	}
	accounts := map[domain.AccountID]domain.Account{}
	active := true
	for _, row := range rows {
		if m.Includes(row.Account.ID) {
			accounts[row.Account.ID] = row.Account
			active = active && row.Account.ArchivedAt == nil
		}
	}
	if len(accounts) != len(m.IDs) {
		return false, false, nil
	}
	for _, effect := range activity.Effects {
		account, ok := accounts[*effect.AccountID]
		if !ok || (account.TrackingMode == domain.TrackingHoldings) != (effect.Target == domain.EffectTargetAccountCash) ||
			(account.TrackingMode != domain.TrackingHoldings && account.DefaultCurrency != effect.Money.Currency()) {
			return false, false, nil
		}
	}
	account := accounts[m.IDs[0]]
	switch activity.Kind {
	case domain.ActivityCashIn, domain.ActivityCashOut:
		effect := activity.Effects[0]
		added := activity.Kind == domain.ActivityCashIn
		if !slices.Contains(ordinaryMoneyReasons(activity.Kind, account.IsLiability()), activity.Reason) ||
			effect.Classification != domain.MoneyEffectClassification(activity.Reason, added, account.IsLiability()) {
			return false, false, nil
		}
	case domain.ActivityValueUpdate:
		if account.TrackingMode == domain.TrackingHoldings || account.DefaultCurrency.String() != m.Initial.NewValueCurrency {
			return false, false, nil
		}
	case domain.ActivityDebtDraw, domain.ActivityDebtPayment:
		if !account.IsLiability() || accounts[m.IDs[1]].IsLiability() {
			return false, false, nil
		}
	case domain.ActivityCashTransfer, domain.ActivityFXConversion:
		for _, id := range m.IDs {
			if accounts[id].IsLiability() {
				return false, false, nil
			}
		}
	}
	for _, id := range m.IDs {
		linked, err := reader.HasReconciliationActivityLink(ctx, id, activity.ID)
		if err != nil || linked {
			return false, false, err
		}
	}
	return true, active, nil
}

func (m OrdinaryAmendment) replacement(amounts AmendmentInput) historyapi.ChangeCommandRequest {
	request := m.Initial
	switch request.Kind {
	case historyapi.ChangeValueUpdate:
		request.NewValue = strings.TrimSpace(amounts.Amount)
	case historyapi.ChangeDebtDraw, historyapi.ChangeDebtPayment:
		request.Principal = strings.TrimSpace(amounts.Amount)
		if request.Kind == historyapi.ChangeDebtPayment {
			request.InterestOrFee, request.InterestOrFeeCurrency = strings.TrimSpace(amounts.Fee), request.PrincipalCurrency
		}
	case historyapi.ChangeCashTransfer:
		request.Sent, request.Received, request.Fee = strings.TrimSpace(amounts.Amount), strings.TrimSpace(amounts.Received), strings.TrimSpace(amounts.Fee)
		request.FeeCurrency = request.SentCurrency
		if request.SentCurrency == request.ReceivedCurrency {
			request.Received = request.Sent
		}
	case historyapi.ChangeFXConversion:
		request.Sold, request.Bought, request.Fee = strings.TrimSpace(amounts.Amount), strings.TrimSpace(amounts.Received), strings.TrimSpace(amounts.Fee)
		request.FeeCurrency = request.SoldCurrency
	case historyapi.ChangePositionAdjustment:
		request.Quantity = strings.TrimSpace(amounts.Amount)
	default:
		request.Amount = strings.TrimSpace(amounts.Amount)
	}
	if note := strings.TrimSpace(amounts.Note); note != "" {
		request.Note = &note
	}
	return request
}

func (m OrdinaryAmendment) unchanged(command any) bool {
	sameNote := func(note *string) bool {
		value := func(note *string) string {
			if note == nil {
				return ""
			}
			return strings.TrimSpace(*note)
		}
		return value(note) == value(m.Initial.Note)
	}
	sameMoney := func(amount domain.Money, value, currency string) bool {
		return amount.CanonicalAmount() == value && amount.Currency().String() == currency
	}
	switch in := command.(type) {
	case domain.MoneyAddedInput:
		return m.Initial.Kind == historyapi.ChangeMoneyAdded && in.AccountID.String() == m.Initial.AccountID && string(in.Reason) == m.Initial.Reason &&
			sameMoney(in.Amount, m.Initial.Amount, m.Initial.Currency) && sameNote(in.Note)
	case domain.MoneyRemovedInput:
		return m.Initial.Kind == historyapi.ChangeMoneyRemoved && in.AccountID.String() == m.Initial.AccountID && string(in.Reason) == m.Initial.Reason &&
			in.HoldingID == nil && sameMoney(in.Amount, m.Initial.Amount, m.Initial.Currency) && sameNote(in.Note)
	case domain.ValueUpdateInput:
		return m.Initial.Kind == historyapi.ChangeValueUpdate && in.AccountID.String() == m.Initial.AccountID && string(in.Reason) == m.Initial.Reason &&
			sameMoney(in.NewValue, m.Initial.NewValue, m.Initial.NewValueCurrency) && sameNote(in.Note)
	case domain.DebtDrawInput:
		return m.Initial.Kind == historyapi.ChangeDebtDraw && in.DebtAccountID.String() == m.Initial.DebtAccountID && in.CashAccountID.String() == m.Initial.CashAccountID &&
			sameMoney(in.Principal, m.Initial.Principal, m.Initial.PrincipalCurrency) && sameNote(in.Note)
	case domain.DebtPaymentInput:
		fee := in.InterestOrFee
		feeUnchanged := (fee == nil || fee.IsZero()) && m.Initial.InterestOrFee == "" ||
			fee != nil && sameMoney(*fee, m.Initial.InterestOrFee, m.Initial.InterestOrFeeCurrency)
		return m.Initial.Kind == historyapi.ChangeDebtPayment && in.DebtAccountID.String() == m.Initial.DebtAccountID && in.CashAccountID.String() == m.Initial.CashAccountID &&
			sameMoney(in.Principal, m.Initial.Principal, m.Initial.PrincipalCurrency) && feeUnchanged && sameNote(in.Note)
	case domain.CashTransferInput:
		fee := in.Fee
		feeUnchanged := fee == nil || fee.IsZero() && m.Initial.Fee == "" || fee != nil && sameMoney(*fee, m.Initial.Fee, m.Initial.FeeCurrency)
		return m.Initial.Kind == historyapi.ChangeCashTransfer && in.FromAccountID.String() == m.Initial.FromAccountID && in.ToAccountID.String() == m.Initial.ToAccountID &&
			sameMoney(in.Sent, m.Initial.Sent, m.Initial.SentCurrency) && sameMoney(in.Received, m.Initial.Received, m.Initial.ReceivedCurrency) && feeUnchanged && sameNote(in.Note)
	case domain.FXConversionInput:
		fee := in.Fee
		feeUnchanged := (fee == nil || fee.IsZero()) && m.Initial.Fee == "" || fee != nil && sameMoney(*fee, m.Initial.Fee, m.Initial.FeeCurrency)
		return m.Initial.Kind == historyapi.ChangeFXConversion && in.AccountID.String() == m.Initial.AccountID &&
			sameMoney(in.Sold, m.Initial.Sold, m.Initial.SoldCurrency) && sameMoney(in.Bought, m.Initial.Bought, m.Initial.BoughtCurrency) && feeUnchanged && sameNote(in.Note)
	case domain.PositionTransferInput:
		return m.Initial.Kind == historyapi.ChangePositionTransfer && in.FromHoldingID.String() == m.Initial.FromHoldingID &&
			in.ToHoldingID.String() == m.Initial.ToHoldingID && in.Quantity.Canonical() == m.Initial.Quantity && sameNote(in.Note)
	case domain.PositionAdjustmentInput:
		cost := ""
		if in.UnitCost != nil {
			cost = in.UnitCost.Canonical()
		}
		return m.Initial.Kind == historyapi.ChangePositionAdjustment && in.HoldingID.String() == m.Initial.HoldingID &&
			in.Quantity.Canonical() == m.Initial.Quantity && in.Added == m.Initial.Added && cost == m.Initial.UnitCost && sameNote(in.Note)
	}
	return false
}

func ordinaryAmendmentTarget(ctx context.Context, ledger AmendmentLedger, activity domain.Activity, amendment OrdinaryAmendment) (bool, error) {
	rows, err := ledger.ListAccounts(ctx, domain.AccountFilter{AccountIDs: amendment.IDs, IncludeArchived: true})
	if err != nil {
		return false, err
	}
	ok, active, err := amendment.accounts(ctx, ledger, activity, rows)
	if err == nil && !ok {
		err = &domain.Error{Code: domain.ErrInvalidChange, Field: "activityId"}
	}
	return active, err
}
