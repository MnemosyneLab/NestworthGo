package desktop

import (
	"context"
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	wails "github.com/waltwang/nestworth-go/internal/wailsapi/liquidity"
)

type ignoreResponseLoss struct {
	*application.Service
	lose  atomic.Bool
	sent  chan application.SetReviewSuppressionV2Input
	delay <-chan struct{}
}

func (s *ignoreResponseLoss) SetReviewSuppressionV2(ctx context.Context, in application.SetReviewSuppressionV2Input) (domain.ReviewSuppression, error) {
	s.sent <- in
	if s.delay != nil {
		select {
		case <-s.delay:
		case <-ctx.Done():
			return domain.ReviewSuppression{}, ctx.Err()
		}
	}
	saved, err := s.Service.SetReviewSuppressionV2(ctx, in)
	if err == nil && s.lose.Swap(false) {
		return domain.ReviewSuppression{}, errors.New("synthetic lost ignore response")
	}
	return saved, err
}

func TestTaskReviewInlineIgnoreMatchesWails(t *testing.T) {
	ctx := t.Context()
	gio, _, _, base := openManagedProductFixture(t)
	left, err := seedTaskChecks(ctx, gio, base, accountTestClock)
	if err != nil {
		t.Fatal(err)
	}
	reference, _, _, wailsBase := openManagedProductFixture(t)
	right, err := seedTaskChecks(ctx, reference, wailsBase, accountTestClock)
	if err != nil {
		t.Fatal(err)
	}
	before, err := gio.ListActivities(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	api := wails.NewService(reference)
	tasks := newTasksPage(ctx, gio, func() {})
	writer := &ignoreResponseLoss{Service: gio, sent: make(chan application.SetReviewSuppressionV2Input, 8)}
	tasks.checks = writer
	h := newShellHarnessWithPages(t, ledgerPages{tasks: tasks})
	h.now, h.size = accountTestClock, image.Pt(1120, 950)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	t.Cleanup(tasks.workers.Wait)
	settle := func() {
		for range 4 {
			h.frame()
			tasks.workers.Wait()
		}
		h.frame()
	}
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		settle()
	}
	readSent := func() application.SetReviewSuppressionV2Input {
		t.Helper()
		select {
		case sent := <-writer.sent:
			return sent
		default:
			t.Fatal("the ignore did not submit a write")
			return application.SetReviewSuppressionV2Input{}
		}
	}
	const menuLabel = "More actions for Review Stock"
	menu := func(label string) {
		t.Helper()
		click(menuLabel)
		actual := semanticBounds(t, &h.router, menuLabel, false)
		if !actual.Overlaps(h.shell.overlay.Anchor) {
			t.Fatalf("menu anchor %v does not overlap %v", h.shell.overlay.Anchor, actual)
		}
		click(label)
	}
	load := func(want int) []domain.ReviewSuppression {
		t.Helper()
		saved, err := gio.ListReviewSuppressionsV2(ctx, "", 10)
		if err != nil || len(saved) != want {
			t.Fatalf("Gio suppressions %v / %v, want %d", saved, err, want)
		}
		return saved
	}
	assertScope := func(saved domain.ReviewSuppression, in application.SetReviewSuppressionV2Input) {
		t.Helper()
		refInput := in
		refInput.InstrumentID = right.instrument.String()
		refInput.SuppressionID = string(domain.NewReviewSuppressionID())
		refInput.MutationID = domain.NewMutationID().String()
		want, err := api.SetReviewSuppressionV2(ctx, refInput)
		if err != nil {
			t.Fatal(err)
		}
		if saved.InstrumentID != left.instrument || saved.Mode != want.Mode || saved.UntilOn != want.UntilOn ||
			saved.RuleID != "" || want.RuleID != "" || saved.Timezone != want.Timezone ||
			saved.Revision != 1 || want.Revision != saved.Revision {
			t.Fatalf("Gio %v and Wails %v saved different ignore scopes", saved, want)
		}
		if err := api.ClearReviewSuppressionV2(ctx, wails.ClearReviewSuppressionV2Request{
			SuppressionID: want.ID, MutationID: domain.NewMutationID().String(), ExpectedRevision: want.Revision,
		}); err != nil {
			t.Fatal(err)
		}
	}
	restore := func() {
		t.Helper()
		click("Ignored investments")
		click("Resume · Review Stock")
		load(0)
		h.press(key.NameEscape)
		settle()
	}
	settle()
	click("Tasks & checks")
	click("Investment review")

	menu("Ignore until a date")
	d := tasks.reviewIgnore.draft
	if d == nil || !d.modal || d.zone == nil || d.zone.String() != "Asia/Singapore" || d.intent != nil {
		t.Fatalf("custom date did not open with the ledger's time zone: %+v", d)
	}
	h.focused(&d.date.Trigger)
	h.click("Resume date", true)
	settle()
	h.press(key.NameEscape)
	settle()
	if !tasks.reviewIgnoreOpen() {
		t.Fatal("Escape from the calendar discarded the ignore draft")
	}
	h.press(key.NameEscape)
	settle()
	h.focused(&tasks.reviewIgnore.menus[left.instrument].Trigger)
	load(0)

	menu("Ignore permanently")
	d = tasks.reviewIgnore.draft
	h.focused(&d.dialog.Cancel)
	h.press(key.NameEscape)
	settle()
	h.focused(&tasks.reviewIgnore.menus[left.instrument].Trigger)
	load(0)
	if len(writer.sent) != 0 {
		t.Fatal("opening or canceling an ignore submitted a write")
	}

	for _, days := range []int{7, 30} {
		label := "Ignore for 7 days"
		if days == 30 {
			label = "Ignore for 30 days"
		}
		if days == 7 {
			release := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			t.Cleanup(unblock)
			writer.delay = release
			click(menuLabel)
			h.click(label, false)
			h.click("Search investments", true)
			h.focused(&tasks.reviewControls.search.Field.Editor)
			unblock()
			settle()
			writer.delay = nil
			h.focused(&tasks.reviewControls.search.Field.Editor)
		} else {
			menu(label)
			h.focused(&tasks.reviewControls.status.Trigger)
		}
		req := readSent()
		if req.Days != days || req.ExpectedRevision != 0 {
			t.Fatalf("wrong relative ignore request: %+v", req)
		}
		assertScope(load(1)[0], req)
		restore()
	}

	menu("Ignore until a date")
	d = tasks.reviewIgnore.draft
	h.click("Resume date", true)
	settle()
	h.press(key.NameReturn)
	settle()
	if d.until != "2026-11-23" {
		t.Fatalf("first selectable day in Asia/Singapore was %q", d.until)
	}
	// Cross local midnight after the calendar renders. The service must
	// reject the now-invalid date and the same draft must remain open.
	nextDay := accountTestClock.Add(25 * time.Hour)
	testfixture.SetClock(gio, func() time.Time { return nextDay })
	click("Ignore until selected date")
	invalid := readSent()
	load(0)
	if invalid.UntilOn != "2026-11-23" || tasks.reviewIgnore.draft != d || d.intent != nil {
		t.Fatalf("invalid date did not leave an editable draft: request %v draft %+v", invalid, d)
	}
	assertPageLabel(t, &h.router, "Choose a resume date after today in Asia/Singapore.")
	h.now = nextDay
	h.frame()
	h.click("Resume date", true)
	settle()
	h.press(key.NameReturn)
	settle()
	click("Ignore until selected date")
	req := readSent()
	if req.UntilOn != "2026-11-24" || req.Days != 0 || req.MutationID == invalid.MutationID {
		t.Fatalf("wrong date ignore request: %+v", req)
	}
	assertScope(load(1)[0], req)
	restore()

	menu("Ignore permanently")
	click("Ignore permanently")
	req = readSent()
	if req.Mode != "permanent" || req.UntilOn != "" || req.Days != 0 {
		t.Fatalf("wrong permanent ignore request: %+v", req)
	}
	assertScope(load(1)[0], req)
	restore()

	writer.lose.Store(true)
	menu("Ignore for 7 days")
	first := readSent()
	lost := load(1)[0]
	testfixture.SetClock(gio, func() time.Time { return nextDay.Add(25 * time.Hour) })
	click("Retry")
	retry := readSent()
	confirmed := load(1)[0]
	if first != retry || confirmed != lost || confirmed.Revision != 1 {
		t.Fatalf("receipt loss created or extended the ignore: request %v / %v receipt %v / %v", first, retry, lost, confirmed)
	}
	after, err := gio.ListActivities(ctx, 30)
	if err != nil || len(after) != len(before) {
		t.Fatalf("ignore changed the list of ledger activities: %v / %v", after, err)
	}
}
