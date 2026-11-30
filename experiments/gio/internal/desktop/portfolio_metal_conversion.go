package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/format"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
)

func metalConversionRows(view ui.View, stored string) []ui.ColumnChild {
	var evidence struct {
		Policy      string    `json:"policy"`
		RawPrice    string    `json:"rawPrice"`
		RawCurrency string    `json:"rawCurrency"`
		RawUnit     string    `json:"rawUnit"`
		RawQuotedAt time.Time `json:"rawQuotedAt"`
		FXRate      string    `json:"fxRate"`
		FXQuotedAt  time.Time `json:"fxQuotedAt"`
		Currency    string    `json:"currency"`
	}
	if stored == "" || jsoncodec.Unmarshal([]byte(stored), &evidence) != nil ||
		evidence.Policy != domain.MetalConversionPolicy || evidence.RawCurrency != "USD" || evidence.RawUnit != domain.TroyOunceQuantityUnit ||
		evidence.RawPrice == "" || evidence.FXRate == "" || evidence.Currency == "" {
		return nil
	}
	l := view.Language
	prefs := marketNumberPreferences(view)
	raw := format.QuotePrice(evidence.RawPrice, evidence.RawCurrency, prefs)
	raw = fmt.Sprintf(l.Text(i18n.QuoteHistoryPerOunce), raw)
	rows := []ui.ColumnChild{
		ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.PortfolioMetalConversion), view.Colors.Ink)),
		ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.PortfolioMetalOriginal), raw), view.Colors.SecondaryInk)),
		ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.PortfolioMetalRate), format.ExactDecimal(evidence.FXRate, prefs), evidence.Currency), view.Colors.SecondaryInk)),
	}
	for _, stamp := range []struct {
		label i18n.MessageID
		at    time.Time
	}{
		{i18n.PortfolioMetalRawTime, evidence.RawQuotedAt},
		{i18n.PortfolioMetalFXTime, evidence.FXQuotedAt},
	} {
		if text := strings.TrimPrefix(portfolioQuoteStamp(view, "", "", stamp.at), " · "); text != "" {
			rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(stamp.label), text), view.Colors.SecondaryInk)))
		}
	}
	return rows
}
