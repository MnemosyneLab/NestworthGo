package desktop

import (
	"image"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/domain"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
	"github.com/waltwang/nestworth-go/internal/wailsapi/wire"
)

func TestHistoryRowActionsReuseDraftsAndCheckEligibilityAgain(t *testing.T) {
	ctx := t.Context()
	service, _, _, bank := seedBankBalanceFixture(t, true)
	adapter := historyapi.NewService(service)
	source, err := adapter.RecordChange(ctx, historyapi.ChangeCommandRequest{
		Kind: historyapi.ChangeMoneyAdded, AccountID: bank.String(), Amount: "25", Currency: "USD", Reason: "contribution",
		EffectiveAt: wire.FormatTime(accountTestClock.Add(-time.Hour)), MutationID: domain.NewMutationID().String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	page, h, settle := repeatHarness(t, service, adapter, accountTestClock)
	t.Cleanup(page.reads.workers.Wait)
	activity := domain.ActivityID(source.Activity.ID)
	trigger := page.historyActionButton(activity)
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		settle()
	}
	cancel := func() {
		t.Helper()
		click("Cancel")
		if page.reads.detail != nil {
			t.Fatal("cancel did not return to the activity list")
		}
		h.focused(trigger)
		assertRepeatActivityCount(t, service, 1)
	}

	click("More actions")
	click("Repeat as new draft")
	if detail := page.reads.detail; detail == nil || detail.id != activity || detail.repeatDraft == nil || detail.repeatDraft.request().Amount != "25" {
		t.Fatal("row Repeat did not open the existing prefilled draft for the displayed activity")
	}
	cancel()

	click("More actions")
	click("Correct amount")
	if detail := page.reads.detail; detail == nil || detail.id != activity || detail.amendment == nil ||
		detail.amendment.action != history.CorrectActivity || detail.amendment.amount.Text() != "25" {
		t.Fatal("row correction did not open the existing amount editor for the displayed activity")
	}
	cancel()

	click("More actions")
	click("Reverse activity")
	assertPageLabel(t, &h.router, "Review reversal")
	assertPageLabel(t, &h.router, "Confirm reversal")
	cancel()

	// A lifecycle change can invalidate the action after the row menu loaded.
	click("More actions")
	if err := service.ArchiveAccount(ctx, bank, true); err != nil {
		t.Fatal(err)
	}
	click("Reverse activity")
	if detail := page.reads.detail; detail == nil || detail.amendment != nil || !detail.actionUnavailable {
		t.Fatal("the detail read reused stale row eligibility")
	}
	assertPageLabel(t, &h.router, "This activity is no longer eligible for this action.")
	assertRepeatActivityCount(t, service, 1)
	if err := service.ArchiveAccount(ctx, bank, false); err != nil {
		t.Fatal(err)
	}
	click("Close")

	click("More actions")
	click("Reverse activity")
	assertRepeatActivityCount(t, service, 1)
	click("Confirm reversal")
	assertRepeatActivityCount(t, service, 2)
	detail := page.reads.detail
	if detail == nil {
		t.Fatal("confirmation did not open the reversal receipt")
	}
	record := detail.record
	if record == nil || record.Activity.ReversesActivityID == nil || *record.Activity.ReversesActivityID != activity {
		t.Fatal("confirmation did not open the exact reversal receipt")
	}
}

func TestHistorySameCurrencyTransferRowOpensFullFixDraft(t *testing.T) {
	ctx := t.Context()
	service, _ := openBankFixture(t, createFixtureRoot(t))
	_, _, _, transfer := seedAmendmentTimeline(t, service)
	adapter := historyapi.NewService(service)
	page, h, settle := repeatHarness(t, service, adapter, accountTestClock)
	h.size = image.Pt(1280, 800)
	h.frame()
	h.click("Kind", true)
	h.click("Cash transfer", false)
	settle()
	h.click("More actions", false)
	settle()
	h.click("Correct amount", false)
	settle()
	d := page.reads.detail
	if d == nil || d.id != transfer || !d.contextual || d.amendment == nil || d.amendment.investment == nil {
		t.Fatal("row Fix did not open full same-transfer draft")
	}
	f := d.amendment
	request, ready := investmentReplacementRequest(f)
	if !ready || request.Kind != historyapi.ChangeCashTransfer || request.Sent != "4" || request.Received != "4" || request.FromAccountID == "" || request.ToAccountID == "" || request.SentCurrency != "USD" || request.ReceivedCurrency != "USD" {
		t.Fatalf("incorrect original transfer draft: %+v", request)
	}
	before, err := service.ListActivityPage(ctx, domain.ActivityQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	setBankField(h, "Sent amount · USD", &f.amount, "5")
	h.click("Preview correction", false)
	settle()
	if f.review == nil {
		t.Fatalf("transfer fix preview unavailable: %v", f.problem)
	}
	h.click("Confirm correction", false)
	settle()
	fixed := page.reads.detail
	if fixed == nil || fixed.id == transfer {
		t.Fatal("confirmation did not open replacement")
	}
	after, err := service.ListActivityPage(ctx, domain.ActivityQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Activities) != len(before.Activities)+2 {
		t.Fatalf("correction did not append exactly one reversal and replacement: %d -> %d", len(before.Activities), len(after.Activities))
	}
	got, err := history.LoadDetail(ctx, service, transfer)
	if err != nil || got.Links.Replacement != fixed.id || got.Links.Reversal == "" {
		t.Fatalf("original links: %+v / %v", got.Links, err)
	}
	replacement, err := service.Activity(ctx, fixed.id)
	if err != nil {
		t.Fatal(err)
	}
	movement, ok := history.CashAmendment(replacement)
	if !ok || movement.Principal.Money.CanonicalAmount() != "5" || movement.Received.Money.CanonicalAmount() != "5" {
		t.Fatalf("replacement did not preserve exact transfer: %+v", replacement)
	}
}
