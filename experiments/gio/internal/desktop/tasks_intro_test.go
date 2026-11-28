package desktop

import (
	"context"
	"errors"
	"image"
	"testing"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type tasksIntroReviewUnavailable struct{ *application.Service }

func (r tasksIntroReviewUnavailable) ListReviewAlertGroupsV2(context.Context, domain.ReviewAlertFilter, string, int) (domain.ReviewAlertPage, error) {
	return domain.ReviewAlertPage{}, errors.New("synthetic unavailable review counts")
}

func TestTasksIntroSharesStatusOnlyWithKnownZeroCounts(t *testing.T) {
	const intro = "Items to handle or verify: receipts and reservations, investment review reminders, and account reconciliation."
	const allClear = "Nothing needs attention right now."
	for _, unavailable := range []bool{false, true} {
		name := "all sources available"
		if unavailable {
			name = "review source unavailable"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			app, _ := reopenBaselineProfile(t, prepareOnboardingProfile(t))
			if err := app.CompleteOnboarding(ctx, application.OnboardingInput{
				HouseholdName: "Synthetic tasks intro", BaseCurrency: "USD", MemberNames: []string{"Synthetic owner"},
			}); err != nil {
				t.Fatal(err)
			}
			tasks := newTasksPage(ctx, app, func() {})
			tasks.checks = app
			if unavailable {
				tasks.checks = tasksIntroReviewUnavailable{app}
			}
			h := newShellHarnessWithPages(t, ledgerPages{tasks: tasks})
			h.size = image.Pt(900, 600)
			h.shell.prefs.saved.Language = settings.LanguageEnglish
			t.Cleanup(tasks.workers.Wait)
			settle := func() {
				for range 8 {
					h.frame()
					tasks.workers.Wait()
				}
				h.frame()
			}
			h.frame()
			h.click("Tasks & checks", false)
			settle()
			assertPageLabel(t, &h.router, intro)
			if unavailable {
				if findPageLabel(&h.router, allClear) != nil {
					t.Fatal("an unavailable source appeared to have nothing needing attention")
				}
				return
			}
			assertPageLabel(t, &h.router, allClear)
			for _, tab := range []string{"Investment review", "Reconciliation"} {
				h.click(tab, false)
				settle()
				assertPageLabel(t, &h.router, intro)
				assertPageLabel(t, &h.router, allClear)
			}
		})
	}
}
