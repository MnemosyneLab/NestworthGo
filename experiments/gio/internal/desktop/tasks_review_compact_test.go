package desktop

import (
	"context"
	"image"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
)

type taskReviewStartupProbe struct {
	*application.Service
	reconciles atomic.Int32
}

func (s *taskReviewStartupProbe) ReconcileInvestmentReviewsV2(ctx context.Context) (application.ReviewReconcileResult, error) {
	s.reconciles.Add(1)
	return s.Service.ReconcileInvestmentReviewsV2(ctx)
}

func TestTaskReviewCompactControlsAndAuthoritativeCounts(t *testing.T) {
	ctx := t.Context()
	app, _, _, base := openManagedProductFixture(t)
	if _, err := seedTaskChecks(ctx, app, base, accountTestClock); err != nil {
		t.Fatal(err)
	}
	checks := &taskReviewStartupProbe{Service: app}
	p := newTasksPage(ctx, app, func() {})
	p.checks = checks
	h := newShellHarnessWithPages(t, ledgerPages{tasks: p})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	t.Cleanup(p.workers.Wait)
	settle := func() {
		for range 7 {
			h.frame()
			p.workers.Wait()
		}
		h.frame()
	}
	h.size = image.Pt(900, 600)
	settle()
	h.click("Tasks & checks", false)
	settle()
	h.click("Investment review", false)
	settle()
	for _, size := range []image.Point{image.Pt(900, 600), image.Pt(1280, 800)} {
		h.size = size
		settle()
		status := semanticBounds(t, &h.router, "Alert status", true)
		kind := semanticBounds(t, &h.router, "Type", true)
		search := semanticBounds(t, &h.router, "Search investments", true)
		if search.Dy() < 24 || search.Dy() > 42 || search.Dx() <= kind.Dx() ||
			status.Max.X > kind.Min.X || kind.Max.X > search.Min.X ||
			absTitlebarPixel(status.Min.Y-search.Min.Y) > 1 || absTitlebarPixel(kind.Min.Y-search.Min.Y) > 1 {
			t.Fatalf("%v review filters should share one compact row: status=%v type=%v search=%v", size, status, kind, search)
		}
		labels := []string{"Refresh review", "History", "Ignored investments", "Rules"}
		previous := image.Rectangle{}
		for index, label := range labels {
			button := semanticBounds(t, &h.router, label, false)
			if button.Max.Y >= status.Min.Y || index > 0 && previous.Max.X > button.Min.X {
				t.Fatalf("%v header actions must precede filters in order: %q %v after %v (filters %v)", size, label, button, previous, status)
			}
			previous = button
		}
		assertPageLabel(t, &h.router, "1 of 1 investments · 1 pending · 1 actionable rules · 0 with missing data")
	}
	if checks.reconciles.Load() != 0 {
		t.Fatal("an already complete publication triggered unnecessary startup work")
	}
	setBankField(h, "Search investments", &p.reviewControls.search.Field, "missing synthetic instrument")
	settle()
	assertPageLabel(t, &h.router, "0 of 1 investments · 1 pending · 1 actionable rules · 0 with missing data")
	assertPageLabel(t, &h.router, "No alerts match these filters.")
	if findPageLabel(&h.router, "No pending investment checks in the published review.") != nil || checks.reconciles.Load() != 0 {
		t.Fatal("filtered empty state implied a successful full review or triggered reconciliation")
	}
}

func TestTaskReviewFirstStaleReadReconcilesOnce(t *testing.T) {
	ctx := t.Context()
	app, _, _, base := openManagedProductFixture(t)
	if _, err := seedTaskChecks(ctx, app, base, accountTestClock); err != nil {
		t.Fatal(err)
	}
	ledger, err := app.ListActivities(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	testfixture.SetClock(app, func() time.Time { return accountTestClock.Add(24 * time.Hour) })
	checks := &taskReviewStartupProbe{Service: app}
	p := newTasksPage(ctx, app, func() {})
	p.checks = checks
	h := newShellHarnessWithPages(t, ledgerPages{tasks: p})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(1280, 800)
	t.Cleanup(p.workers.Wait)
	settle := func() {
		for range 9 {
			h.frame()
			p.workers.Wait()
		}
		h.frame()
	}
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		settle()
	}
	settle()
	click("Tasks & checks")
	if checks.reconciles.Load() != 0 {
		t.Fatal("visiting Tasks must not reconcile before Investment review opens")
	}
	click("Investment review")
	if checks.reconciles.Load() != 1 || p.review == nil || p.review.ProjectionStatus != "complete" || p.reviewRefreshPending() {
		t.Fatalf("first stale read did not settle to one authoritative refresh: calls=%d review=%+v", checks.reconciles.Load(), p.review)
	}
	setBankField(h, "Search investments", &p.reviewControls.search.Field, "Review Stock")
	settle()
	click("Upcoming actions")
	click("Investment review")
	if checks.reconciles.Load() != 1 || p.reviewFilter.Query != "Review Stock" {
		t.Fatal("reentry or filtering duplicated startup reconcile or cleared the query")
	}
	click("Refresh review")
	if checks.reconciles.Load() != 2 || p.reviewFilter.Query != "Review Stock" {
		t.Fatal("manual refresh must work once independently and preserve filters")
	}
	after, err := app.ListActivities(ctx, 30)
	if err != nil || !reflect.DeepEqual(ledger, after) {
		t.Fatalf("review reconciliation changed ledger activity: %v", err)
	}
}
