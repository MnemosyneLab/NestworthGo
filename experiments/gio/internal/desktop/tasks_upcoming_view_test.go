package desktop

import (
	"context"
	"errors"
	"image"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
	liquidityapi "github.com/waltwang/nestworth-go/internal/wailsapi/liquidity"
)

type upcomingRefreshFixture struct {
	*application.Service
	fail atomic.Bool
}

func (s *upcomingRefreshFixture) UpcomingActions(ctx context.Context) (domain.UpcomingActions, error) {
	if s.fail.Swap(false) {
		return domain.UpcomingActions{}, errors.New("synthetic refresh failure")
	}
	return s.Service.UpcomingActions(ctx)
}

func TestUpcomingActionsNativeAmountDisclosureAndRefresh(t *testing.T) {
	ctx := t.Context()
	store, _, _, _ := openManagedProductFixture(t)
	boot, err := store.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.CreateAccount(ctx, application.AccountInput{
		Name: "Sydney Reserve Account", AccountType: "bank_account", TrackingMode: "balance", BalanceSheetRole: "asset",
		DefaultCurrency: "AUD", InitialAmount: "500", OwnerIDs: []domain.MemberID{boot.Members[0].ID}, IncludeInNetWorth: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ref := domain.AccountValueSourceRef(account.Account.ID)
	for _, item := range []struct{ label, amount string }{{"Autumn tuition", "12500"}, {"Pet care", "515"}} {
		if _, err := store.SaveLiquidityReservation(ctx, application.SaveReservationInput{
			Source: ref, Label: item.label, Amount: item.amount,
		}); err != nil {
			t.Fatal(err)
		}
	}
	before, err := store.ListActivities(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	version := store.MobileDataVersion()
	wails, err := liquidityapi.NewService(store).UpcomingActions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	idx := slices.IndexFunc(wails.Items, func(row liquidityapi.UpcomingActionDTO) bool {
		return row.DisplayName == "Sydney Reserve Account" && row.Kind == "reservation_shortfall"
	})
	if idx < 0 {
		t.Fatal("missing synthetic AUD reservation shortfall")
	}
	short := wails.Items[idx]
	if short.Amount == nil || short.Amount.Amount != "12515" || short.Amount.Currency != "AUD" ||
		short.RequestedReserve == nil || short.RequestedReserve.Amount != "13015" || short.RequestedReserve.Currency != "AUD" {
		t.Fatalf("unexpected Wails native money projection: %+v", short)
	}

	service := &upcomingRefreshFixture{Service: store}
	tasks := newTasksPage(ctx, service, func() {})
	t.Cleanup(tasks.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{tasks: tasks})
	h.size = image.Pt(900, 600)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		tasks.workers.Wait()
		h.frame()
	}
	assert := func(label string) { t.Helper(); assertPageLabel(t, &h.router, label) }

	h.frame()
	click("Tasks & checks")
	h.assertTitlebarAction("Refresh")
	assert("Needs attention: 3 · Schedules: 1 · Receipts to verify: 1 · Reservation issues: 1")
	click("Reservation issues")
	assert("Sydney Reserve Account")
	if findPageLabel(&h.router, "Autumn tuition") != nil {
		t.Fatal("reservation labels are expanded before requested")
	}
	scrollProductControl(t, h, "Reservations (2)")
	click("Reservations (2)")
	assert("Autumn tuition")
	assert("Pet care")
	assert("Reservation shortfall · A$12,515.00")
	assert("Total reserved from this source · A$13,015.00")
	assert("Compared with estimated proceeds obtainable by 2026-12-22. This is not a payment date.")
	assert("Base-currency conversion is unknown. Known native amounts remain visible.")

	tasks.list.Position.First, tasks.list.Position.Offset = 0, 0
	h.frame()
	service.fail.Store(true)
	click("Refresh")
	assert("Refresh failed. Showing the last successful read.")
	if tasks.current == nil || !reflect.DeepEqual(liquidityapi.FromUpcomingActions(*tasks.current), wails) || tasks.upcomingFilter != taskUpcomingReservations {
		t.Fatal("failed refresh discarded the last successful projection or selected filter")
	}
	click("Refresh")
	if findPageLabel(&h.router, "Refresh failed. Showing the last successful read.") != nil || tasks.err != nil {
		t.Fatal("successful refresh did not clear the stale warning")
	}

	click("Receipts to verify")
	assert("Due Deposit")
	assert("1 day past estimated receipt. Verify receipt.")
	assert("This is an estimate. Check that cash was received before confirming.")
	assert("Estimated receipt · 2026-11-21 · Recorded schedule; receipt remains unconfirmed")
	if after, err := store.ListActivities(ctx, 30); err != nil || !reflect.DeepEqual(before, after) || store.MobileDataVersion() != version {
		t.Fatalf("upcoming reads, filtering or disclosure changed the ledger: %v", err)
	}
}

func TestUpcomingActionsEmptyFilterKeepsEligibleDisclosure(t *testing.T) {
	app, _, _, fixture := openManagedProductFixture(t)
	seedTestLockedProductWithUnlock(t, app, fixture.account, nil, "2026-11-21")
	tasks := newTasksPage(t.Context(), app, func() {})
	t.Cleanup(tasks.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{tasks: tasks})
	h.size = image.Pt(900, 600)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.frame()
	h.click("Tasks & checks", false)
	tasks.workers.Wait()
	h.frame()
	h.click("Reservation issues", false)
	h.frame()

	const eligible = "Eligible to request access (1)"
	const name = "Synthetic locked product"
	assertPageLabel(t, &h.router, "No known attention or scheduled items. See eligible items and data checks below.")
	if findPageLabel(&h.router, name) != nil {
		t.Fatal("eligible product appeared before expanding the disclosure")
	}
	scrollProductControl(t, h, eligible)
	h.click(eligible, false)
	h.frame()
	assertPageLabel(t, &h.router, name)
	h.click(eligible, false)
	h.frame()
	if findPageLabel(&h.router, name) != nil || tasks.upcomingFilter != taskUpcomingReservations {
		t.Fatal("closing the eligible section changed the filter or left its product visible")
	}
}
