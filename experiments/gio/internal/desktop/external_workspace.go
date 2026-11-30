package desktop

import "gioui.org/layout"

// observeExternalWorkspace retires stale reads on the frame goroutine, without
// navigating or discarding the user's form/permission draft. If a modal or a
// reconciliation review is open, remember the event and refresh when it closes.
// The shared write coordinator still rejects stale confirmations meanwhile.
func (s *shell) observeExternalWorkspace(gtx layout.Context) (data, reconciliation bool) {
	var mcp, mobile, recon uint64
	if s.externalMCP != nil {
		mcp, recon = s.externalMCP.data.Load(), s.externalMCP.reconciliation.Load()
	}
	if s.externalMobile != nil {
		mobile = s.externalMobile.data.Load()
	}
	data = mcp != s.seenExternalMCP || mobile != s.seenExternalMobile
	reconciliation = recon != s.seenExternalReconciliation
	if !data && !reconciliation {
		return
	}
	if !gtx.Enabled() && s.accountProduct == nil || s.externalReconciliationDraftOpen() {
		// Don't mark the event seen; a dismissal or successful submission
		// provides the next frame on which the read can safely be replaced.
		return false, false
	}
	s.seenExternalMCP, s.seenExternalMobile, s.seenExternalReconciliation = mcp, mobile, recon
	if data {
		s.invalidateExternalReads()
	} else {
		s.invalidateReconciliationReads()
	}
	if s.settingsPage != nil && s.activeRoute() == settingsRoute {
		s.settingsPage.mcp.nextPoll = s.settingsPage.mcp.nextPoll.Add(-mcpPollInterval)
	}
	return
}

func (s *shell) externalReconciliationDraftOpen() bool {
	if s.activeRoute() == tasksRoute && s.tasks != nil {
		if c := s.tasks.holdingRecon; c != nil && (c.draft != nil ||
			c.dated != nil && c.dated.draft != nil ||
			c.cashDated != nil && c.cashDated.draft != nil) {
			return true
		}
	}
	if s.activeRoute() == accountsRoute && s.accounts != nil && s.accounts.statement != nil {
		if d := s.accounts.statement.screen; d != nil && (d.form != nil || d.review != nil || d.previewing != nil || d.committing != nil || d.uncertain) {
			return true
		}
	}
	return false
}

// A general agent write has the same scope as Wails' invalidateQueries.
// Hidden page visits retain their filters and focus; their next visit rereads
// instead of reviving old captures. Don't rerun an analysis or provider
// operation for a reconciliation-only attestation.
func (s *shell) invalidateExternalReads() {
	s.invalidateLedgerReads()
	s.refreshReconciliationDetails()
	route := s.activeRoute()
	if s.directory != nil {
		for _, list := range s.directory.lists {
			list.refreshExternal = true
		}
		if route == directoryRoute && s.trail.current().target.hasObject() {
			s.directory.object.leave()
			s.directory.object.read()
		}
	}
	if p := s.wealthHistory; p != nil {
		// Unlike most pages, Wealth History intentionally reuses its captures
		// on Back. Mark both lenses stale so a later visit cannot reuse
		// a capture from before the external write.
		if p.lens == wealthTrendLens {
			p.resumeRead = p.requested != (wealthDateRange{})
			p.accounts.current = nil
		} else {
			p.resumeRead = p.accounts.requested.from != ""
			p.current = nil
		}
		if route == wealthHistoryRoute {
			p.enter()
		}
	}
	if p := s.returns; p != nil {
		if route == returnAnalysisRoute {
			p.readRefs()
		} else {
			p.refs = analysisContext{}
		}
	}
	if p := s.assets; p != nil {
		if route == assetChangesRoute {
			p.readRefs()
		} else {
			p.refs = analysisContext{}
		}
	}
	if route == marketDataRoute && s.marketData != nil {
		s.marketData.read()
	}
	if route == dataHealthRoute && s.dataHealth != nil {
		s.dataHealth.read()
	}
}

func (s *shell) invalidateReconciliationReads() {
	if s.overviewPage != nil {
		s.overviewPage.upcoming.summary.invalidate()
	}
	if s.tasks != nil {
		s.tasks.invalidateTaskBadges()
		if s.activeRoute() == tasksRoute && s.tasks.tab == tasksReconciliation {
			s.tasks.read()
		}
	}
	s.refreshReconciliationDetails()
}

func (s *shell) refreshReconciliationDetails() {
	if s.activeRoute() == tasksRoute && s.tasks != nil {
		if c := s.tasks.holdingRecon; c != nil && c.id != "" {
			c.editScroll = s.stage.Position.Offset
			c.restoreEditScroll = c.editScroll != 0
			s.tasks.readHoldingReconciliation()
		}
	}
	if s.activeRoute() == accountsRoute && s.accounts != nil && s.accounts.statement != nil && s.accounts.statement.screen != nil {
		s.accounts.loadStatements()
	}
}
