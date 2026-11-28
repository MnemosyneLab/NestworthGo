package desktop

import (
	"context"
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/shopspring/decimal"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type longContributionReader struct {
	calendarFilterReader
	item application.ContributionItemResult
}

func (r *longContributionReader) Contribution(context.Context, domain.AnalysisQuery, application.ContributionReturnType, application.ContributionGroupBy, application.ContributionSort) (application.ContributionResult, error) {
	return application.ContributionResult{
		AnalysisAvailability: r.item.AnalysisAvailability,
		ReturnType:           application.ContributionTotalReturn,
		GroupBy:              application.ContributionGroupInstrument,
		Rows: []application.ContributionRow{
			{Key: r.item.Key, Amount: r.item.Amount, AnalysisAvailability: r.item.AnalysisAvailability},
		},
	}, nil
}

func (r *longContributionReader) ContributionItem(context.Context, domain.AnalysisQuery, application.ContributionReturnType, application.ContributionGroupBy, string) (application.ContributionItemResult, error) {
	return r.item, nil
}

func TestContributionLedgerActionIsTabReachableWithOverflowingAccounts(t *testing.T) {
	const accounts = 24
	instrument, account := domain.NewInstrumentID(), domain.NewAccountID()
	amount, err := domain.NewSignedMoney(decimal.NewFromInt(accounts), "USD")
	if err != nil {
		t.Fatal(err)
	}
	share, err := domain.NewSignedMoney(decimal.NewFromInt(1), "USD")
	if err != nil {
		t.Fatal(err)
	}
	want := history.Filters{
		From: "2026-08-01", To: "2026-08-31", Account: account, Instrument: instrument,
		Kind: domain.ActivityCashDividend,
	}
	reader := &longContributionReader{
		calendarFilterReader: calendarFilterReader{account: account, instrument: instrument, secondary: domain.NewInstrumentID(), member: domain.NewMemberID()},
		item: application.ContributionItemResult{
			Key: instrument.String(), Amount: &amount,
			AnalysisAvailability: application.AnalysisAvailability{Available: true, Status: domain.CompletenessOK},
			HistoryHint: application.ContributionHistoryHint{
				From: want.From, To: want.To, AccountID: account.String(), InstrumentID: instrument.String(), Kinds: []string{string(want.Kind)},
			},
		},
	}
	for range accounts {
		reader.item.ByAccount = append(reader.item.ByAccount, application.ContributionComponent{AccountID: domain.NewAccountID().String(), Amount: &share})
	}
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	var opened history.Filters
	var source event.Tag
	page := &returnAnalysisPage{ctx: t.Context(), reader: reader, clock: func() time.Time { return now }, invalidate: func() {},
		openHistory: func(filters history.Filters, focus event.Tag) { opened, source = filters, focus }}
	t.Cleanup(page.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{returns: page})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(900, 1000)
	settle := func() {
		h.frame()
		page.workers.Wait()
		h.frame()
	}
	h.frame()
	h.click("Return analysis", false)
	settle()
	h.click("Contribution", false)
	settle()
	h.click(fmt.Sprintf("Synthetic fund · +US$%d.00 · Unavailable", accounts), false)
	settle()
	sheet := page.item
	if sheet == nil || sheet.value == nil {
		t.Fatal("could not open the contribution sheet")
	}
	trigger := sheet.trigger
	h.size = image.Pt(900, 600)
	h.frame()
	if !sheet.list.Position.BeforeEnd {
		t.Fatalf("fixture did not overflow the account evidence viewport: %+v", sheet.list.Position)
	}
	h.focused(&sheet.close)
	h.router.MoveFocus(key.FocusForward)
	h.frame()
	h.focused(&sheet.list)
	h.router.MoveFocus(key.FocusForward)
	h.frame()
	h.focused(&sheet.action)
	action := semanticBounds(t, &h.router, "View in Ledger activity", false)
	if action.Min.Y < 0 || action.Max.Y > h.size.Y || sheet.list.Position.First != 0 || sheet.list.Position.Offset != 0 {
		t.Fatalf("the ledger action required scrolling the evidence: %v, list %+v", action, sheet.list.Position)
	}
	h.router.MoveFocus(key.FocusBackward)
	h.frame()
	h.focused(&sheet.list)
	h.press(key.NamePageDown)
	if sheet.list.Position.First == 0 && sheet.list.Position.Offset == 0 {
		t.Fatal("the account evidence did not scroll from the keyboard")
	}
	h.router.MoveFocus(key.FocusForward)
	h.frame()
	h.focused(&sheet.action)
	h.press(key.NameReturn)
	h.frame()
	if page.item != nil || !opened.Equal(want) || source != trigger {
		t.Fatalf("Ledger handoff lost its filters or origin: %+v, %T", opened, source)
	}
	h.focused(trigger)
}
