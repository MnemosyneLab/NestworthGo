package desktop

import (
	"errors"
	"image"
	"reflect"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
	"github.com/waltwang/nestworth-go/internal/wailsapi/wire"
)

func TestLedgerOrdinaryReasonsNotesAndValueTargetsMatchWails(t *testing.T) {
	ctx := t.Context()
	root := createFixtureRoot(t)
	seed, seedSession := openBankFixture(t, root)
	boot, err := seed.Bootstrap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	records, err := seed.ListAccounts(ctx, domain.AccountFilter{})
	if err != nil || len(records) != 1 {
		t.Fatalf("synthetic account fixture = %+v / %v", records, err)
	}
	bank := records[0].Account.ID
	testfixture.SetClock(seed, func() time.Time { return accountTestClock.Add(-4 * time.Hour) })
	create := func(name, kind, track, role, amount string) domain.AccountID {
		t.Helper()
		row, err := seed.CreateAccount(ctx, application.AccountInput{
			Name: name, AccountType: kind, TrackingMode: track, BalanceSheetRole: role,
			DefaultCurrency: "USD", InitialAmount: amount, OwnerIDs: []domain.MemberID{boot.Members[0].ID},
			IncludeInNetWorth: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return row.Account.ID
	}
	property := create("Synthetic Property", "property", "manual_value", "asset", "500.1234")
	card := create("Synthetic Credit Card", "credit_card", "balance", "liability", "45")
	holding := create("Synthetic Brokerage", "brokerage", "holdings", "asset", "")
	if err := seedSession.Close(); err != nil {
		t.Fatal(err)
	}
	ref, _ := openBankFixture(t, copyBankProfile(t, root))
	app, storage := openBankFixture(t, root)
	reference := historyapi.NewService(ref)
	fault := &cashMovementFault{Service: app}
	cash, page, h, finish := cashMovementHarness(t, fault)
	h.size = image.Pt(1040, 920)
	click := func(s string) { t.Helper(); h.click(s, false); finish() }
	label := func(s string) { t.Helper(); assertPageLabel(t, &h.router, s) }
	pick := func(field, search, choice string) {
		t.Helper()
		pickAccountReference(h, field, search, choice)
		finish()
	}
	pickReason := func(choice string) {
		t.Helper()
		h.click("Reason", true)
		h.click(choice, false)
		finish()
	}
	bankBefore := readBankRecord(t, app, bank).LatestValue.Amount
	before, err := app.ListActivities(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	openIncome := func(note string) *cashMovementDraft {
		t.Helper()
		click("Record change")
		pick("Receiving account", "Harbor", "Harbor Checking · USD")
		d := cash.draft
		pickReason("Income")
		setBankField(h, "Amount", &d.amount, "12.3456")
		setBankField(h, "Notes", &d.note, note)
		click("Preview change")
		label("Income")
		label(note)
		if d.review == nil || d.review.Preview.Activity.Reason != domain.ReasonIncome {
			t.Fatal("generic amount form lost selected income reason")
		}
		return d
	}
	openIncome("Synthetic cancelled income")
	click("Cancel")
	rows, err := app.ListActivities(ctx, 100)
	if err != nil || !reflect.DeepEqual(rows, before) || len(fault.attempts) != 0 || cash.draft != nil {
		t.Fatal("cancelled generic income preview wrote ledger facts")
	}

	compareAndPost := func(d *cashMovementDraft, request historyapi.ChangeCommandRequest, class domain.ActivityClassification) domain.ActivityID {
		t.Helper()
		if d.review == nil {
			t.Fatal("entry did not reach a reviewed shared preview")
		}
		request.EffectiveAt = d.effectiveAt().UTC().Format(time.RFC3339Nano)
		request.MutationID = domain.NewMutationID().String()
		want, err := reference.PreviewChange(ctx, request)
		got := wire.FromReviewedChangePreview(d.review.Preview)
		if err != nil || !reflect.DeepEqual(got.Review, want.Review) || !reflect.DeepEqual(got.Resulting, want.Resulting) {
			t.Fatalf("generic ledger preview differs: %+v / %+v / %v", got, want, err)
		}
		if d.review.Preview.Activity.Reason != domain.ActivityReason(request.Reason) ||
			d.review.Preview.Activity.Note == nil || request.Note == nil || *d.review.Preview.Activity.Note != *request.Note ||
			d.review.Preview.Effects[0].Classification != class {
			t.Fatalf("review discarded reason, note or class: %+v", d.review.Preview.Activity)
		}
		click("Confirm posting")
		label("Change recorded.")
		id := page.reads.detail.id
		if _, err := reference.RecordChange(ctx, request); err != nil {
			t.Fatal(err)
		}
		click("Back to ledger activity")
		return id
	}
	incomeNote := "Synthetic Ledger income memo"
	d := openIncome(incomeNote)
	income := compareAndPost(d, historyapi.ChangeCommandRequest{Kind: historyapi.ChangeMoneyAdded, AccountID: bank.String(),
		Amount: "12.3456", Currency: "USD", Reason: "income", Note: &incomeNote}, domain.ClassificationIncome)

	click("Record change")
	click("Record withdrawal")
	d = cash.draft
	pick("Withdrawal account", "Harbor", "Harbor Checking · USD")
	pickReason("Tax")
	taxNote := "Synthetic Ledger tax memo"
	setBankField(h, "Amount", &d.amount, "2.3456")
	setBankField(h, "Notes", &d.note, taxNote)
	click("Preview change")
	tax := compareAndPost(d, historyapi.ChangeCommandRequest{Kind: historyapi.ChangeMoneyRemoved, AccountID: bank.String(),
		Amount: "2.3456", Currency: "USD", Reason: "tax", Note: &taxNote}, domain.ClassificationFee)

	// Global Wails account selection also supports an ordinary liability
	// record. The Gio draft reuses its established positive-owed adapter.
	click("Record change")
	d = cash.draft
	pick("Receiving account", "Synthetic Credit", "Synthetic Credit Card · USD")
	if d.reason != domain.ReasonCardPurchase {
		t.Fatalf("card purchase default = %s", d.reason)
	}
	label("Card purchase")
	cardNote := "Synthetic Ledger card purchase"
	setBankField(h, "Amount · USD", &d.amount, "3.125")
	setBankField(h, "Notes", &d.note, cardNote)
	click("Preview change")
	if d.review == nil || d.review.Preview.Review[0].Before != "-45" || d.review.Preview.Review[0].After != "-48.125" {
		t.Fatalf("liability preview did not preserve signed direction: %+v", d.review)
	}
	purchase := compareAndPost(d, historyapi.ChangeCommandRequest{Kind: historyapi.ChangeMoneyAdded, AccountID: card.String(),
		Amount: "3.125", Currency: "USD", Reason: "card_purchase", Note: &cardNote}, domain.ClassificationExternalOutflow)

	// A maliciously stale/incompatible reason in this UI path must still be
	// rejected by the existing liability request adapter, with no write.
	_, err = history.ReviewCashMovement(ctx, app, history.CashMovementInput{
		Movement: history.CashContribution, LedgerEntry: true, Account: card, Currency: "USD",
		Amount: "1", Reason: domain.ReasonIncome, EffectiveAt: accountTestClock,
	})
	var issue *domain.Error
	if !errors.As(err, &issue) || issue.Field != "reason" {
		t.Fatalf("incompatible liability reason accepted: %v", err)
	}

	openValue := func(search, choice string) *cashMovementDraft {
		t.Helper()
		click("Record change")
		click("Value update")
		if _, allowed := cash.draft.accountByID(holding); allowed {
			t.Fatal("holdings account exposed an unsupported absolute-value update")
		}
		pick("Account", search, choice)
		if !cash.valueUnchanged() {
			t.Fatal("value route did not prefill current amount")
		}
		label("The new value matches the current value.")
		return cash.draft
	}
	d = openValue("Synthetic Property", "Synthetic Property · USD")
	if d.amount.Text() != "500.1234" || d.reason != domain.ReasonOther {
		t.Fatalf("manual value prefill = %q / %s", d.amount.Text(), d.reason)
	}
	propertyNote := "Synthetic Ledger property value"
	setBankField(h, "New value · USD", &d.amount, "525.6789")
	// Choose non-default, then Other again. This detects a popover anchored
	// above the Reason trigger by the preceding current-value hint instead
	// of accepting a wrong option as a valid review.
	pickReason("Interest")
	if d.reason != domain.ReasonInterest {
		t.Fatalf("value reason did not select Interest: %s", d.reason)
	}
	pickReason("Other")
	if d.reason != domain.ReasonOther {
		t.Fatalf("value reason did not select Other: %s", d.reason)
	}
	setBankField(h, "Notes", &d.note, propertyNote)
	click("Preview change")
	propertyChange := compareAndPost(d, historyapi.ChangeCommandRequest{Kind: historyapi.ChangeValueUpdate, AccountID: property.String(),
		NewValue: "525.6789", NewValueCurrency: "USD", Reason: "other", Note: &propertyNote}, domain.ClassificationRemeasurement)

	d = openValue("Synthetic Credit", "Synthetic Credit Card · USD")
	if d.amount.Text() != "48.125" || d.reason != domain.ReasonReconciliation {
		t.Fatalf("liability value prefill = %q / %s", d.amount.Text(), d.reason)
	}
	cardValueNote := "Synthetic Ledger card target"
	setBankField(h, "Target amount owed · USD", &d.amount, "40.75")
	setBankField(h, "Notes", &d.note, cardValueNote)
	click("Preview change")
	if d.review == nil || d.review.Preview.Review[0].Before != "-48.125" || d.review.Preview.Review[0].After != "-40.75" {
		t.Fatalf("card value preview lost signed endpoints: %+v", d.review)
	}
	cardValue := compareAndPost(d, historyapi.ChangeCommandRequest{Kind: historyapi.ChangeValueUpdate, AccountID: card.String(),
		NewValue: "40.75", NewValueCurrency: "USD", Reason: "reconciliation", Note: &cardValueNote}, domain.ClassificationRemeasurement)

	// Manual-value transfer is a documented non-liability Wails operation.
	// The same general Ledger chooser supports both directions, while the
	// existing scoped cash and reconciliation source guards stay unchanged.
	preTransfer, err := app.ListActivities(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, direction := range []struct {
		from, to         domain.AccountID
		fromName, toName string
	}{{bank, property, "Harbor Checking", "Synthetic Property"}, {property, bank, "Synthetic Property", "Harbor Checking"}} {
		click("Record change")
		click("Record transfer")
		d = cash.draft
		if _, allowed := d.accountByID(card); allowed {
			t.Fatal("liability appeared in the general transfer account picker")
		}
		pick("From account", direction.fromName, direction.fromName+" · USD")
		pick("To account", direction.toName, direction.toName+" · USD")
		setBankField(h, "Transfer amount", &d.amount, "5.125")
		click("Preview transfer")
		if d.review == nil {
			t.Fatal("documented manual-value transfer did not reach preview")
		}
		want, err := reference.PreviewChange(ctx, historyapi.ChangeCommandRequest{
			Kind: historyapi.ChangeCashTransfer, FromAccountID: direction.from.String(),
			ToAccountID: direction.to.String(), Sent: "5.125", Received: "5.125",
			SentCurrency: "USD", ReceivedCurrency: "USD", FeeCurrency: "USD",
			EffectiveAt: d.effectiveAt().UTC().Format(time.RFC3339Nano),
		})
		got := wire.FromReviewedChangePreview(d.review.Preview)
		if err != nil || !reflect.DeepEqual(got.Review, want.Review) || !reflect.DeepEqual(got.Resulting, want.Resulting) {
			t.Fatalf("manual-value transfer preview differs: %+v / %+v / %v", got, want, err)
		}
		for _, effect := range d.review.Preview.Effects {
			if effect.Classification != domain.ClassificationInternalTransfer || effect.Target != domain.EffectTargetAccountValue {
				t.Fatalf("manual-value transfer misclassified: %+v", effect)
			}
		}
		click("Cancel")
	}
	afterTransfer, err := app.ListActivities(ctx, 100)
	if err != nil || !reflect.DeepEqual(preTransfer, afterTransfer) {
		t.Fatalf("cancelled manual-value transfer preview wrote events: %v", err)
	}
	if len(fault.attempts) != 5 {
		t.Fatalf("confirmed commands = %d, want 5", len(fault.attempts))
	}
	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := openBankFixture(t, root)
	for id, note := range map[domain.ActivityID]string{income: incomeNote, tax: taxNote, purchase: cardNote, propertyChange: propertyNote, cardValue: cardValueNote} {
		row, err := reopened.Activity(ctx, id)
		if err != nil || row.Note == nil || *row.Note != note {
			t.Fatalf("reopened exact receipt %s missing: %+v / %v", id, row, err)
		}
	}
	for _, id := range []domain.AccountID{bank, property, card} {
		got := readBankRecord(t, reopened, id).LatestValue.Amount
		want := readBankRecord(t, ref, id).LatestValue.Amount
		if !got.Amount().Equal(want.Amount()) || got.Currency() != want.Currency() {
			t.Fatalf("reopened amount differs from Wails: %s / %s", got.CanonicalAmount(), want.CanonicalAmount())
		}
	}
	if got := readBankRecord(t, reopened, bank).LatestValue.Amount; got.Amount().Sub(bankBefore.Amount()).String() != "10" {
		t.Fatalf("unrelated liability and value entries changed bank cash: %s", got.CanonicalAmount())
	}
}
