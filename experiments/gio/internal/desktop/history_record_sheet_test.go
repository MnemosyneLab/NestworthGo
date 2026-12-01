package desktop

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/testfixture"
	historyapi "github.com/waltwang/nestworth-go/internal/wailsapi/history"
)

func TestLedgerCashDefaultAndEditedTimePersistAndOrder(t *testing.T) {
	ctx := t.Context()
	root := createFixtureRoot(t)
	app, session := openBankFixture(t, root)
	now := accountTestClock.Add(34*time.Second + 851*time.Millisecond)
	clock := func() time.Time { return now }
	testfixture.SetClock(app, clock)
	cash, page, h, finish := cashMovementHarness(t, app)
	cash.clock = clock
	page.reads.clock = clock
	h.size = image.Pt(1280, 800)
	var account domain.AccountID
	var ids [2]domain.ActivityID
	for i := range ids {
		h.click("Record change", false)
		finish()
		d := cash.draft
		pickAccountReference(h, "Receiving account", "Harbor", "Harbor Checking · USD")
		account = d.account
		if d.reason != domain.ReasonOther {
			t.Fatalf("fresh global reason = %s, want Other", d.reason)
		}
		if d.day != "2026-11-22" || d.time != "01:00" {
			t.Fatalf("default civil time in Asia/Singapore = %s %s", d.day, d.time)
		}
		if i == 1 {
			// Selecting even the same civil date is an explicit minute-precision edit.
			h.click("Effective date", true)
			h.press(key.NameReturn)
			if !d.timeEdited {
				t.Fatal("explicit date selection was not recorded")
			}
		}
		before := len(openingActivity(t, app, account))
		setBankField(h, "Amount", &d.amount, "125.4321")
		h.click("Preview change", false)
		finish()
		if d.review == nil || len(openingActivity(t, app, account)) != before {
			t.Fatal("preview did not complete without writing")
		}
		want := now
		if i == 1 {
			want = now.Truncate(time.Minute)
		}
		if got := d.review.Preview.Activity; !got.EffectiveAt.Equal(want) || got.EffectiveLocalDate != "2026-11-22" {
			t.Fatalf("review effective instant/date = %s/%s, want %s/2026-11-22", got.EffectiveAt, got.EffectiveLocalDate, want)
		}
		review := *d.review
		h.click("Confirm posting", false)
		finish()
		ids[i] = page.reads.detail.id
		got, err := app.Activity(ctx, ids[i])
		if err != nil || !got.EffectiveAt.Equal(want) || got.EffectiveLocalDate != "2026-11-22" || len(openingActivity(t, app, account)) != before+1 {
			t.Fatalf("posted instant/date/count = %+v, %v", got, err)
		}
		retry, err := review.Commit(ctx, app)
		if err != nil || retry.Activity.ID != ids[i] || len(openingActivity(t, app, account)) != before+1 {
			t.Fatalf("retry did not return the original posting: %+v, %v", retry, err)
		}
		h.click("Back to ledger activity", false)
		finish()
	}
	rows, err := app.ListActivityPage(ctx, domain.ActivityQuery{AccountID: &account, Limit: 50})
	if err != nil || len(rows.Activities) < 2 || rows.Activities[0].ID != ids[0] || rows.Activities[1].ID != ids[1] {
		t.Fatalf("same-minute activities were not ordered by their exact instants: %+v, %v", rows, err)
	}
	if got := readBankRecord(t, app, account).LatestValue.Amount.CanonicalAmount(); got != "1984.9942" {
		t.Fatalf("exact balance after both contributions = %s", got)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := openBankFixture(t, root)
	for i, id := range ids {
		got, err := reopened.Activity(ctx, id)
		want := now
		if i == 1 {
			want = now.Truncate(time.Minute)
		}
		if err != nil || !got.EffectiveAt.Equal(want) || got.EffectiveLocalDate != "2026-11-22" {
			t.Fatalf("reopened activity lost instant/date: %+v, %v", got, err)
		}
	}
}

func TestCashDraftCapturesInstantBeforeSourcesLoad(t *testing.T) {
	app, _ := openBankFixture(t, createFixtureRoot(t))
	now := accountTestClock.Add(34*time.Second + 851234567*time.Nanosecond)
	captured := now.Truncate(time.Millisecond)
	cash := newHistoryCashMovements(t.Context(), app, func() time.Time { return now }, func() {})
	cash.start(history.CashContribution)
	now = now.Add(2 * time.Minute)
	cash.workers.Wait()
	result := <-cash.draft.loading
	if result.err != nil {
		t.Fatal(result.err)
	}
	cash.draft.receiveSources(result.value, now, nil)
	if got := cash.draft.effectiveAt(); !got.Equal(captured) || cash.draft.day != "2026-11-22" || cash.draft.time != "01:00" {
		t.Fatalf("source loading changed the draft instant or local display: %s, %s %s", got, cash.draft.day, cash.draft.time)
	}
}

func TestLedgerRecordSheetPreservesFilterScrollAndFocus(t *testing.T) {
	app, _ := openBankFixture(t, createFixtureRoot(t))
	seedMixedTimeline(t, app)
	cash, timeline, h, finish := cashMovementHarness(t, app)
	h.size = image.Pt(1280, 800)
	filter := history.Filters{Kind: domain.ActivityCashIn}
	timeline.model.SetFilters(filter)
	finish()
	timeline.list.ScrollBy(7)
	h.frame()
	before := timeline.list.Position
	if before.First == 0 || len(timeline.model.Rows()) < 8 {
		t.Fatalf("fixture did not scroll the filtered ledger: %+v", before)
	}
	click := func(name string) {
		// The toolbar never needs revealing through the body scroll area.
		bounds := semanticBounds(t, &h.router, name, false)
		h.clickAt(bounds.Min.Add(bounds.Max).Div(2))
		finish()
	}
	if findPageLabel(&h.router, "Record contribution") != nil {
		t.Fatal("ledger exposes posting forms before the record trigger opens")
	}
	assertReturned := func() {
		t.Helper()
		if timeline.record.open || cash.draft != nil || !timeline.model.Filters().Equal(filter) || timeline.list.Position.First != before.First || timeline.list.Position.Offset != before.Offset {
			t.Fatalf("record closure changed the ledger visit or scroll: %+v / %+v", before, timeline.list.Position)
		}
		h.focused(&timeline.record.trigger)
	}
	click("Record change")
	h.focused(&timeline.record.sheet.close)
	if findPageLabel(&h.router, "Loaded records: 50") == nil {
		t.Fatal("opening the form removed the ledger context")
	}
	click("Cancel")
	assertReturned()
	click("Record change")
	h.press(key.NameEscape)
	finish()
	assertReturned()
	click("Record change")
	click("Close")
	assertReturned()
}

func TestLedgerDebtPaymentUsesWailsPreviewAndPosting(t *testing.T) {
	app, _, _, _ := seedBankBalanceFixture(t, true)
	ref, _, _, refBank := seedBankBalanceFixture(t, true)
	refCard := syntheticCardID(t, ref)
	cash, timeline, h, finish := cashMovementHarness(t, app)
	h.size = image.Pt(1280, 800)
	click := func(name string) { h.click(name, false); finish() }
	click("Record change")
	click("Debt payment")
	d := cash.draft
	if d == nil || d.movement != history.CashDebtPayment || d.account == "" {
		t.Fatal("ledger did not offer the supported debt editor and its eligible cash account")
	}
	h.click("Debt account", true)
	finish()
	click("Synthetic Card · USD")
	setBankField(h, "Debt principal · USD", &d.amount, "10.25")
	setBankField(h, "Interest or fee (optional) · USD", &d.fee, "1.0001")
	click("Preview change")
	if d.review == nil {
		t.Fatalf("standalone debt payment did not reach the shared preview: %v", d.problem)
	}
	request := historyapi.ChangeCommandRequest{
		Kind: historyapi.ChangeDebtPayment, DebtAccountID: refCard.String(), CashAccountID: refBank.String(),
		Principal: "10.25", PrincipalCurrency: "USD", InterestOrFee: "1.0001", InterestOrFeeCurrency: "USD",
		EffectiveLocalDate: d.day, EffectiveLocalTime: d.time,
	}
	adapter := historyapi.NewService(ref)
	compareLiabilityReview(t, d.review.Preview, adapter, request)
	click("Confirm posting")
	id := timeline.reads.detail.id
	if id == domain.ActivityID("") || timeline.record.open {
		t.Fatal("confirmed debt payment did not close the sheet and open its exact activity")
	}
	assertLiabilityPosting(t, app, id, adapter, request)
}

func TestLedgerDebtSelectDebtFirstAndPostLikeWails(t *testing.T) {
	for _, tc := range []struct {
		name, principal, fee, wantDebt string
		kind                           historyapi.ChangeCommandKind
		movement                       history.CashMovement
	}{
		{"Debt draw", "30.125", "", "110.125", historyapi.ChangeDebtDraw, history.CashDebtDraw},
		{"Debt payment", "10.1234", "0.0567", "69.8766", historyapi.ChangeDebtPayment, history.CashDebtPayment},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _, seeded := openExistingBuyFixture(t)
			ref, _, _, refSeeded := openExistingBuyFixture(t)
			ids := seedReconciliationDebtAccounts(t, app, seeded.account)
			refIDs := seedReconciliationDebtAccounts(t, ref, refSeeded.account)
			clock := func() time.Time { return time.Date(2026, 11, 23, 4, 0, 0, 0, time.UTC) }
			testfixture.SetClock(app, clock)
			testfixture.SetClock(ref, clock)
			cash, timeline, h, finish := cashMovementHarness(t, app)
			cash.clock, timeline.reads.clock = clock, clock
			click := func(name string) { h.click(name, false); finish() }
			adapter := historyapi.NewService(ref)
			before := len(openingActivity(t, app, ids.loan))
			for _, confirm := range []bool{false, true} {
				click("Record change")
				click(tc.name)
				d := cash.draft
				if d == nil || d.movement != tc.movement || d.account != "" {
					t.Fatal("two eligible cash endpoints must allow independent selection")
				}
				debtBounds := semanticBounds(t, &h.router, "Debt account", true)
				cashBounds := semanticBounds(t, &h.router, "Cash account", true)
				if debtBounds.Min.Y >= cashBounds.Min.Y || debtBounds.Dx() != cashBounds.Dx() {
					t.Fatalf("debt/cash picker order or width: %v / %v", debtBounds, cashBounds)
				}
				pickAccountReference(h, "Debt account", "Synthetic Fixed Loan", "Synthetic Fixed Loan · USD")
				if d.destination != ids.loan || d.account != "" {
					t.Fatalf("debt selection must not require or select cash: %s / %s", d.destination, d.account)
				}
				pickAccountReference(h, "Cash account", "Harbor Brokerage", "Harbor Brokerage · USD")
				if d.destination != ids.loan || d.account != ids.holdings {
					t.Fatal("cash selection must preserve the chosen loan")
				}
				setBankField(h, "Debt principal · USD", &d.amount, tc.principal)
				if tc.fee != "" {
					setBankField(h, "Interest or fee (optional) · USD", &d.fee, tc.fee)
				}
				click("Preview change")
				if d.review == nil || len(openingActivity(t, app, ids.loan)) != before {
					t.Fatalf("preview did not complete without writing: %v", d.problem)
				}
				request := historyapi.ChangeCommandRequest{Kind: tc.kind, DebtAccountID: refIDs.loan.String(), CashAccountID: refIDs.holdings.String(),
					Principal: tc.principal, PrincipalCurrency: "USD", InterestOrFee: tc.fee, InterestOrFeeCurrency: "USD",
					EffectiveLocalDate: d.day, EffectiveLocalTime: d.time}
				compareLiabilityReview(t, d.review.Preview, adapter, request)
				if !confirm {
					click("Cancel")
					if timeline.record.open || cash.draft != nil || len(openingActivity(t, app, ids.loan)) != before {
						t.Fatal("cancel changed the ledger or retained the draft")
					}
					continue
				}
				click("Confirm posting")
				if timeline.reads.detail.id == "" || timeline.record.open {
					t.Fatal("confirmation did not open the posted activity")
				}
				assertLiabilityPosting(t, app, timeline.reads.detail.id, adapter, request)
				if got := readBankRecord(t, app, ids.loan).LatestValue.Amount.CanonicalAmount(); got != tc.wantDebt {
					t.Fatalf("loan balance = %s; want %s", got, tc.wantDebt)
				}
			}
		})
	}
}

