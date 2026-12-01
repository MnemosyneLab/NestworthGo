package desktop

import (
	"slices"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/domain"
)

// The general Ledger picker shares the same eligible active accounts and
// ordinary holdings as the account and position workflows. It chooses a
// settlement account before loading the authoritative per-account trade
// sources. A sell cannot offer an account without a positive position; a
// dividend can use an active zero-quantity position, matching LoadInvestmentSources.
func ledgerInvestmentAccounts(sources history.PositionSources, kind domain.ActivityKind) []domain.Account {
	accounts := slices.Clone(sources.Accounts)
	if kind == domain.ActivityBuy {
		return accounts
	}
	eligible := make(map[domain.AccountID]bool)
	for _, item := range sources.Holdings {
		if kind == domain.ActivityCashDividend || kind == domain.ActivitySell && !item.Holding.Quantity.IsZero() {
			eligible[item.Account.ID] = true
		}
	}
	return slices.DeleteFunc(accounts, func(account domain.Account) bool {
		return !eligible[account.ID]
	})
}

func (f *accountInvestment) startLedgerInvestment(run investmentRuntime, kind domain.ActivityKind) {
	f.draft = newAccountInvestmentDraft(kind, domain.Account{})
	d := f.draft
	d.ledgerEntry, d.pickAccount, d.focusAccount = true, true, true
	d.focusInput = false
	d.ledgerCaptured = run.clock()
	f.loadLedgerAccounts(run)
}

func (f *accountInvestment) loadLedgerAccounts(run investmentRuntime) {
	d := f.draft
	d.sources, d.accounts, d.loading, d.sourceProblem = nil, nil, nil, i18n.NoMessage
	d.ledgerPositions = nil
	d.accountsLoaded = false
	d.accountsLoading = runHistoryRead(run.workers, run.invalidate, func() (history.PositionSources, error) {
		return history.LoadPositionSources(run.ctx, f.service)
	})
}

func (f *accountInvestment) pollLedgerAccounts(run investmentRuntime) {
	d := f.draft
	if !d.ledgerEntry {
		return
	}
	select {
	case result := <-d.accountsLoading:
		d.accountsLoading = nil
		if result.err != nil {
			d.sourceProblem = tradeProblem(result.err, d.labels(), i18n.BuySourcesFailed)
			return
		}
		d.accountsLoaded = true
		d.accounts = ledgerInvestmentAccounts(result.value, d.kind)
		d.ledgerPositions = &result.value
		if d.day == "" {
			d.captureTime(d.ledgerCaptured)
		}
		if d.kind == domain.ActivityCashDividend {
			items := result.value.Holdings
			at := slices.IndexFunc(items, func(item history.PositionHolding) bool { return item.Holding.ID == d.ledgerDividendHolding })
			if at < 0 && len(items) == 1 {
				at = 0
			}
			if at >= 0 {
				d.ledgerDividendHolding, d.account = items[at].Holding.ID, items[at].Account
				f.loadSources(run)
			} else {
				d.ledgerDividendHolding, d.account = "", domain.Account{}
				d.chooseInstrument("")
			}
			return
		}
		if d.account.ID != "" {
			at := slices.IndexFunc(d.accounts, func(a domain.Account) bool { return a.ID == d.account.ID })
			if at >= 0 {
				d.account = d.accounts[at]
				f.loadSources(run)
				return
			}
			d.account = domain.Account{}
			d.chooseInstrument("")
			d.problem = d.labels().scope
			d.focusAccount = true
			return
		}
		// Let multiple eligible accounts be chosen explicitly. A single
		// account may be preselected, but the picker stays visible and owns
		// the initial focus so the user can verify the settlement destination.
		if len(d.accounts) == 1 {
			d.account = d.accounts[0]
			f.loadSources(run)
		}
	default:
	}
}
