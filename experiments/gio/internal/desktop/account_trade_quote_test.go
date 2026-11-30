package desktop

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestTradeQuoteReferenceThroughAccountAndCancel(t *testing.T) {
	ctx := t.Context()
	app, _, _, ids := openFirstBuyFixture(t)
	clock := func() time.Time { return accountTestClock }
	accounts := newAccountsPage(ctx, app, clock, func() {})
	accounts.investment = &accountInvestment{service: app}
	ledger := newLedgerHistory(ctx, app, clock, func() {})
	overview := newOverviewPage(ctx, app, clock, func() {})
	h := newShellHarnessWithPages(t, ledgerPages{accounts: accounts, history: ledger, overview: overview, version: app.MobileDataVersion})
	h.size = image.Pt(670, 550)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	settle := func() {
		for range 3 {
			h.frame()
			accounts.workers.Wait()
			ledger.model.Wait()
			ledger.reads.workers.Wait()
			overview.workers.Wait()
		}
		h.frame()
	}
	t.Cleanup(func() { accounts.workers.Wait(); ledger.reads.workers.Wait(); overview.workers.Wait() })
	settle()
	click := func(label string) { h.click(label, false); settle() }
	click("Accounts")
	click("Harbor Brokerage")
	scrollToAccountDetailLabel(h, "Record first buy")
	click("Record first buy")
	d := accounts.investment.draft
	chooseTradeInstrument(t, h, d, ids.instrument, settle)
	want, err := app.CurrentInstrumentQuote(ctx, ids.instrument)
	if err != nil || want == nil || d.quote.value == nil || want.ID != d.quote.value.ID {
		t.Fatalf("current quote %+v / %+v %v", d.quote.value, want, err)
	}
	click("Calculate")
	assertPageLabel(t, &h.router, "Enter one amount first.")
	setBankField(h, "Bought quantity", &d.quantity, "2.500125")
	click("Calculate")
	if d.gross.Text() != "100" {
		t.Fatalf("rounded gross %q", d.gross.Text())
	}
	click("Calculate")
	assertPageLabel(t, &h.router, "Clear one amount to calculate it.")
	setBankField(h, "Bought quantity", &d.quantity, "")
	click("Calculate")
	if d.quantity.Text() != "2.5" {
		t.Fatalf("inverse quantity %q", d.quantity.Text())
	}
	click("Review buy")
	if d.review == nil {
		t.Fatal("trade did not reach existing preview")
	}
	click("Cancel")
	acts, err := app.ListActivities(ctx, 50)
	if err != nil || len(acts) != 0 {
		t.Fatalf("cancel/calculation produced financial rows %+v %v", acts, err)
	}
	check, err := app.CurrentInstrumentQuote(ctx, ids.instrument)
	if err != nil || check == nil || check.ID != want.ID {
		t.Fatal("local calculator changed quote history")
	}
}

type tradeQuoteProbe struct {
	first, second    domain.InstrumentID
	entered, release chan struct{}
}

func (p *tradeQuoteProbe) CurrentInstrumentQuote(_ context.Context, id domain.InstrumentID) (*domain.InstrumentQuote, error) {
	if id == p.first {
		close(p.entered)
		<-p.release
	}
	price, _ := domain.ParseUnitPrice("10")
	return &domain.InstrumentQuote{InstrumentID: id, Currency: "USD", UnitPrice: price}, nil
}
func TestTradeQuoteReferenceRetiresLateSelection(t *testing.T) {
	first, second := domain.InstrumentID("first"), domain.InstrumentID("second")
	p := &tradeQuoteProbe{first: first, second: second, entered: make(chan struct{}), release: make(chan struct{})}
	var workers sync.WaitGroup
	ctx := tradeQuoteContext{t.Context(), p, &workers, func() {}}
	q := tradeQuoteState{}
	q.sync(ctx, domain.Instrument{ID: first, QuoteCurrency: "USD"})
	<-p.entered
	q.sync(ctx, domain.Instrument{ID: second, QuoteCurrency: "USD"})
	close(p.release)
	workers.Wait()
	q.poll()
	if q.value == nil || q.value.InstrumentID != second {
		t.Fatal("late quote crossed selection")
	}
	quantity, gross := ui.NewTextField(true), ui.NewTextField(true)
	gross.Editor.SetText("25")
	q.fill(&quantity, &gross, true)
	if quantity.Text() != "" || q.problem != i18n.TransferQuoteAmountUnavailable {
		t.Fatal("calculated a locked archived quantity")
	}
	q.fill(&quantity, &gross, false)
	if quantity.Text() != "2.5" {
		t.Fatal("inverse current price not calculated")
	}
}
