package desktop

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/internal/domain"
)

// Route Tab as Gio's Window does: first offer the system key to explicit
// handlers, then use the toolkit's normal forward/backward traversal and
// RevealFocus for an unhandled key. Do not focus the expected control directly.
func pressLedgerTab(h *previewHarness, backwards bool) {
	h.t.Helper()
	modifiers, direction := key.Modifiers(0), key.FocusForward
	if backwards {
		modifiers, direction = key.ModShift, key.FocusBackward
	}
	// Consume the preceding frame's wakeup, like the window event loop.
	h.router.WakeupTime()
	h.router.Queue(input.SystemEvent{Event: key.Event{Name: key.NameTab, State: key.Press, Modifiers: modifiers}})
	if _, handled := h.router.WakeupTime(); !handled {
		h.router.MoveFocus(direction)
		if _, handled := h.router.WakeupTime(); handled {
			h.router.RevealFocus(image.Rectangle{Max: h.size})
		}
	}
	h.frame()
	h.router.Queue(key.Event{Name: key.NameTab, State: key.Release, Modifiers: modifiers})
	h.frame()
}

func TestLedgerWithdrawalReviewAndPostedReceiptKeepKeyboardFocus(t *testing.T) {
	for _, tc := range []struct {
		name string
		size image.Point
	}{
		{"narrow", image.Pt(900, 660)},
		{"compact", image.Pt(665, 480)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testLedgerWithdrawalReviewAndPostedReceiptKeepKeyboardFocus(t, tc.size)
		})
	}
}

func testLedgerWithdrawalReviewAndPostedReceiptKeepKeyboardFocus(t *testing.T, size image.Point) {
	app, _ := openBankFixture(t, createFixtureRoot(t))
	fault := &cashMovementFault{Service: app}
	cash, page, h, finish := cashMovementHarness(t, fault)
	h.size = size
	// Mount the actual global Assistant control without a provider/runtime.
	// It must not steal focus from the record sheet or successful receipt.
	h.shell.attachAssistant(t.Context(), nil, func() {})
	finish()
	assistant := &h.shell.assistantPanel.trigger
	var account domain.AccountID
	var before int
	click := func(label string) { h.click(label, false); finish() }
	tab := func(backwards bool) {
		pressLedgerTab(h, backwards)
		if h.router.Source().Focused(assistant) {
			t.Fatal("Tab escaped the current ledger flow to the global Assistant")
		}
	}

	openReview := func() *cashMovementDraft {
		t.Helper()
		click("Record change")
		h.focused(&page.record.sheet.close)
		click("Record withdrawal")
		d := cash.draft
		if d == nil || d.movement != history.CashWithdrawal || d.account == "" {
			t.Fatal("untouched withdrawal did not select the unique eligible synthetic cash account")
		}
		if account == "" {
			account = d.account
			before = len(openingActivity(t, app, account))
		}
		setBankField(h, "Withdrawal amount", &d.amount, "25")
		h.focused(&d.amount.Editor)
		for range 24 {
			if h.router.Source().Focused(&d.preview) {
				break
			}
			tab(false)
		}
		h.focused(&d.preview)
		h.press(key.NameReturn)
		finish()
		if d.review == nil || len(fault.attempts) != 0 || len(openingActivity(t, app, account)) != before {
			t.Fatal("keyboard Preview did not produce a non-writing review")
		}
		if !h.router.Source().Focused(&d.post) {
			t.Fatal("Preview did not hand keyboard focus to the mounted Confirm button")
		}
		// The reviewed form is frozen. Verify real reverse tab order and the
		// two modal boundaries, not a direct click/programmatic focus.
		tab(true)
		h.focused(&d.edit)
		tab(true)
		h.focused(&d.cancel)
		tab(false)
		h.focused(&d.edit)
		tab(false)
		h.focused(&d.post)
		tab(false)
		h.focused(&page.record.sheet.close)
		tab(true)
		h.focused(&d.post)
		if len(fault.attempts) != 0 {
			t.Fatal("focus traversal submitted the reviewed activity")
		}
		return d
	}

	d := openReview()
	tab(true)
	tab(true)
	h.focused(&d.cancel)
	h.press(key.NameReturn)
	finish()
	if page.record.open || cash.draft != nil || len(fault.attempts) != 0 || len(openingActivity(t, app, account)) != before {
		t.Fatal("keyboard Cancel left the sheet open or wrote ledger data")
	}
	h.focused(&page.record.trigger)

	d = openReview()
	h.focused(&d.post)
	h.press(key.NameReturn) // exactly one explicit financial confirmation
	finish()
	receipt := page.reads.detail
	if receipt == nil || receipt.record == nil || receipt.id == "" || page.record.open || len(fault.attempts) != 1 {
		t.Fatal("single keyboard confirmation did not open the exact posted receipt")
	}
	if !h.router.Source().Focused(&receipt.back) {
		t.Fatal("successful receipt did not focus Back to ledger activity")
	}
	// A receipt is an ordinary page, not a modal. Forward Tab must enter
	// its actions; reverse Tab must return to Back, not the page container.
	tab(false)
	if receipt.record.Repeatable && page.reads.repeatAPI != nil {
		h.focused(&receipt.repeat)
	} else {
		h.focused(&receipt.correct)
	}
	tab(true)
	h.focused(&receipt.back)
	h.press(key.NameReturn)
	finish()
	if page.reads.detail != nil || page.record.open || cash.draft != nil {
		t.Fatal("keyboard Back did not restore the original ledger visit")
	}
	h.focused(&page.record.trigger)
	record, err := app.Activity(t.Context(), receipt.id)
	if err != nil || record.Kind != domain.ActivityCashOut || record.Reason != domain.ReasonOther ||
		len(record.Effects) != 1 || record.Effects[0].Money.CanonicalAmount() != "25" ||
		record.Effects[0].Classification != domain.ClassificationExternalOutflow ||
		len(fault.attempts) != 1 || len(openingActivity(t, app, account)) != before+1 ||
		readBankRecord(t, app, account).LatestValue.Amount.CanonicalAmount() != "1709.13" {
		t.Fatalf("focus traversal or receipt exit changed the one exact withdrawal: %+v / %v", record, err)
	}
}
