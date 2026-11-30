package desktop

import (
	"gioui.org/io/key"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
)

func TestLedgerInvestmentEntrySelectsEligibleAccountsAndMatchesWails(t *testing.T) {
	ctx := t.Context()
	app, session, paths, ids := openExistingBuyFixture(t)
	reference, _, _, refIDs := openExistingBuyFixture(t)
	now := accountTestClock.Add(time.Minute + 1234*time.Millisecond)
	clock := func() time.Time { return now }
	testfixture.SetClock(app, clock)
	testfixture.SetClock(reference, clock)
	addAccount := func(service *application.Service, name string, archive bool) domain.AccountID {
		t.Helper()
		boot, err := service.Bootstrap(ctx)
		if err != nil {
			t.Fatal(err)
		}
		row, err := service.CreateAccount(ctx, application.AccountInput{
			Name: name, AccountType: "brokerage", TrackingMode: "holdings", BalanceSheetRole: "asset",
			DefaultCurrency: "USD", OwnerIDs: []domain.MemberID{boot.Members[0].ID},
			IncludeInNetWorth: true, IncludeInPortfolio: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if archive {
			if err := service.ArchiveAccount(ctx, row.Account.ID, true); err != nil {
				t.Fatal(err)
			}
		}
		return row.Account.ID
	}
	empty := addAccount(app, "Synthetic empty brokerage", false)
	addAccount(app, "Synthetic archived brokerage", true)
	addAccount(reference, "Synthetic empty brokerage", false)
	addAccount(reference, "Synthetic archived brokerage", true)

	ledger := newLedgerHistory(ctx, app, clock, func() {})
	investment := &accountInvestment{service: app}
	ledger.investment = investment
	h := newShellHarnessWithPages(t, ledgerPages{history: ledger, version: app.MobileDataVersion})
	h.size = image.Pt(1100, 900)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	settle := func() {
		for range 5 {
			h.frame()
			ledger.model.Wait()
			ledger.reads.workers.Wait()
			ledger.cashMovements.workers.Wait()
		}
		h.frame()
	}
	t.Cleanup(func() {
		ledger.model.Wait()
		ledger.reads.workers.Wait()
		ledger.cashMovements.workers.Wait()
	})
	click := func(label string) { t.Helper(); h.click(label, false); settle() }
	count := func() int {
		t.Helper()
		rows, err := app.ListActivities(ctx, 50)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	settle()
	click("Ledger activity")
	// The receipt must open even though this deliberately retained filter
	// excludes every new posting in the test.
	filter := history.Filters{Kind: domain.ActivityCashIn}
	ledger.model.SetFilters(filter)
	settle()
	initial := count()
	open := func(label string, kind domain.ActivityKind) *accountInvestmentDraft {
		t.Helper()
		click("Record change")
		if kind == domain.ActivityBuy || kind == domain.ActivitySell {
			click("Buy or sell")
			if kind == domain.ActivitySell {
				h.click("Side", true)
				click("Sell")
			}
		} else {
			click(label)
		}
		d := investment.draft
		if d == nil || d.kind != kind || !d.ledgerEntry || !d.pickAccount {
			t.Fatalf("wrong general Ledger draft: %+v", d)
		}
		return d
	}
	chooseBuy := func() *accountInvestmentDraft {
		t.Helper()
		d := open("Record buy", domain.ActivityBuy)
		if len(d.accounts) != 2 || d.account.ID != "" || !slices.ContainsFunc(d.accounts, func(a domain.Account) bool { return a.ID == empty }) {
			t.Fatalf("general Buy ignored explicit eligible-account selection: %+v", d.accounts)
		}
		h.focused(&d.selectAccount.Trigger)
		pickAccountReference(h, "Settlement account", "Harbor", "Harbor Brokerage · USD")
		settle()
		if d.account.ID != ids.account || d.sources == nil {
			t.Fatal("settlement account picker did not reload exact sources")
		}
		for _, instrument := range d.sources.Instruments {
			if instrument.ID == ids.instrument {
				label := instrument.SelectionLabel() + " · Quantity 2"
				pickAccountReference(h, "Instrument", "QA-BUY", label)
				break
			}
		}
		settle()
		if d.instrument != ids.instrument || d.sources.Holdings[d.instrument].ID != ids.holding {
			t.Fatal("selected instrument did not bind existing holding in settlement account")
		}
		setBankField(h, "Bought quantity", &d.quantity, "0.5")
		setBankField(h, "Gross before fees · USD", &d.gross, "20")
		setBankField(h, "Fee (optional) · USD", &d.fee, "0.1234")
		setBankField(h, "Notes", &d.note, "Synthetic general buy")
		return d
	}
	d := chooseBuy()
	click("Review buy")
	if d.review == nil || count() != initial {
		t.Fatal("Buy preview wrote a record")
	}
	click("Cancel")
	h.focused(&ledger.record.trigger)
	if count() != initial || ledger.record.open || !ledger.model.Filters().Equal(filter) {
		t.Fatal("Cancel wrote a transaction or changed the retained filter")
	}

	adapter := historyapi.NewService(reference)
	var posted []domain.ActivityID
	finish := func(d *accountInvestmentDraft, confirm string, req historyapi.ChangeCommandRequest) {
		t.Helper()
		if d.review == nil {
			t.Fatal("posting lacked a reviewed plan")
		}
		plan := *d.review
		req.EffectiveAt = plan.Preview.Activity.EffectiveAt.UTC().Format(time.RFC3339Nano)
		req.MutationID = domain.NewMutationID().String()
		oracle, err := adapter.PreviewChange(ctx, req)
		if err != nil || len(oracle.Review) != len(plan.Preview.Review) {
			t.Fatalf("Wails review differed: %+v / %v", oracle, err)
		}
		for i, endpoint := range plan.Preview.Review {
			w := oracle.Review[i]
			if w.Before != endpoint.Before || w.Delta != endpoint.Delta || w.After != endpoint.After || w.Currency != string(endpoint.Currency) || w.Target != string(endpoint.Target) {
				t.Fatalf("Wails endpoint differed: %+v / %+v", w, endpoint)
			}
		}
		before := count()
		click(confirm)
		if ledger.reads.detail == nil || ledger.record.open || count() != before+1 {
			t.Fatal("ordinary Ledger confirm did not open exactly one receipt")
		}
		id := ledger.reads.detail.id
		receipt, err := app.Activity(ctx, id)
		if err != nil || receipt.Kind != d.kind || !receipt.EffectiveAt.Equal(plan.Preview.Activity.EffectiveAt) {
			t.Fatalf("receipt mismatch: %+v / %v", receipt, err)
		}
		again, err := plan.Commit(ctx, app)
		if err != nil || again.Activity.ID != id || count() != before+1 {
			t.Fatal("same request retry did not return the original receipt")
		}
		if _, err := adapter.RecordChange(ctx, req); err != nil {
			t.Fatal(err)
		}
		posted = append(posted, id)
		click("Back to ledger activity")
		h.focused(&ledger.record.trigger)
		if !ledger.model.Filters().Equal(filter) {
			t.Fatal("posted receipt Back changed the retained filter")
		}
	}
	d = chooseBuy()
	click("Review buy")
	buyNote := "Synthetic general buy"
	finish(d, "Confirm buy", historyapi.ChangeCommandRequest{
		Kind: historyapi.ChangeTrade, Side: "buy", SettlementAccountID: refIDs.account.String(),
		InstrumentID: refIDs.instrument.String(), HoldingID: refIDs.holding.String(),
		Quantity: "0.5", Gross: "20", GrossCurrency: "USD", Fee: "0.1234", FeeCurrency: "USD", Note: &buyNote,
	})

	now = now.Add(time.Minute)
	d = open("Record sell", domain.ActivitySell)
	if len(d.accounts) != 1 || d.account.ID != ids.account || d.sources == nil || d.sources.Holdings[d.instrument].ID != ids.holding {
		t.Fatal("Sell offered an empty/archived brokerage or the wrong holding")
	}
	setBankField(h, "Sold quantity", &d.quantity, "100")
	setBankField(h, "Gross proceeds before fees · USD", &d.gross, "50")
	setBankField(h, "Fee (optional) · USD", &d.fee, "0.25")
	click("Review sell")
	if d.review != nil || count() != initial+1 {
		t.Fatal("Sell overshoot was accepted or wrote a record")
	}
	setBankField(h, "Sold quantity", &d.quantity, "1")
	click("Review sell")
	finish(d, "Confirm sell", historyapi.ChangeCommandRequest{
		Kind: historyapi.ChangeTrade, Side: "sell", SettlementAccountID: refIDs.account.String(),
		InstrumentID: refIDs.instrument.String(), HoldingID: refIDs.holding.String(),
		Quantity: "1", Gross: "50", GrossCurrency: "USD", Fee: "0.25", FeeCurrency: "USD",
	})

	now = now.Add(time.Minute)
	d = open("Record cash dividend", domain.ActivityCashDividend)
	if len(d.accounts) != 1 || d.account.ID != ids.account || d.instrument != ids.instrument ||
		d.sources.Holdings[d.instrument].ID != ids.holding || d.day == "" || !d.effectiveAt().Equal(now) {
		t.Fatal("Dividend did not select the exact holding or retain the general-entry instant")
	}
	if d.ledgerDividendHolding != ids.holding {
		t.Fatal("general dividend did not bind its direct holding selector")
	}
	h.click("Holding", true)
	if h.shell.historyPage.record.overlay.Trigger == nil {
		t.Fatal("direct holding picker did not open")
	}
	h.press(key.NameEscape)
	setBankField(h, "Cash received · USD", &d.gross, "12.3456")
	dividendNote := "Synthetic general cash dividend"
	setBankField(h, "Notes", &d.note, dividendNote)
	click("Review cash dividend")
	finish(d, "Confirm cash dividend", historyapi.ChangeCommandRequest{
		Kind: historyapi.ChangeCashDividend, HoldingID: refIDs.holding.String(), Amount: "12.3456", Currency: "USD", Note: &dividendNote,
	})
	assertReadback := func(service *application.Service, f saleFixture) {
		t.Helper()
		holdings, err := service.HoldingsByAccounts(ctx, []domain.AccountID{f.account})
		if err != nil || len(holdings[f.account]) != 1 || holdings[f.account][0].ID != f.holding || holdings[f.account][0].Quantity.Canonical() != "1.5" {
			t.Fatalf("unexpected holding: %+v / %v", holdings, err)
		}
		valuation, err := service.AccountValuation(ctx, f.account)
		if err != nil || !slices.ContainsFunc(valuation.Components, func(c domain.ValuationComponent) bool {
			return c.HoldingID == nil && c.NativeCurrency == "USD" && c.NativeAmount == "197.9722"
		}) {
			t.Fatalf("unexpected exact cash: %+v / %v", valuation.Components, err)
		}
	}
	assertReadback(app, ids)
	assertReadback(reference, refIDs)
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := reopenBaselineProfile(t, paths)
	assertReadback(reopened, ids)
	for i, id := range posted {
		activity, err := reopened.Activity(ctx, id)
		if err != nil || activity.ID != id || activity.Kind != []domain.ActivityKind{domain.ActivityBuy, domain.ActivitySell, domain.ActivityCashDividend}[i] {
			t.Fatalf("reopen lost exact posted ID: %+v / %v", activity, err)
		}
	}
}
