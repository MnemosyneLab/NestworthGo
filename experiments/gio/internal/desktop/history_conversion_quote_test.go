package desktop

import (
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/internal/domain"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
	quoteapi "github.com/waltwang/nestworth-go/internal/wailsapi/quote"
	"github.com/waltwang/nestworth-go/internal/wailsapi/wire"
)

func TestConversionQuoteFillsDraftAndPreservesExecution(t *testing.T) {
	ctx := t.Context()
	app, storage, paths, ids := openExistingBuyFixture(t)
	ref, _, _, refIDs := openExistingBuyFixture(t)
	quote := appendTransferReference(t, app)
	appendTransferReference(t, ref)
	fault := &cashMovementFault{Service: app}
	c, page, h, finish := cashMovementHarness(t, fault)
	click := func(label string) { t.Helper(); h.click(label, false); finish() }
	require := func(label string) { t.Helper(); assertPageLabel(t, &h.router, label) }
	prepare := func() *cashMovementDraft {
		t.Helper()
		click("Record change")
		click("Record conversion")
		pickAccountReference(h, "Bought currency", "EUR", "EUR")
		finish()
		require("Latest reference · 1 EUR = 1.2 USD")
		return c.draft
	}
	before := app.MobileDataVersion()
	d := prepare()
	wantQuote, err := quoteapi.NewService(ref).CurrentFXQuote(ctx, "USD", "EUR")
	if err != nil || wantQuote == nil || d.fx.value == nil || d.fx.value.ID != quote.ID ||
		d.fx.value.Rate.Canonical() != wantQuote.Rate || d.fx.value.BaseCurrency.String() != wantQuote.BaseCurrency {
		t.Fatalf("conversion reference differs from shared lookup: %+v / %+v / %v", d.fx.value, wantQuote, err)
	}
	click("Fill from reference rate")
	require("Enter one amount first.")
	setBankField(h, "Sold amount · USD", &d.amount, "0.0001")
	click("Fill from reference rate")
	require("The estimate is below one minor unit or exceeds the allowed amount.")
	setBankField(h, "Sold amount · USD", &d.amount, "12")
	click("Fill from reference rate")
	if d.received.Text() != "10" {
		t.Fatalf("reverse quote suggestion = %q, want 10", d.received.Text())
	}
	click("Fill from reference rate")
	require("Clear one amount to calculate it.")
	setBankField(h, "Sold amount · USD", &d.amount, "")
	click("Fill from reference rate")
	if d.amount.Text() != "12" || d.received.Text() != "10" {
		t.Fatalf("forward quote suggestion = %q / %q", d.amount.Text(), d.received.Text())
	}
	click("Cancel")
	if c.draft != nil || len(fault.attempts) != 0 || app.MobileDataVersion() != before {
		t.Fatal("calculating/cancelling wrote ledger facts")
	}
	d = prepare()
	setBankField(h, "Sold amount · USD", &d.amount, "12")
	click("Fill from reference rate")
	setBankField(h, "Bought amount · EUR", &d.received, "9.5")
	setBankField(h, "Fee in source currency (optional) · USD", &d.fee, "0.25")
	req := historyapi.ChangeCommandRequest{Kind: historyapi.ChangeFXConversion,
		AccountID: refIDs.account.String(), Sold: "12", SoldCurrency: "USD",
		Bought: "9.5", BoughtCurrency: "EUR", Fee: "0.25", FeeCurrency: "USD",
		EffectiveAt: d.effectiveAt().Format(time.RFC3339Nano), MutationID: domain.NewMutationID().String()}
	click("Preview conversion")
	if d.review == nil {
		t.Fatal("valid conversion did not reach preview")
	}
	adapter := historyapi.NewService(ref)
	want, err := adapter.PreviewChange(ctx, req)
	got := wire.FromReviewedChangePreview(d.review.Preview)
	if err != nil || want.DerivedRate == nil || got.DerivedRate == nil || *got.DerivedRate != *want.DerivedRate ||
		len(got.Resulting) != len(want.Resulting) {
		t.Fatalf("reviewed execution differs from Wails: %+v / %+v / %v", got, want, err)
	}
	for i, result := range got.Resulting {
		if result.Amount != want.Resulting[i].Amount || result.Currency != want.Resulting[i].Currency {
			t.Fatalf("resulting balance differs: %+v / %+v", result, want.Resulting[i])
		}
	}
	click("Confirm conversion")
	require("Conversion posted.")
	if len(fault.attempts) != 1 {
		t.Fatalf("confirmed conversions = %d", len(fault.attempts))
	}
	if _, err := adapter.RecordChange(ctx, req); err != nil {
		t.Fatal(err)
	}
	id := page.reads.detail.id
	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := reopenBaselineProfile(t, paths)
	wantCash := map[domain.CurrencyCode]string{"USD": "143.75", "EUR": "9.5"}
	assertNativeTradeCash(t, reopened, ids.account, wantCash)
	assertNativeTradeCash(t, ref, refIDs.account, wantCash)
	activity, err := reopened.Activity(ctx, id)
	if err != nil || activity.Kind != domain.ActivityFXConversion || activity.TransactionFXRate == nil ||
		activity.TransactionFXRate.Canonical() != *want.DerivedRate {
		t.Fatalf("saved actual conversion = %+v / %v", activity, err)
	}
	quotes, err := reopened.FXQuoteHistory(ctx)
	if err != nil || len(quotes) != 1 || quotes[0].ID != quote.ID || quotes[0].Rate.Canonical() != "1.2" {
		t.Fatalf("calculator changed the saved quote: %+v / %v", quotes, err)
	}
}

