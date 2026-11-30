package history

import (
	"testing"

	"github.com/waltwang/nestworth-go/internal/domain"
)

func TestTradeReferenceAmountBankRoundingAndBounds(t *testing.T) {
	for _, tc := range []struct {
		qty, gross, price, cur, wantQty, wantGross string
		fail                                       bool
	}{
		{"2.5", "", "40", "USD", "", "100", false},
		{"2.500125", "", "40", "USD", "", "100", false}, // exact .005 tie to even
		{"2.500375", "", "40", "USD", "", "100.02", false},
		{"", "1", "3", "USD", "0.33333333", "", false},
		{"", "20", "8", "JPY", "2.5", "", false},
		{"", "1", "200000000", "USD", "", "", true}, // half of one quantity unit rounds to zero
		{"1", "10", "10", "USD", "", "", true},
		{"", "", "10", "USD", "", "", true},
		{"invalid", "", "10", "USD", "", "", true},
		{"1", "", "0", "USD", "", "", true},
	} {
		price, err := domain.ParseUnitPrice(tc.price)
		if err != nil {
			t.Fatal(err)
		}
		q, g, err := TradeReferenceAmount(tc.qty, tc.gross, domain.CurrencyCode(tc.cur), domain.InstrumentQuote{Currency: domain.CurrencyCode(tc.cur), UnitPrice: price})
		if (err != nil) != tc.fail || q != tc.wantQty || g != tc.wantGross {
			t.Errorf("%+v: %s %s %v", tc, q, g, err)
		}
	}
}
