package desktop

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
	wailsinstrument "github.com/waltwang/nestworth-go/internal/wailsapi/instrument"
)

type catalogMetalTestProvider struct{}

func (catalogMetalTestProvider) Key() string { return application.YahooFinanceProviderKey }
func (catalogMetalTestProvider) Capabilities() application.MarketDataCapabilities {
	return application.MarketDataCapabilities{LatestInstrument: true}
}
func (catalogMetalTestProvider) LatestInstrument(_ context.Context, id application.InstrumentMarketIdentity) (application.LatestInstrumentQuote, error) {
	price := "3110.34768"
	if id.ProviderSymbol == domain.MetalProviderSymbol("silver") {
		price = "31.1034768"
	}
	raw, err := domain.ParseUnitPrice(price)
	return application.LatestInstrumentQuote{
		Price: raw, Currency: "USD", SourceKey: application.YahooFinanceProviderKey,
		QuotedAt: time.Date(2026, 11, 29, 22, 0, 0, 0, time.UTC),
	}, err
}
func (catalogMetalTestProvider) LatestFX(context.Context, application.FXMarketIdentity) (application.LatestFXQuote, error) {
	return application.LatestFXQuote{}, &domain.Error{Code: domain.ErrUnavailable}
}

func TestPortfolioCatalogMetalPreviewMatchesWailsConversionEvidence(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	registry := application.NewMarketDataRegistry(catalogMetalTestProvider{})
	db, _, seed := openStage6Database(t, filepath.Join(t.TempDir(), "metal-preview.db"), clock, registry)
	if err := seed.CompleteOnboarding(ctx, application.OnboardingInput{HouseholdName: "Synthetic metal preview", BaseCurrency: "USD", MemberNames: []string{"Sample owner"}}); err != nil {
		t.Fatal(err)
	}
	for _, currency := range []string{"EUR", "TWD"} {
		if _, err := seed.SetFXPreference(ctx, "USD", currency, "manual"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := seed.AppendManualFXQuote(ctx, "USD", "EUR", "1.25", "2026-11-30T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	fixture := stage6SeedBytes(t, db)
	_, _, gio := openStage6Database(t, writeStage6Fixture(t, filepath.Join(t.TempDir(), "gio"), fixture), clock, registry)
	_, _, wails := openStage6Database(t, writeStage6Fixture(t, filepath.Join(t.TempDir(), "wails"), fixture), clock, registry)
	page := newPortfolioPage(ctx, gio, func() {})
	loc := time.FixedZone("SGT", 8*60*60)
	view := ui.View{Theme: ui.NewTheme(), Language: i18n.English, Colors: &lightPalette,
		DecimalSeparator: ".", GroupingSeparator: ",", TimeLocation: loc,
		DateFormat: settings.DateFormatISO, TimeFormat: settings.TimeFormat24,
	}
	for _, tc := range []struct {
		template, unit, currency, price, unitLabel, raw, rawDisplay, rate, rateDisplay string
	}{
		{"gold", "g", "EUR", "125", "per gram", "3110.34768", "US$3,110.34768", "1.25", "1 USD = 1.25 EUR"},
		{"silver", "troy_oz", "USD", "31.1034768", "per troy ounce", "31.1034768", "US$31.1034768", "1", "1 USD = 1 USD"},
		{"silver", "g", "TWD", "", "", "", "", "", ""},
	} {
		t.Run(tc.template+"/"+tc.unit+"/"+tc.currency, func(t *testing.T) {
			wailsPreview, err := wailsinstrument.NewService(wails).PreviewMetalQuote(ctx, tc.template, tc.unit, tc.currency)
			draft := newPortfolioCatalogDraft(domain.Instrument{}, nil)
			draft.config.template, draft.config.unit, draft.config.currency = tc.template, tc.unit, domain.CurrencyCode(tc.currency)
			page.previewCatalogMetal(draft)
			page.workers.Wait()
			draft.config.poll()
			gtx := chartTableContext(580)
			page.layoutCatalogMetalPreview(gtx, view, draft)
			var router input.Router
			router.Frame(gtx.Ops)
			if tc.price == "" {
				if err == nil {
					t.Fatal("Wails returned a converted quote without FX")
				}
				assertPageLabel(t, &router, "The reference price is unavailable.")
				if len(semanticBoundsContaining(&router, "Conversion details")) != 0 {
					t.Fatal("Gio rendered conversion evidence without a quote")
				}
				return
			}
			if err != nil || wailsPreview.UnitPrice != tc.price || wailsPreview.Currency != tc.currency || wailsPreview.QuantityUnit != tc.unit ||
				!strings.Contains(wailsPreview.ConversionJSON, `"rawPrice":"`+tc.raw+`"`) ||
				!strings.Contains(wailsPreview.ConversionJSON, `"fxRate":"`+tc.rate+`"`) {
				t.Fatalf("Wails preview = %+v, %v", wailsPreview, err)
			}
			assertPageLabelContains(t, &router, "Current price", tc.currency, tc.price, tc.unitLabel)
			assertPageLabel(t, &router, "Conversion details")
			assertPageLabelContains(t, &router, "Original quote", tc.rawDisplay, "per troy ounce")
			assertPageLabelContains(t, &router, "Exchange rate", tc.rateDisplay)
			assertPageLabelContains(t, &router, "Metal quote time", "2026-11-30", "06:00")
			if tc.currency == "EUR" {
				assertPageLabelContains(t, &router, "Exchange rate time", "2026-11-30", "08:00")
			} else if len(semanticBoundsContaining(&router, "Exchange rate time")) != 0 {
				t.Fatal("an identity rate has no observed FX time")
			}
		})
	}
}
