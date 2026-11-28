package desktop

import (
	"context"
	"errors"
	"image"
	"reflect"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	"github.com/waltwang/nestworth-go/internal/wailsapi/reconciliation"
)

type reconciliationSelectionFixture struct {
	reconciliationDebtAccounts
	reserve, archived domain.AccountID
}

func seedReconciliationSelection(t *testing.T, app *application.Service, holdings domain.AccountID) reconciliationSelectionFixture {
	t.Helper()
	ctx := t.Context()
	ids := seedReconciliationDebtAccounts(t, app, holdings)
	owner, err := app.CreateMember(ctx, "Synthetic Second Owner")
	if err != nil {
		t.Fatal(err)
	}
	bank, err := app.CreateInstitution(ctx, "Synthetic North Bank", domain.InstitutionBank)
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, amount string) domain.AccountID {
		t.Helper()
		row, err := app.CreateAccount(ctx, application.AccountInput{Name: name, AccountType: "bank_account", BalanceSheetRole: "asset",
			TrackingMode: "balance", DefaultCurrency: "USD", InitialAmount: amount, InstitutionID: bank.ID.String(), OwnerIDs: []domain.MemberID{owner.ID}})
		if err != nil {
			t.Fatal(err)
		}
		return row.Account.ID
	}
	reserve, archived := create("Synthetic Second Reserve", "42.125"), create("Synthetic Archived Account", "8")
	if err := app.ArchiveAccount(ctx, archived, true); err != nil {
		t.Fatal(err)
	}
	return reconciliationSelectionFixture{ids, reserve, archived}
}

type lostReconciliationStart struct {
	holdingReconcileAPI
	attempts []string
	loseNext bool
}

func (f *lostReconciliationStart) Commit(ctx context.Context, plan string) (domain.ReconciliationSession, error) {
	f.attempts = append(f.attempts, plan)
	out, err := f.holdingReconcileAPI.Commit(ctx, plan)
	if err == nil && f.loseNext {
		f.loseNext = false
		return domain.ReconciliationSession{}, errors.New("synthetic lost reconciliation start receipt")
	}
	return out, err
}