func TestConversionQuoteIgnoresStaleReadAndMissingPair(t *testing.T) {
	app, _, _, _ := openExistingBuyFixture(t)
	appendTransferReference(t, app)
	fault := &transferQuoteReadFault{
		cashMovementFault: &cashMovementFault{Service: app},
		first:             make(chan struct{}), release: make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(fault.release) })
	c, _, h, finish := cashMovementHarness(t, fault)
	t.Cleanup(release)
	h.click("Record change", false)
	h.click("Record conversion", false)
	finish()
	before := app.MobileDataVersion()
	// Both the open popup and the other currency trigger can display EUR.
	// Select the filtered currency by keyboard, as the existing currency
	// picker regression does, rather than clicking an ambiguous text node.
	pickCurrency := func(field, code string) {
		t.Helper()
		h.click(field, true)
		h.router.Queue(key.EditEvent{Text: code})
		h.frame()
		h.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press, Modifiers: key.ModAlt})
		h.frame()
		h.press(key.NameReturn)
		h.frame()
	}
	pickCurrency("Bought currency", "EUR")
	select {
	case <-fault.first:
	case <-time.After(3 * time.Second):
		t.Fatal("conversion quote was not requested")
	}
	pickCurrency("Sold currency", "EUR")
	if c.draft.currency != "EUR" || c.draft.toCurrency != "" || c.draft.fx.pair != (transferPair{}) ||
		c.draft.fx.pending != nil || findPageLabel(&h.router, "Fill from reference rate") != nil {
		t.Fatalf("same-currency conversion retained its quote: sold=%s bought=%s pair=%+v", c.draft.currency, c.draft.toCurrency, c.draft.fx.pair)
	}
	pickCurrency("Sold currency", "USD")
	pickCurrency("Bought currency", "EUR")
	release()
	finish()
	assertPageLabel(t, &h.router, "Could not read the saved FX quote.")
	if c.draft.fx.value != nil || findPageLabel(&h.router, "Fill from reference rate") != nil {
		t.Fatal("abandoned quote response was exposed in the new draft")
	}
	h.click("Retry quote read", false)
	finish()
	assertPageLabel(t, &h.router, "Latest reference · 1 EUR = 1.2 USD")
	d := c.draft
	setBankField(h, "Sold amount · USD", &d.amount, "12")
	h.click("Fill from reference rate", false)
	finish()
	if d.received.Text() != "10" {
		t.Fatalf("retried quote suggestion = %q", d.received.Text())
	}
	pickCurrency("Bought currency", "JPY")
	finish()
	assertPageLabel(t, &h.router, "No saved FX quote for this pair. Enter both amounts.")
	if d.received.Text() != "" || findPageLabel(&h.router, "Fill from reference rate") != nil {
		t.Fatal("missing pair retained a calculated amount or exposed a calculator")
	}
	h.click("Cancel", false)
	finish()
	if c.draft != nil || len(fault.attempts) != 0 || app.MobileDataVersion() != before ||
		fault.attempted.Load() != 4 {
		t.Fatal("quote failure/retry/cancel wrote ledger facts or made unexpected reads")
	}
}
