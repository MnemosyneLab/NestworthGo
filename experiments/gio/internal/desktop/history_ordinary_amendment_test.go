package desktop

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
)

func TestHistoryOrdinaryActivityCorrectionAndUndoThroughLedger(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	_, service := openMCPProfile(t, filepath.Join(t.TempDir(), "synthetic-ordinary.db"), clock)
	if err := service.CompleteOnboarding(ctx, application.OnboardingInput{
		HouseholdName: "Synthetic ordinary activity UI", BaseCurrency: "USD", MemberNames: []string{"Synthetic owner"},
	}); err != nil {
		t.Fatal(err)
	}
	boot, err := service.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, kind, role, mode, amount string) domain.AccountID {
		t.Helper()
		row, err := service.CreateAccount(ctx, application.AccountInput{
			Name: name, AccountType: kind, BalanceSheetRole: role, TrackingMode: mode, DefaultCurrency: "USD",
			InitialAmount: amount, OwnerIDs: []domain.MemberID{boot.Members[0].ID}, IncludeInNetWorth: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return row.Account.ID
	}
	home := create("Synthetic home", "property", "asset", "manual_value", "1200")
	debt := create("Synthetic loan", "loan", "liability", "balance", "200")
	bank := create("Synthetic cash", "bank_account", "asset", "balance", "1000")
	api := historyapi.NewService(service)
	record := func(request historyapi.ChangeCommandRequest) domain.ActivityID {
		t.Helper()
		now = now.Add(time.Minute)
		note := "Synthetic historical evidence"
		request.EffectiveAt, request.Note = now.Format(time.RFC3339Nano), &note
		result, err := api.RecordChange(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		return domain.ActivityID(result.Activity.ID)
	}
	value := record(historyapi.ChangeCommandRequest{Kind: historyapi.ChangeValueUpdate, AccountID: home.String(), NewValue: "1300", NewValueCurrency: "USD", Reason: "other"})
	payment := record(historyapi.ChangeCommandRequest{Kind: historyapi.ChangeDebtPayment, DebtAccountID: debt.String(), CashAccountID: bank.String(), Principal: "25.1234", PrincipalCurrency: "USD", InterestOrFee: "2.3456", InterestOrFeeCurrency: "USD"})
	now = now.Add(time.Minute)

	count := func() int {
		t.Helper()
		rows, err := service.ListActivities(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	page, h, finish, click := investmentAmendmentHarness(t, service, clock)
	h.size = image.Pt(1040, 1120)
	for _, tc := range []struct {
		id                              domain.ActivityID
		kind                            domain.ActivityKind
		amount, fee, replacement, label string
	}{
		{value, domain.ActivityValueUpdate, "1300", "", "1250.1234", "New value · USD"},
		{payment, domain.ActivityDebtPayment, "25.1234", "2.3456", "12.3456", "Debt principal · USD"},
	} {
		page.model.SetFilters(history.Filters{Kind: tc.kind})
		finish()
		click("View")
		if page.reads.detail == nil || page.reads.detail.id != tc.id {
			t.Fatal("Ledger did not open the target")
		}
		click("Correct activity")
		form := page.reads.detail.amendment
		if form == nil || form.investment == nil || form.investment.ordinary == nil || form.amount.Text() != tc.amount ||
			form.fee.Text() != tc.fee || form.investment.note.Text() != "Synthetic historical evidence" {
			t.Fatal("ordinary form did not seed recorded absolute/principal/fee/note facts")
		}
		before := count()
		setBankField(h, tc.label, &form.amount, tc.replacement)
		click("Preview correction")
		if form.review == nil || !form.review.Preview.Activity.EffectiveAt.Equal(page.reads.detail.record.Activity.EffectiveAt) || count() != before {
			t.Fatal("ordinary preview wrote or changed original time")
		}
		click("Cancel")
		if count() != before || page.reads.detail.amendment != nil {
			t.Fatal("ordinary cancel posted or retained review")
		}
		click("Correct activity")
		form = page.reads.detail.amendment
		setBankField(h, tc.label, &form.amount, tc.replacement)
		click("Preview correction")
		click("Confirm correction")
		if count() != before+2 || page.reads.detail.id == tc.id {
			t.Fatal("ordinary confirm did not append one replacement and inverse")
		}
		saved := page.reads.detail.id
		click("Reverse activity")
		if page.reads.detail.amendment == nil || page.reads.detail.amendment.review == nil {
			t.Fatal("ordinary undo did not open the authoritative preview")
		}
		click("Confirm reversal")
		if count() != before+3 {
			t.Fatal("ordinary reversal was not exactly one new activity")
		}
		reversal, err := history.LoadDetail(ctx, service, page.reads.detail.id)
		if err != nil || reversal.Links.Original != saved || reversal.Amendable {
			t.Fatal("ordinary reversal lost the linked receipt", err)
		}
		page.reads.leaveDetail()
		finish()
	}
}