func TestCreateMixedReconciliationMatchesWails(t *testing.T) {
	ctx := t.Context()
	app, storage, paths, seeded := openExistingBuyFixture(t)
	ref, _, _, refSeeded := openExistingBuyFixture(t)
	ids := seedReconciliationSelection(t, app, seeded.account)
	refIDs := seedReconciliationSelection(t, ref, refSeeded.account)
	now := linkedContractClock()
	clock := func() time.Time { return now }
	testfixture.SetClock(app, clock)
	testfixture.SetClock(ref, clock)
	api, refAPI := reconciliation.NewService(app), reconciliation.NewService(ref)
	prior := startTestHoldingReconciliation(t, api, ids.unrelated)
	fault := &lostReconciliationStart{holdingReconcileAPI: api}
	c := &holdingReconciliation{service: fault, ledger: app, clock: clock}
	tasks := newTasksPage(ctx, app, func() {})
	tasks.checks, tasks.holdingRecon = app, c
	shell := newShellHarnessWithPages(t, ledgerPages{tasks: tasks, version: app.MobileDataVersion})
	shell.size = image.Pt(665, 700)
	shell.shell.prefs.saved.Language = settings.LanguageEnglish
	h := &linkedProductHarness{previewHarness: shell, c: c, tasks: tasks}
	h.settle()
	h.activate(t, "Tasks & checks")
	h.activate(t, "Reconciliation")

	sessionCount := func(n int) {
		t.Helper()
		rows, err := api.List(ctx)
		if err != nil || len(rows) != n {
			t.Fatalf("sessions = %v / %v, want %d", rows, err, n)
		}
	}
	d := tasks.reconciliationList.start
	if d == nil || c.draft != nil {
		t.Fatal("the reconciliation list did not contain an editable account selection")
	}
	assertPageLabel(t, &h.router, "Select accounts to check")
	s := d.selection
	if s.noteOpen || d.note.Text() != "" {
		t.Fatal("the optional opening note did not start collapsed and empty")
	}
	if got := s.chosen(c.directory.accounts); len(got) != 5 || slices.Contains(got, ids.archived.String()) {
		t.Fatalf("default must select all active accounts: %v", got)
	}
	overlap := i18n.English.Text(i18n.ReconciliationOverlap)
	assertPageLabel(t, &h.router, overlap)
	center := func(bounds image.Rectangle) image.Point { return bounds.Min.Add(bounds.Max).Div(2) }
	scrollSelection := func(delta int) {
		at := center(tasks.reconciliationList.viewport)
		h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse,
			Position: f32.Pt(float32(at.X), float32(at.Y)), Scroll: f32.Pt(0, float32(delta))})
		h.frame()
	}
	selectionBounds := func(label string, field bool) image.Rectangle {
		t.Helper()
		// Semantic bounds can extend past the list clip below the fixed Tasks header.
		viewport := tasks.reconciliationList.viewport
		bounds := semanticBounds(t, &h.router, label, field)
		if !bounds.In(viewport) {
			scrollSelection(center(bounds).Y - center(viewport).Y)
			bounds = semanticBounds(t, &h.router, label, field)
			viewport = tasks.reconciliationList.viewport
		}
		if !bounds.In(viewport) {
			t.Fatalf("account selection control %q is clipped: bounds=%v viewport=%v list=%+v", label, bounds, viewport, tasks.list.Position)
		}
		return bounds
	}
	clickSelection := func(label string) {
		t.Helper()
		h.clickAt(center(selectionBounds(label, false)))
		h.settle()
	}
	confirmStart := func() {
		t.Helper()
		h.router.Source().Execute(key.FocusCmd{Tag: &d.confirm})
		h.frame()
		h.press(key.NameReturn)
		h.settle()
	}
	clickSelection("Start reconciliation")
	if d.review == nil || len(d.review.session.Accounts) != 5 || d.review.session.Counts.Pending != 11 {
		t.Fatalf("preview did not include all five active accounts: %+v", d.review)
	}
	sessionCount(1)
	h.press(key.NameEscape)
	h.settle()
	h.focused(&c.start)
	clickSelection("Deselect all accounts")
	if c.canReview(d) || len(s.chosen(c.directory.accounts)) != 0 {
		t.Fatal("empty selection could fall back to all accounts")
	}
	const selectFiltered = "Select filtered accounts"
	// At this size, the select button can still be in the semantic tree when
	// its center sits above the list. Reproduce that position with a wheel event.
	viewport := tasks.reconciliationList.viewport
	bounds := semanticBounds(t, &h.router, selectFiltered, false)
	scrollSelection(center(bounds).Y - viewport.Min.Y + 4)
	bounds = semanticBounds(t, &h.router, selectFiltered, false)
	viewport = tasks.reconciliationList.viewport
	if center(bounds).Y >= viewport.Min.Y || !bounds.Overlaps(viewport) {
		t.Fatalf("fixture did not clip the select button at the list's top: bounds=%v viewport=%v", bounds, viewport)
	}
	clickSelection(selectFiltered)
	if len(s.chosen(c.directory.accounts)) != 5 {
		t.Fatal("selecting the unfiltered view did not restore the five accounts")
	}
	choose := func(field, label string) {
		t.Helper()
		bounds := selectionBounds(field, true)
		h.clickAt(center(bounds))
		h.frame()
		if anchor := h.shell.overlay.Anchor; h.shell.overlay.Trigger == nil || !anchor.Overlaps(bounds) {
			t.Fatalf("picker %q did not open at its list position: control=%v anchor=%v list=%+v", field, bounds, anchor, tasks.list.Position)
		}
		h.activate(t, label)
	}
	choose("Owner", "Synthetic Second Owner")
	if rows := s.visible(c.directory.accounts); len(rows) != 1 || rows[0].Account.ID != ids.reserve {
		t.Fatalf("owner filter displayed the wrong rows: %+v", rows)
	}
	choose("Institution", "Synthetic North Bank")
	choose("Account type", "Property")
	assertPageLabel(t, &h.router, "No accounts match these filters.")
	clickSelection("Clear account filters")
	choose("Account type", "Bank account")
	clickSelection("Deselect filtered accounts")
	if got := s.chosen(c.directory.accounts); len(got) != 3 || slices.Contains(got, ids.unrelated.String()) || findPageLabel(&h.router, overlap) != nil {
		t.Fatalf("filtered deselection or overlap warning used the wrong accounts: %v", got)
	}
	clickSelection("Select filtered accounts")
	if len(s.chosen(c.directory.accounts)) != 5 {
		t.Fatal("filtered selection dropped hidden accounts")
	}
	clickSelection("Deselect filtered accounts")
	clickSelection("Clear account filters")
	const loanLabel = "Synthetic Fixed Loan · USD"
	card := selectionBounds(loanLabel, false)
	if card.Dy() < 48 {
		t.Fatalf("account choice did not include a two-line card: %v", card)
	}
	if node := findPageLabel(&h.router, loanLabel); node == nil || node.Desc.Class != semantic.CheckBox || !node.Desc.Selected {
		t.Fatalf("account choice did not expose a selected checkbox: %+v", node)
	}
	// The trailing lower corner is separate from the glyph and both text labels.
	h.clickAt(card.Max.Sub(image.Pt(6, 6)))
	h.settle()
	if node := findPageLabel(&h.router, loanLabel); s.includes(ids.loan) || node == nil || node.Desc.Selected {
		t.Fatalf("clicking the card surface did not deselect it: %+v", node)
	}
	box := s.checks[ids.loan]
	h.router.Source().Execute(key.FocusCmd{Tag: box})
	h.press(key.NameSpace)
	h.settle()
	if !s.includes(ids.loan) {
		t.Fatal("Space did not restore the focused account")
	}
	choose("Account type", "Property")
	const openingNote = "Synthetic opening note for three accounts."
	selectionBounds("Opening note", false)
	h.router.Source().Execute(key.FocusCmd{Tag: &s.openingNote})
	h.frame()
	h.press(key.NameReturn)
	h.settle()
	h.focused(&d.note.Editor)
	if !s.noteOpen {
		t.Fatal("the keyboard did not expand and focus the opening note")
	}
	h.router.Queue(key.EditEvent{Text: openingNote})
	h.settle()
	if d.note.Text() != openingNote {
		t.Fatalf("opening note editor contains %q", d.note.Text())
	}
	selected := s.chosen(c.directory.accounts)
	beforeCancelAccounts, err := app.ListAccounts(ctx, domain.AccountFilter{IncludeArchived: true})
	if err != nil {
		t.Fatal(err)
	}
	beforeCancelLedger, err := app.ListActivities(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	clickSelection("Start reconciliation")
	if c.draft != d || d.review == nil || len(d.review.session.Accounts) != 3 || d.review.session.Note != openingNote || !h.shell.startReconciliationReviewOpen() {
		t.Fatal("the start sheet did not open with the frozen mixed scope")
	}
	assertPageLabel(t, &h.router, "Preview")
	assertPageLabel(t, &h.router, "Confirm only what you have reviewed. Saving a correction does not confirm a check.")
	assertPageLabel(t, &h.router, "Start reconciliation")
	h.focused(&d.startSheet.close)
	h.router.Source().Execute(key.FocusCmd{Tag: &d.startSheet.cancel})
	h.press(key.NameReturn)
	h.settle()
	h.focused(&c.start)
	if d.review != nil || s.kind != "property" || !s.noteOpen || d.note.Text() != openingNote || !slices.Equal(s.chosen(c.directory.accounts), selected) {
		t.Fatal("Cancel lost the selected accounts or their filter")
	}
	clickSelection("Start reconciliation")
	h.press(key.NameEscape)
	h.settle()
	h.focused(&c.start)
	if d.review != nil || h.shell.startReconciliationReviewOpen() || !slices.Equal(s.chosen(c.directory.accounts), selected) || len(fault.attempts) != 0 {
		t.Fatal("Escape abandoned the selection or submitted a reconciliation")
	}
	sessionCount(1)
	afterCancelAccounts, err := app.ListAccounts(ctx, domain.AccountFilter{IncludeArchived: true})
	if err != nil || !reflect.DeepEqual(afterCancelAccounts, beforeCancelAccounts) {
		t.Fatal("canceling preview changed accounts")
	}
	afterCancelLedger, err := app.ListActivities(ctx, 100)
	if err != nil || !reflect.DeepEqual(afterCancelLedger, beforeCancelLedger) {
		t.Fatal("canceling preview changed the journal")
	}
	clickSelection("Start reconciliation")
	stale := d.review.planID
	for _, change := range []struct {
		app *application.Service
		id  domain.AccountID
	}{{app, ids.property}, {ref, refIDs.property}} {
		seed, err := change.app.Bootstrap(ctx)
		if err != nil {
			t.Fatal(err)
		}
		value, err := domain.ParseMoney("415.4321", "USD")
		if err != nil {
			t.Fatal(err)
		}
		_, err = change.app.RecordChange(ctx, domain.ValueUpdateInput{HouseholdID: seed.Household.ID, AccountID: change.id,
			NewValue: value, Reason: domain.ReasonReconciliation, EffectiveAt: now.Add(-time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
	}
	confirmStart()
	if d.review != nil || d.uncertain || d.problem != i18n.HoldingReconChanged || len(s.chosen(c.directory.accounts)) != 3 {
		t.Fatal("stale start did not retain a reviewable selection")
	}
	sessionCount(1)
	now = now.Add(8 * time.Minute)
	h.focused(&c.start)
	h.press(key.NameReturn)
	h.settle()
	if d.review == nil || d.review.planID == stale {
		t.Fatalf("new review was not created after stale confirmation: review=%+v, problem=%v", d.review, d.problem)
	}
	planID := d.review.planID
	plan, err := refAPI.Preview(ctx, application.ReconciliationAction{Action: "start", Note: openingNote,
		AccountIDs: []string{refIDs.holdings.String(), refIDs.loan.String(), refIDs.property.String()}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := refAPI.Commit(ctx, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	exactTime := now.UTC().Format(time.RFC3339Nano)
	if d.review.session.StartedAt != exactTime || want.StartedAt != exactTime {
		t.Fatalf("start timestamp differed from the shared preview clock: %s / %s", d.review.session.StartedAt, want.StartedAt)
	}
	assertMixedReconciliation(t, d.review.session, ids)
	h.activate(t, "Show checkpoints · Synthetic Manual Property")
	assertPageLabel(t, &h.router, "415.4321 USD")
	beforeAccounts, err := app.ListAccounts(ctx, domain.AccountFilter{IncludeArchived: true})
	if err != nil {
		t.Fatal(err)
	}
	beforeLedger, err := app.ListActivities(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(17 * time.Minute)
	fault.loseNext = true
	confirmStart()
	if !d.uncertain || d.review.planID != planID {
		t.Fatal("lost acknowledgement released or replaced the frozen plan")
	}
	h.focused(&d.confirm)
	h.press(key.NameReturn)
	h.settle()
	sessionCount(2)
	if !slices.Equal(fault.attempts, []string{stale, planID, planID}) || c.id != planID {
		t.Fatal("retry did not open exactly one saved session")
	}
	assertMixedReconciliation(t, c.session, ids)
	h.focused(&c.back)
	h.press(key.NameReturn)
	h.settle()
	h.focused(&c.start)
	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := reopenBaselineProfile(t, paths)
	testfixture.SetClock(reopened, clock)
	persisted, err := reconciliation.NewService(reopened).Get(ctx, planID)
	if err != nil || persisted.StartedAt != exactTime || persisted.Note != want.Note || persisted.Note != openingNote {
		t.Fatalf("reopened session: %+v / %v", persisted, err)
	}
	assertMixedReconciliation(t, &persisted, ids)
	assertMixedReconciliation(t, &want, refIDs)
	old, err := reconciliation.NewService(reopened).Get(ctx, prior.ID)
	if err != nil || old.Revision != prior.Revision || len(old.Accounts) != 1 || old.Accounts[0].AccountID != ids.unrelated.String() || old.Counts.Pending != 2 {
		t.Fatalf("unrelated session changed: %+v / %v", old, err)
	}
	afterAccounts, err := reopened.ListAccounts(ctx, domain.AccountFilter{IncludeArchived: true})
	if err != nil || !reflect.DeepEqual(afterAccounts, beforeAccounts) {
		t.Fatal("starting reconciliation changed accounts")
	}
	afterLedger, err := reopened.ListActivities(ctx, 100)
	if err != nil || !reflect.DeepEqual(afterLedger, beforeLedger) {
		t.Fatal("starting reconciliation changed the journal")
	}
}

func assertMixedReconciliation(t *testing.T, session *domain.ReconciliationSession, ids reconciliationSelectionFixture) {
	t.Helper()
	if session == nil || len(session.Accounts) != 3 || session.Counts.Pending != 7 {
		t.Fatalf("expected exactly three scoped accounts and seven pending checks: %+v", session)
	}
	want := map[domain.AccountID]map[string]string{
		ids.holdings: {"scope": "", "cash": "156", "holding": "2"},
		ids.loan:     {"scope": "", "balance": "80"},
		ids.property: {"scope": "", "balance": "415.4321"},
	}
	for _, account := range session.Accounts {
		values := want[domain.AccountID(account.AccountID)]
		if values == nil || len(account.Items) != len(values) {
			t.Fatalf("unexpected account scope: %+v", account)
		}
		for _, item := range account.Items {
			value, known := values[item.Kind]
			if !known || item.AccountID != account.AccountID || item.Outcome != "pending" || item.Kind != "scope" && item.Value != value {
				t.Fatalf("unexpected captured checkpoint: %+v", item)
			}
		}
	}
}
