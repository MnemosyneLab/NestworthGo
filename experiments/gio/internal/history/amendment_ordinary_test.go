package history

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/appports"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
	"github.com/waltwang/nestworth-go/internal/wailsapi/wire"
)

func openOrdinaryAmendmentProfile(t *testing.T, path string, clock func() time.Time) (*sqlite.DB, *application.Service) {
	t.Helper()
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db).WithDefaultReviewOptimizations()
	app := application.NewService(repo)
	appports.Wire(app)
	appports.AttachSQLiteHistory(app, repo)
	app.SetClock(clock)
	app.SetLiveDatabasePath(path)
	if _, err := app.Bootstrap(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db, app
}

func TestOrdinaryAmendmentsMatchWailsAndReopen(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	db, app := openOrdinaryAmendmentProfile(t, filepath.Join(t.TempDir(), "source.db"), clock)
	if err := app.CompleteOnboarding(ctx, application.OnboardingInput{
		HouseholdName: "Synthetic ordinary amendments", BaseCurrency: "USD", MemberNames: []string{"Synthetic owner"}, Timezone: "UTC",
	}); err != nil {
		t.Fatal(err)
	}
	bootstrap, err := app.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, kind, role, mode, amount string) domain.AccountID {
		t.Helper()
		record, err := app.CreateAccount(ctx, application.AccountInput{
			Name: name, AccountType: kind, BalanceSheetRole: role, TrackingMode: mode, DefaultCurrency: "USD",
			InitialAmount: amount, OwnerIDs: []domain.MemberID{bootstrap.Members[0].ID}, IncludeInNetWorth: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return record.Account.ID
	}
	bank := create("Synthetic bank", "bank_account", "asset", "balance", "1000")
	card := create("Synthetic card", "credit_card", "liability", "balance", "100")
	loan := create("Synthetic loan", "loan", "liability", "balance", "200")
	home := create("Synthetic home", "property", "asset", "manual_value", "1200")
	type scenario struct {
		name    string
		initial historyapi.ChangeCommandRequest
		change  func(*historyapi.ChangeCommandRequest)
		id      domain.ActivityID
	}
	money := func(kind historyapi.ChangeCommandKind, account domain.AccountID, reason domain.ActivityReason, amount string) historyapi.ChangeCommandRequest {
		return historyapi.ChangeCommandRequest{Kind: kind, AccountID: account.String(), Currency: "USD", Amount: amount, Reason: string(reason)}
	}
	amountChange := func(r *historyapi.ChangeCommandRequest) { r.Amount = "12.3456" }
	cases := []scenario{
		{name: "income", initial: money(historyapi.ChangeMoneyAdded, bank, domain.ReasonIncome, "25"), change: amountChange},
		{name: "interest", initial: money(historyapi.ChangeMoneyAdded, bank, domain.ReasonInterest, "25"), change: amountChange},
		{name: "gift", initial: money(historyapi.ChangeMoneyAdded, bank, domain.ReasonGift, "25"), change: amountChange},
		{name: "standalone tax", initial: money(historyapi.ChangeMoneyRemoved, bank, domain.ReasonTax, "25"), change: amountChange},
		{name: "unlinked reconciliation", initial: money(historyapi.ChangeMoneyAdded, bank, domain.ReasonReconciliation, "25"), change: amountChange},
		{name: "card purchase", initial: money(historyapi.ChangeMoneyAdded, card, domain.ReasonCardPurchase, "25"), change: amountChange},
		{name: "card refund", initial: money(historyapi.ChangeMoneyRemoved, card, domain.ReasonCardRefund, "25"), change: amountChange},
		{name: "loan interest", initial: money(historyapi.ChangeMoneyAdded, loan, domain.ReasonInterest, "25"), change: amountChange},
		{name: "value update", initial: historyapi.ChangeCommandRequest{Kind: historyapi.ChangeValueUpdate, AccountID: home.String(), NewValue: "1300", NewValueCurrency: "USD", Reason: "other"},
			change: func(r *historyapi.ChangeCommandRequest) { r.NewValue = "1250.1234" }},
		{name: "debt draw", initial: historyapi.ChangeCommandRequest{Kind: historyapi.ChangeDebtDraw, DebtAccountID: loan.String(), CashAccountID: bank.String(), Principal: "25", PrincipalCurrency: "USD"},
			change: func(r *historyapi.ChangeCommandRequest) { r.Principal = "12.3456" }},
		{name: "debt payment and fee", initial: historyapi.ChangeCommandRequest{Kind: historyapi.ChangeDebtPayment, DebtAccountID: loan.String(), CashAccountID: bank.String(), Principal: "25", PrincipalCurrency: "USD", InterestOrFee: "2.3456", InterestOrFeeCurrency: "USD"},
			change: func(r *historyapi.ChangeCommandRequest) { r.Principal, r.InterestOrFee = "12.3456", "1.2345" }},
		{name: "contribution to expense", initial: money(historyapi.ChangeMoneyAdded, bank, domain.ReasonContribution, "25"),
			change: func(r *historyapi.ChangeCommandRequest) {
				r.Kind, r.Reason, r.Amount = historyapi.ChangeMoneyRemoved, string(domain.ReasonExpense), "12.3456"
			}},
		{name: "manual-value transfer to value update", initial: historyapi.ChangeCommandRequest{Kind: historyapi.ChangeCashTransfer, FromAccountID: bank.String(), ToAccountID: home.String(), Sent: "25", Received: "25", SentCurrency: "USD", ReceivedCurrency: "USD"},
			change: func(r *historyapi.ChangeCommandRequest) {
				note := r.Note
				*r = historyapi.ChangeCommandRequest{Kind: historyapi.ChangeValueUpdate, AccountID: home.String(), NewValue: "1295.1234", NewValueCurrency: "USD", Reason: "other", Note: note}
			}},
	}
	api := historyapi.NewService(app)
	for i := range cases {
		now = now.Add(time.Minute)
		note := "Synthetic " + cases[i].name
		request := cases[i].initial
		request.Note, request.EffectiveAt = &note, now.Format(time.RFC3339Nano)
		record, err := api.RecordChange(ctx, request)
		if err != nil {
			t.Fatalf("%s seed: %v", cases[i].name, err)
		}
		cases[i].id = domain.ActivityID(record.Activity.ID)
	}
	now = now.Add(time.Hour)
	if err := db.CheckpointWAL(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(db.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			copyProfile := func(name string) (*sqlite.DB, *application.Service) {
				path := filepath.Join(t.TempDir(), name+".db")
				if err := os.WriteFile(path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				return openOrdinaryAmendmentProfile(t, path, clock)
			}
			gioDB, gio := copyProfile("gio")
			_, ref := copyProfile("wails")
			wails := historyapi.NewService(ref)
			detail, err := LoadDetail(ctx, gio, test.id)
			if err != nil || !detail.Amendable || !detail.Reversible || (test.name != "contribution to expense" && !detail.GenericAmendment) {
				t.Fatalf("ordinary detail was not enabled: %+v %v", detail, err)
			}
			ordinary, ok := OrdinaryAmendmentOf(detail.Activity)
			if !ok || ordinary.Initial.Kind != test.initial.Kind || ordinary.Initial.AccountID != test.initial.AccountID ||
				ordinary.Initial.Amount != test.initial.Amount || ordinary.Initial.NewValue != test.initial.NewValue ||
				ordinary.Initial.Principal != test.initial.Principal || ordinary.Initial.InterestOrFee != test.initial.InterestOrFee ||
				ordinary.Initial.Sent != test.initial.Sent || ordinary.Initial.Received != test.initial.Received {
				t.Fatalf("original facts were not seeded exactly: %+v", ordinary)
			}
			before, err := gio.ListActivities(ctx, 100)
			if err != nil {
				t.Fatal(err)
			}
			same := ordinary.Initial
			_, err = ReviewAmendment(ctx, gio, CorrectActivity, test.id, AmendmentInput{Replacement: &same}, now)
			var issue *domain.Error
			if !errors.As(err, &issue) || issue.Code != domain.ErrNoChange {
				t.Fatalf("unchanged draft: %v", err)
			}
			request := ordinary.Initial
			test.change(&request)
			abandoned, err := ReviewAmendment(ctx, gio, CorrectActivity, test.id, AmendmentInput{Replacement: &request}, now)
			if err != nil {
				t.Fatal(err)
			}
			gotPreview := wire.FromReviewedChangePreview(abandoned.Preview)
			wantPreview, err := wails.PreviewFixChange(ctx, test.id.String(), request)
			if err != nil || !reflect.DeepEqual(gotPreview.Review, wantPreview.Review) || !reflect.DeepEqual(gotPreview.Resulting, wantPreview.Resulting) {
				t.Fatalf("paired review differs: %+v / %+v / %v", gotPreview.Review, wantPreview.Review, err)
			}
			afterPreview, err := gio.ListActivities(ctx, 100)
			if err != nil || !reflect.DeepEqual(before, afterPreview) {
				t.Fatal("abandoned preview wrote financial evidence")
			}
			review, err := ReviewAmendment(ctx, gio, CorrectActivity, test.id, AmendmentInput{Replacement: &request}, now)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := review.Commit(ctx, gio)
			if err != nil {
				t.Fatal(err)
			}
			retry, err := review.Commit(ctx, gio)
			if err != nil || retry.Activity.ID != saved.Activity.ID {
				t.Fatal("retry duplicated correction", err)
			}
			want, err := wails.FixChange(ctx, test.id.String(), request)
			if err != nil || !reflect.DeepEqual(wire.FromChangePreview(saved).Resulting, want.Resulting) ||
				!saved.Activity.EffectiveAt.Equal(detail.Activity.EffectiveAt) {
				t.Fatalf("paired correction differs: %+v / %v", want, err)
			}
			original, err := LoadDetail(ctx, gio, test.id)
			if err != nil || original.Amendable || original.Links.Replacement != saved.Activity.ID {
				t.Fatal("original correction links missing", err)
			}
			undo, err := ReviewAmendment(ctx, gio, ReverseActivity, saved.Activity.ID, AmendmentInput{}, now)
			if err != nil {
				t.Fatal(err)
			}
			reversed, err := undo.Commit(ctx, gio)
			if err != nil {
				t.Fatal(err)
			}
			retryUndo, err := undo.Commit(ctx, gio)
			if err != nil || retryUndo.Activity.ID != reversed.Activity.ID {
				t.Fatal("retry duplicated reversal", err)
			}
			wantUndo, err := wails.UndoChange(ctx, want.Activity.ID)
			if err != nil || !reflect.DeepEqual(wire.FromChangePreview(reversed).Resulting, wantUndo.Resulting) {
				t.Fatalf("paired reversal differs: %+v / %v", wantUndo, err)
			}
			if err := gioDB.Close(); err != nil {
				t.Fatal(err)
			}
			_, reopened := openOrdinaryAmendmentProfile(t, gioDB.Path, clock)
			rows, err := reopened.ListActivities(ctx, 100)
			if err != nil || len(rows) != len(before)+3 {
				t.Fatalf("reopen has %d activities, wanted %d: %v", len(rows), len(before)+3, err)
			}
			persisted, err := LoadDetail(ctx, reopened, reversed.Activity.ID)
			if err != nil || persisted.Links.Original != saved.Activity.ID || persisted.Amendable || persisted.Reversible {
				t.Fatal("reopened reversal links differ", err)
			}
		})
	}
}
