package desktop

import (
	"fmt"
	"github.com/google/uuid"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/history"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const (
	assistantRuntimeUnavailable = "secure_runtime_unavailable"
	assistantModeReadOnly       = "readonly"
	assistantModeReadWrite      = "readwrite"
	assistantPageOverview       = "overview"
	assistantPageAccount        = "account"
	assistantPageAccounts       = "accounts"
	assistantPageUnsupported    = "unsupported"
	assistantPageModule         = "page"
	assistantRoleHeading        = "heading"
)

// Published hints are not financial evidence. The shared runtime resolves the
// authoritative Overview/Account facts and validates every requested target.
func (s *shell) assistantPageSelection() assistant.PageSelection {
	target := s.trail.current().target
	switch target.route {
	case overviewRoute:
		return assistant.PageSelection{Kind: assistantPageOverview}
	case accountsRoute:
		if target.account != "" {
			return assistant.PageSelection{Kind: assistantPageAccount, AccountID: target.account.String()}
		}
		return assistant.PageSelection{Kind: assistantPageAccounts}
	default:
		return assistant.PageSelection{}
	}
}

// No unreviewed native-control addresses, editable values, security settings,
// or credentials are given to the model. Unsupported capture is explicit.
func (s *shell) assistantPageContent() assistant.PageContent {
	limit := s.preferences.language.Text(i18n.AssistantPageLimited)
	unsupported := assistant.PageContent{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("%d:%s:%s", s.trail.current().id, assistantPageUnsupported, limit))).String(), Page: assistantPageUnsupported, Limitations: []string{limit}}
	recordVisible := s.assistantLedgerRecordVisible()
	if s.assistantBlocked() && !recordVisible || s.activeRoute() == settingsRoute || s.assistantPanel == nil {
		return unsupported
	}
	a := s.assistantPanel
	if a.pageCaptureVisit == s.trail.current().id && a.pageCaptureVersion == s.seenLedgerVersion && a.pageCaptureRecord == recordVisible && a.pageCapture.ID != "" {
		return a.pageCapture
	}
	return unsupported
}

func (s *shell) assistantBlocked() bool {
	return s.onboarding != nil || s.settingsPage.backup.committing() || s.historyDetailOpen() || s.settingsPage.confirming || s.confirmingArchive() || s.directoryCreationOpen() || s.instrumentCatalogEditorOpen() || s.accountCreationOpen() ||
		(s.accounts != nil && s.activeRoute() == accountsRoute && s.accounts.accountActionOpen()) || s.accountProduct != nil || s.accountMaintenanceBlocking() ||
		s.fundsReservationOpen() || s.fundsPolicyOpen() || s.fundsProductSetupOpen() || s.fundsProductTermsOpen() || s.returnDetailOpen() || s.assetDetailOpen() || s.healthRepairOpen() || s.snapshotRepairOpen() || s.wealthDetailOpen() || s.manualQuoteOpen() || s.marketOperationOpen() || s.quoteHistoryOpen() || s.fxSourceOpen() || s.instrumentSourceOpen() || s.agentEvidenceOpen() || s.historyRecordOpen() || s.startReconciliationReviewOpen() || s.portfolioPositionImportOpen() ||
		(s.tasks != nil && s.activeRoute() == tasksRoute && (s.tasks.reviewIgnoreOpen() || s.tasks.reviewManagementOpen())) || s.overlay.Trigger != nil
}

func assistantNavigation(target assistant.ModelNavigationTarget) *navigationRequest {
	if !target.Valid() {
		return nil
	}
	request := &navigationRequest{fromAssistant: true, target: navigationTarget{route: routeID(target.Kind)}}
	switch target.Kind {
	case "account":
		request.target = navigationTarget{route: accountsRoute, account: domain.AccountID(target.AccountID)}
	case "return-analysis":
		request.target.route = returnAnalysisRoute
		tab := returnCalendarTab
		if target.Tab == "trend" {
			tab = returnTrendTab
		} else if target.Tab == "contribution" {
			tab = returnContributionTab
		}
		request.returns = &returnAnalysisVisit{tab: tab}
	case "return-trend":
		a := target.Trend
		month, _ := time.Parse("2006-01-02", a.To)
		selection := analysisSelection{scope: domain.AnalysisScope{Kind: domain.ScopeHousehold}, valuation: domain.Valuation(a.Valuation), excludeCash: !a.IncludeCash, from: a.From, to: a.To, account: target.AccountID, currency: a.Currency, assetClass: a.AssetClass}
		request.target.route = returnAnalysisRoute
		request.returns = &returnAnalysisVisit{tab: returnTrendTab, selection: selection, display: application.ReturnTrendDisplay(a.Display), month: returnMonth(month), expanded: true}
	}
	return request
}

func (s *shell) assistantNavigationMatches(request navigationRequest) bool {
	if s.trail.current().target != request.target {
		return false
	}
	if request.returns != nil {
		if s.returns == nil || s.returns.tab != request.returns.tab {
			return false
		}
		if request.returns.display != "" {
			return s.returns.filters.selection == request.returns.selection && s.returns.output.display == request.returns.display
		}
	}
	return true
}

// Only the ordinary, unlinked Ledger money-added/removed draft and its
// displayed preview are part of the audited Full page-control slice. Transfer,
// debt, investment, linked reconciliation, unknown receipt and confirmation
// actions stay human-only on this native UI. The existing shared Full registry
// remains available under its own explicit permission and receipt contract.
func (s *shell) assistantLedgerRecordVisible() bool {
	p := s.historyPage
	if s.assistantPanel == nil || !s.assistantPanel.open || s.activeRoute() != historyRoute || p == nil || !p.record.open || p.cashMovements == nil || p.record.overlay.Trigger != nil {
		return false
	}
	cash := p.cashMovements
	d := cash.draft
	return d != nil && d.ledgerEntry && cash.linked == nil && cash.account == "" && (d.movement == history.CashContribution || d.movement == history.CashWithdrawal) && d.posting == nil && !d.uncertain && (p.investment == nil || p.investment.draft == nil)
}
func (s *shell) assistantLedgerDraftEditable() bool {
	if !s.assistantLedgerRecordVisible() {
		return false
	}
	d := s.historyPage.cashMovements.draft
	return d.review == nil && d.loading == nil && d.previewing == nil && d.posting == nil
}
func (s *shell) assistantLedgerDraftControl(tag any) bool {
	if !s.assistantLedgerDraftEditable() {
		return false
	}
	d := s.historyPage.cashMovements.draft
	return tag == &d.accountPicker.Trigger || tag == &d.currencyPicker.Trigger || tag == &d.reasonPicker.Trigger || tag == &d.datePicker.Trigger || tag == &d.amount.Editor || tag == &d.note.Editor
}
