package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"image"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type controlledWealthComparison struct {
	wealthHistoryTestReader
	read func(context.Context, string, string) (application.HistoricalOverviewResult, error)
}

func (r controlledWealthComparison) HistoricalOverview(ctx context.Context, from, to string) (application.HistoricalOverviewResult, error) {
	return r.read(ctx, from, to)
}

func TestWealthComparisonKeepsResultsWithTheirDates(t *testing.T) {
	const baseline, latest, earlier = "2026-10-31", "2026-11-28", "2026-11-27"
	now := time.Date(2026, 11, 29, 4, 0, 0, 0, time.UTC)
	state := func(day, amount string) application.HistoricalOverviewState {
		total := domain.ValuationAmount{
			Currency: "USD", Total: &domain.MoneyView{Amount: amount, Currency: "USD"},
			Quality: domain.ValuationQuality{Availability: domain.ValuationFull, Coverage: domain.CoverageVerified},
		}
		return application.HistoricalOverviewState{
			Date: day, Current: day == "current", Currency: "USD", Complete: true, NetWorth: &amount, KnownAssets: amount,
			DisplayValuation: domain.HouseholdDisplayValuation{Assets: total, NetWorth: total},
			ByClass:          []application.HistoricalOverviewAllocation{{Key: domain.BucketCash, Amount: amount, Share: "100"}},
		}
	}
	result := func(to, amount, change string) application.HistoricalOverviewResult {
		capture := application.HistoricalOverviewResult{Left: state(baseline, "38416.02")}
		if to != "" {
			right := state(to, amount)
			capture.Right = &right
			capture.Change = &application.HistoricalOverviewTotalsChange{NetWorth: &change}
		}
		return capture
	}
	latestStarted, latestCanceled := make(chan struct{}), make(chan struct{})
	earlierStarted, earlierCanceled := make(chan struct{}), make(chan struct{})
	unblock := make(chan struct{})
	release := sync.OnceFunc(func() { close(unblock) })
	var earlierCalls atomic.Int32
	readFailed := errors.New("comparison read failed")
	reader := controlledWealthComparison{
		wealthHistoryTestReader: wealthHistoryTestReader{origin: &domain.HistoryOrigin{
			StartedAt: now.AddDate(0, -2, 0), Timezone: "Asia/Singapore",
		}},
		read: func(ctx context.Context, from, to string) (application.HistoricalOverviewResult, error) {
			if from != baseline {
				t.Errorf("unexpected comparison baseline %q", from)
				return application.HistoricalOverviewResult{}, readFailed
			}
			switch to {
			case "":
				return result("", "", ""), nil
			case latest:
				close(latestStarted)
				<-ctx.Done()
				close(latestCanceled)
				<-unblock
				return result(latest, "39581.01", "1164.99"), nil
			case earlier:
				switch earlierCalls.Add(1) {
				case 1:
					close(earlierStarted)
					<-ctx.Done()
					close(earlierCanceled)
					<-unblock
				case 3:
					return result(earlier, "39250.00", "833.98"), nil
				}
				return application.HistoricalOverviewResult{}, readFailed
			case "current":
				return result("current", "40000.00", "1583.98"), nil
			}
			t.Errorf("unexpected comparison target %q", to)
			return application.HistoricalOverviewResult{}, readFailed
		},
	}
	h, page := openWealthHistoryTest(t, reader, func() time.Time { return now })
	t.Cleanup(release)
	h.size = image.Pt(1160, 1100)
	settle := func() {
		page.workers.Wait()
		h.frame()
	}
	await := func(signal <-chan struct{}, action string) {
		t.Helper()
		select {
		case <-signal:
		case <-time.After(3 * time.Second):
			t.Fatalf("did not %s", action)
		}
	}
	without := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if findPageLabel(&h.router, label) != nil {
				t.Errorf("found stale label %q", label)
			}
		}
	}
	settle()
	assertPageLabel(t, &h.router, "US$38,416.02")
	scope := fmt.Sprintf(i18n.English.Text(i18n.WealthAllocationScope), "USD")
	assertPageLabel(t, &h.router, scope)
	h.click("Compare dates", false)
	await(latestStarted, "start the default A/B read from a mode click")
	if tab := findPageLabel(&h.router, "Changes overview"); tab == nil || !tab.Desc.Selected {
		t.Fatal("mode switch did not select Changes overview")
	}
	assertPageLabel(t, &h.router, "Loading account capture…")
	without("US$38,416.02", scope)

	h.click("B comparison", true)
	h.press(key.NameLeftArrow)
	h.press(key.NameReturn)
	await(latestCanceled, "cancel the previous B read")
	await(earlierStarted, "start the new B read from the date picker")
	h.click("Date vs. now", false)
	await(earlierCanceled, "cancel the custom-date comparison")
	release()
	settle()
	assertPageLabel(t, &h.router, "B · Current")
	assertPageLabel(t, &h.router, "US$40,000.00")
	without("US$39,581.01", "Could not load the account capture.")

	h.click("Compare dates", false)
	settle()
	if page.accounts.requested.to != earlier || page.accounts.visibleCapture() != nil || !errors.Is(page.accounts.err, readFailed) {
		t.Fatalf("failed read must match selected dates with no stale capture: %+v, %v", page.accounts.requested, page.accounts.err)
	}
	assertPageLabel(t, &h.router, "Could not load the account capture.")
	without("B · Current", "US$40,000.00", "US$38,416.02", "Showing the previous capture.")

	h.click("Retry", false)
	settle()
	assertPageLabel(t, &h.router, "B · 2026-11-27")
	assertPageLabel(t, &h.router, "US$39,250.00")
	assertPageLabel(t, &h.router, "Change B − A · +US$833.98")
	h.click("Refresh both dates", false)
	settle()
	assertPageLabel(t, &h.router, "Could not load the account capture.")
	assertPageLabel(t, &h.router, "Showing the previous capture.")
	assertPageLabel(t, &h.router, "B · 2026-11-27")
	assertPageLabel(t, &h.router, "US$39,250.00")

	invalid := page.accounts.draft
	invalid.to = "2026-11-29"
	page.selectAccountDates(invalid, now)
	h.frame()
	if page.accounts.request != nil || page.accounts.visibleCapture() != nil {
		t.Fatalf("today was accepted as a closed B date: request %v, capture %+v", page.accounts.request != nil, page.accounts.captured)
	}
	without("US$39,250.00", "Showing the previous capture.", "Could not load the account capture.")
}