// Verify reason as a persisted business fact, not only the picker caption.
// Both explicit Contribution and untouched Other still use the same shared
// external-inflow classification, exact money and guarded confirmation.
func TestLedgerMoneyAddedDefaultReasonAndExplicitContributionMatchWails(t *testing.T) {
	for _, tc := range []struct {
		name, amountLabel, previewLabel, confirmLabel string
		reason                                        domain.ActivityReason
	}{
		{"untouched Other", "Amount", "Preview change", "Confirm posting", domain.ReasonOther},
		{"explicit Contribution", "Contribution amount", "Preview contribution", "Confirm contribution", domain.ReasonContribution},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			root := createFixtureRoot(t)
			seed, seedSession := openBankFixture(t, root)
			records, err := seed.ListAccounts(ctx, domain.AccountFilter{})
			if err != nil || len(records) != 1 {
				t.Fatalf("synthetic account fixture: %v / %v", records, err)
			}
			account := records[0].Account.ID
			if err := seedSession.Close(); err != nil {
				t.Fatal(err)
			}
			ref, _ := openBankFixture(t, copyBankProfile(t, root))
			app, storage := openBankFixture(t, root)
			cash, page, h, finish := cashMovementHarness(t, app)
			click := func(label string) { h.click(label, false); finish() }
			adapter := historyapi.NewService(ref)
			before := len(openingActivity(t, app, account))
			originalBalance := readBankRecord(t, app, account).LatestValue.Amount
			for _, confirm := range []bool{false, true} {
				click("Record change")
				d := cash.draft
				if d == nil || d.reason != domain.ReasonOther || d.movement != history.CashContribution {
					t.Fatal("new global Money added does not start with Other")
				}
				assertPageLabel(t, &h.router, "Other")
				pickAccountReference(h, "Receiving account", "Harbor", "Harbor Checking · USD")
				if d.reason != domain.ReasonOther || d.account != account {
					t.Fatal("ordinary receiving account changed the untouched reason")
				}
				if tc.reason == domain.ReasonContribution {
					chooseLedgerContribution(h, finish)
				}
				if d.reason != tc.reason {
					t.Fatalf("form reason = %s, want %s", d.reason, tc.reason)
				}
				setBankField(h, tc.amountLabel, &d.amount, "25.4321")
				click(tc.previewLabel)
				if d.review == nil || d.review.Preview.Activity.Reason != tc.reason ||
					len(d.review.Preview.Effects) != 1 || d.review.Preview.Effects[0].Classification != domain.ClassificationExternalInflow ||
					len(openingActivity(t, app, account)) != before {
					t.Fatal("preview altered the selected reason, effect classification or ledger")
				}
				request := historyapi.ChangeCommandRequest{Kind: historyapi.ChangeMoneyAdded, AccountID: account.String(), Amount: "25.4321", Currency: "USD",
					Reason: string(tc.reason), EffectiveAt: d.effectiveAt().UTC().Format(time.RFC3339Nano)}
				compareLiabilityReview(t, d.review.Preview, adapter, request)
				click("Back to details")
				if cash.draft != d || d.reason != tc.reason || d.amount.Text() != "25.4321" || d.review != nil {
					t.Fatal("Back to details reset the existing draft")
				}
				click(tc.previewLabel)
				if !confirm {
					click("Cancel")
					if cash.draft != nil || page.record.open || len(openingActivity(t, app, account)) != before ||
						readBankRecord(t, app, account).LatestValue.Amount.CanonicalAmount() != originalBalance.CanonicalAmount() {
						t.Fatal("cancelled review changed the ledger")
					}
					continue
				}
				click(tc.confirmLabel)
				id := page.reads.detail.id
				if id == "" || page.record.open {
					t.Fatal("confirmation did not open the posted receipt")
				}
				assertLiabilityPosting(t, app, id, adapter, request)
				if err := storage.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, _ := openBankFixture(t, root)
				saved, err := reopened.Activity(ctx, id)
				if err != nil || saved.Reason != tc.reason || saved.Kind != domain.ActivityCashIn || len(saved.Effects) != 1 ||
					saved.Effects[0].Classification != domain.ClassificationExternalInflow || saved.Effects[0].Money.CanonicalAmount() != "25.4321" ||
					len(openingActivity(t, reopened, account)) != before+1 ||
					readBankRecord(t, reopened, account).LatestValue.Amount.CanonicalAmount() != "1759.5621" {
					t.Fatalf("reopened activity/classification or balance: %+v / %v", saved, err)
				}
			}
		})
	}
}
