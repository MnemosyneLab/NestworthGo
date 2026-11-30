package desktop

import (
	"image"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func TestLedgerFXReferenceUpdateIsExplicitSourceAwareAndCancellable(t *testing.T) {
	ctx := t.Context()
	app, _, _, _ := openExistingBuyFixture(t)
	provider := &refreshTestProvider{now: accountTestClock, cancelFirstLatest: true}
	app.SetMarketDataRegistry(application.NewMarketDataRegistryWithDefault(provider.Key(), provider))
	if err := app.SetFXProvider(provider.Key()); err != nil {
		t.Fatal(err)
	}
	for currency, source := range map[string]string{"JPY": "manual", "SGD": "agent"} {
		if _, err := app.SetFXPreference(ctx, "USD", currency, source); err != nil {
			t.Fatal(err)
		}
	}
	fault := &cashMovementFault{Service: app}
	c, _, h, finish := cashMovementHarness(t, fault)
	h.size = image.Pt(1040, 920)
	h.click("Record change", false)
	h.click("Record conversion", false)
	finish()
	d := c.draft
	choose := func(currency string) {
		t.Helper()
		pickAccountReference(h, "Bought currency", currency, currency)
		finish()
	}
	label := func(s string) { t.Helper(); assertPageLabel(t, &h.router, s) }
	choose("EUR")
	label("No saved FX quote for this pair. Enter both amounts.")
	if provider.latestCalls.Load() != 0 {
		t.Fatal("opening a missing quote draft fetched a provider")
	}
	h.click("Update this quote", false)
	// The first local substitute blocks until cancellation. Do not wait
	// on the worker until the user-facing Cancel has been exercised.
	deadline := time.Now().Add(3 * time.Second)
	for provider.latestCalls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if provider.latestCalls.Load() != 1 {
		t.Fatal("explicit Update did not request the selected pair")
	}
	h.frame()
	h.click("Cancel refresh", false)
	finish()
	label("Latest refresh cancelled.")
	if quotes, err := app.FXQuoteHistory(ctx); err != nil || len(quotes) != 0 || len(fault.attempts) != 0 {
		t.Fatalf("cancelled refresh wrote a quote or financial operation: %+v / %v", quotes, err)
	}
	// The expressly selected provider preference can persist, like Wails,
	// while an unrelated financial draft remains untouched.
	prefs, err := app.ListFXPreferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, preference := range prefs {
		found = found || preference.CurrencyA == "EUR" && preference.CurrencyB == "USD" && preference.SourceKind == domain.QuoteSourceProvider
	}
	if !found {
		t.Fatal("explicit missing-pair provider choice was not retained")
	}
	choose("JPY")
	label("Add a manual FX quote in Market Data.")
	if findPageLabel(&h.router, "Update this quote") != nil {
		t.Fatal("manual pair exposed provider refresh")
	}
	choose("SGD")
	label("Ask an Agent to supply this FX quote through MCP.")
	if findPageLabel(&h.router, "Update this quote") != nil || provider.latestCalls.Load() != 1 {
		t.Fatal("Agent source exposed or requested a provider")
	}

	choose("EUR")
	h.click("Update this quote", false)
	finish()
	if d.fx.value == nil || d.fx.value.Rate.Canonical() != "140.4321" || d.fx.value.SourceKind != domain.QuoteSourceProvider ||
		provider.latestCalls.Load() != 2 {
		t.Fatalf("explicit retry = %+v, provider calls %d", d.fx.value, provider.latestCalls.Load())
	}
	setBankField(h, "Sold amount · USD", &d.amount, "1")
	h.click("Fill from reference rate", false)
	finish()
	if d.received.Text() != "140.43" || d.amount.Text() != "1" || d.review != nil {
		t.Fatalf("updated local quote suggestion = %q / %q", d.amount.Text(), d.received.Text())
	}
	h.click("Cancel", false)
	finish()
	if c.draft != nil || len(fault.attempts) != 0 {
		t.Fatal("quote update or draft cancellation issued a financial write")
	}
}
