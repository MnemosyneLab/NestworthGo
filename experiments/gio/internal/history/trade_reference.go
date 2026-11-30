package history

import (
	"strings"

	"github.com/shopspring/decimal"
	"github.com/waltwang/nestworth-go/internal/domain"
)

// TradeReferenceAmount fills a single empty/zero draft side from a saved
// current quote. Like Wails' draft calculator, gross rounds to the currency's
// minor units and quantity to eight places. It never prices or posts a trade:
// the reviewed command remains the authority for validation and settlement.
func TradeReferenceAmount(quantity, gross string, currency domain.CurrencyCode, quote domain.InstrumentQuote) (newQuantity, newGross string, err error) {
	quantity, gross = strings.TrimSpace(quantity), strings.TrimSpace(gross)
	if quantity == "" {
		quantity = "0"
	}
	if gross == "" {
		gross = "0"
	}
	q, qerr := domain.ParseQuantity(quantity)
	m, merr := domain.ParseMoney(gross, currency)
	price := quote.UnitPrice.Decimal()
	if qerr != nil || merr != nil || currency != quote.Currency || !price.IsPositive() || q.IsZero() == m.IsZero() {
		return "", "", &domain.Error{Code: domain.ErrValidation}
	}
	if !q.IsZero() {
		v := q.Decimal().Mul(price).RoundBank(int32(domain.CurrencyFractionDigits(currency)))
		if !v.IsPositive() {
			return "", "", &domain.Error{Code: domain.ErrNoChange}
		}
		money, err := domain.NewMoney(v, currency)
		if err != nil {
			return "", "", err
		}
		return "", money.CanonicalAmount(), nil
	}
	// Divide directly at quantity scale, preserving exact half-even ties.
	v := dividePositiveRoundBank(m.Amount(), price, 8)
	if !v.IsPositive() {
		return "", "", &domain.Error{Code: domain.ErrNoChange}
	}
	units, err := domain.NewQuantity(v)
	if err != nil {
		return "", "", err
	}
	return units.Canonical(), "", nil
}

func dividePositiveRoundBank(numerator, divisor decimal.Decimal, places int32) decimal.Decimal {
	units, remainder := numerator.Shift(places).QuoRem(divisor, 0)
	if tie := remainder.Add(remainder).Cmp(divisor); tie > 0 || tie == 0 && units.Coefficient().Bit(0) == 1 {
		units = units.Add(decimal.NewFromInt(1))
	}
	return units.Shift(-places)
}
