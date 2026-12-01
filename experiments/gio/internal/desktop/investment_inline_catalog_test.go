package desktop

import (
	"image"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestLedgerBuyInlineCatalogCreationKeepsDirectoryCommitSeparate(t *testing.T) {
	app, session, paths, ids := openFirstBuyFixture(t)
	ctx := t.Context()
	clock := func() time.Time { return accountTestClock }
	ledger := newLedgerHistory(ctx, app, clock, func() {})
	investment := &accountInvestment{service: app}
	ledger.investment = investment
	portfolio := newPortfolioPage(ctx, app, func() {})
	h := newShellHarnessWithPages(t, ledgerPages{history: ledger, portfolio: portfolio, version: app.MobileDataVersion})
	h.size = image.Pt(1120, 1040)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	wait := func() {
		ledger.model.Wait()
		ledger.reads.workers.Wait()
		ledger.cashMovements.workers.Wait()
		portfolio.workers.Wait()
	}
	settle := func() {
		for range 5 {
			h.frame()
			wait()
		}
		h.frame()
	}
	t.Cleanup(wait)
	click := func(label string) { t.Helper(); h.click(label, false); settle() }
	read := func() []domain.Instrument {
		t.Helper()
		items, err := app.ListInstruments(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	activities, err := app.ListActivities(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	initial := read()
	settle()
	click("Ledger activity")
	click("Record change")
	click("Buy or sell")
	draft := investment.draft
	if draft == nil || draft.account.ID != ids.account || !investment.canCreateInlineInstrument(draft) {
		t.Fatal("normal Ledger Buy did not expose inline catalog on its chosen account")
	}
	open := func() *portfolioCatalogDraft {
		t.Helper()
		click("Add instrument")
		form := draft.inlineCatalog
		if form == nil {
			t.Fatal("Add instrument did not open the existing catalog form")
		}
		h.focused(&form.fields[portfolioInstrumentName].Editor)
		return form
	}
	form := open()
	setBankField(h, "Name", &form.fields[portfolioInstrumentName], "Synthetic cancelled inline")
	click("Cancel")
	if investment.draft != draft || draft.inlineCatalog != nil || !reflect.DeepEqual(initial, read()) {
		t.Fatal("cancelled inline form changed the trade draft or directory")
	}
	h.focused(&draft.createInstrument)
	form = open()
	click("Add instrument")
	if draft.inlineCatalog != form || form.issue != i18n.PortfolioCatalogNameRequired || !reflect.DeepEqual(initial, read()) {
		t.Fatal("invalid inline catalog creation lost draft or wrote a directory row")
	}
	setBankField(h, "Name", &form.fields[portfolioInstrumentName], "Synthetic inline instrument")
	setBankField(h, i18n.English.Text(i18n.PortfolioInstrumentSymbol), &form.fields[portfolioInstrumentSymbol], "QA-INLINE")
	h.click("Quote source", true)
	click(marketSourceLabel(i18n.English, domain.QuoteSourceManual))
	click("Add instrument")
	items := read()
	at := slices.IndexFunc(items, func(item domain.Instrument) bool { return item.Name == "Synthetic inline instrument" })
	if at < 0 || len(items) != len(initial)+1 || draft.inlineCatalog != nil || draft.instrument != items[at].ID ||
		draft.account.ID != ids.account || draft.sources == nil || !slices.ContainsFunc(draft.sources.Instruments, func(item domain.Instrument) bool { return item.ID == draft.instrument }) {
		t.Fatalf("created directory ID was not selected in the original trade: draft=%+v instruments=%+v", draft, items)
	}
	createdID := items[at].ID
	if items[at].QuoteSource != domain.QuoteSourceManual || items[at].QuoteCurrency != "USD" {
		t.Fatal("inline editor did not preserve standard catalog provider/currency fields")
	}
	click("Cancel")
	h.focused(&ledger.record.trigger)
	rows, err := app.ListActivities(ctx, 50)
	if err != nil || len(rows) != len(activities) {
		t.Fatal("cancelled outer trade recorded an activity")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := reopenBaselineProfile(t, paths)
	items, err = reopened.ListInstruments(ctx, true)
	if err != nil || !slices.ContainsFunc(items, func(item domain.Instrument) bool {
		return item.ID == createdID && item.Name == "Synthetic inline instrument"
	}) {
		t.Fatal("cancelling outer trade lost the separately committed instrument")
	}
}
