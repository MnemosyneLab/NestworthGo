package desktop

import (
	"image"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/appports"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
	"github.com/waltwang/nestworth-go/internal/mcpserver"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type gioMCPTransport struct{ token string }

func (t gioMCPTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(request)
}

func gioMCPClient(t *testing.T, connection mcpserver.Connection) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "synthetic-gio-qa", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: connection.Endpoint, HTTPClient: &http.Client{Transport: gioMCPTransport{connection.Token}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal("could not connect synthetic MCP client", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func gioMCPCall(t *testing.T, session *mcp.ClientSession, name string, args any) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || res == nil || res.IsError {
		t.Fatalf("synthetic MCP %s did not succeed: %v", name, err)
	}
}

func gioMCPStatus(t *testing.T, connection mcpserver.Connection) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, connection.Endpoint, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+connection.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal("local MCP status request", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func finishMCPSettings(h *previewHarness, p *settingsPage) {
	p.prefs.wait()
	h.frame()
}

func openMCPProfile(t *testing.T, path string, clock func() time.Time) (*sqlite.DB, *application.Service) {
	t.Helper()
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db).WithDefaultReviewOptimizations()
	service := application.NewService(repo)
	appports.Wire(service)
	appports.AttachSQLiteHistory(service, repo)
	service.SetClock(clock)
	service.SetLiveDatabasePath(db.Path)
	service.SetUILanguage("en")
	if _, err := service.Bootstrap(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db, service
}

// Both the UI and the HTTP client use the same application/SQLite service;
// the external client is a synthetic loopback client, never a real agent.
func TestGioMCPSettingsLifecycleAndExternalDirectoryRefresh(t *testing.T) {
	dir := t.TempDir()
	dbPath, settingsPath := filepath.Join(dir, "synthetic.db"), filepath.Join(dir, "preferences.json")
	clock := func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	db, service := openMCPProfile(t, dbPath, clock)
	ctx := t.Context()
	if err := service.CompleteOnboarding(ctx, application.OnboardingInput{
		HouseholdName: "Synthetic Gio MCP QA", BaseCurrency: "USD", MemberNames: []string{"Synthetic owner"},
	}); err != nil {
		t.Fatal(err)
	}
	runtime := NewMCPRuntime(service, db, settingsPath)
	t.Cleanup(runtime.Close)
	members := newMembersList(ctx, service, func() {})
	t.Cleanup(func() { members.workers.Wait() })
	h := newShellHarnessWithPages(t, ledgerPages{
		directory: newDirectoryPage(members), version: service.MobileDataVersion,
	})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(1120, 960)
	p := h.shell.settingsPage
	runtime.attach(h.shell, func() {})
	if err := runtime.Resume(); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.click("Settings", false)
	h.click(i18n.English.Text(settingsTabs[settingsAgent]), false)
	finishMCPSettings(h, p)
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.MCPStopped))
	// Render the same entry at compact size in both appearances and all UI
	// languages. The action must remain reachable in the page's normal scroll.
	h.size = image.Pt(665, 480)
	for _, language := range []i18n.Language{i18n.English, i18n.SimplifiedChinese, i18n.TraditionalChinese, i18n.Japanese} {
		p.prefs.saved.Language = settings.Language(language)
		for _, appearance := range []settings.Appearance{settings.AppearanceLight, settings.AppearanceDark} {
			p.prefs.saved.Appearance = appearance
			h.frame()
			button := h.revealed(language.Text(i18n.MCPEnable), false)
			if button.Empty() || button.Min.X < 0 || button.Max.X > h.size.X || button.Min.Y < headerHeight || button.Max.Y > h.size.Y {
				t.Fatalf("compact MCP action is unreachable: %s/%s %v", language, appearance, button)
			}
		}
	}
	p.prefs.saved.Language, p.prefs.saved.Appearance = settings.LanguageEnglish, settings.AppearanceLight
	h.size = image.Pt(1120, 960)
	h.frame()
	finishMCPSettings(h, p)
	before := service.MobileDataVersion()

	// Choosing a permission is a draft, not an authorization. Canceling the
	// open picker, or selecting then leaving the panel, creates neither a
	// listener nor a ledger write.
	h.click(i18n.English.Text(i18n.MCPPermission), true)
	h.press(key.NameDownArrow)
	h.press(key.NameEscape)
	if p.mcp.selectedMode() != mcpserver.ReadOnly || runtime.server.Status().Running || service.MobileDataVersion() != before {
		t.Fatal("cancelled permission picker changed runtime or ledger")
	}
	h.click(i18n.English.Text(i18n.MCPEnable), false)
	finishMCPSettings(h, p)
	if !p.mcp.status.Running || p.mcp.status.Mode != mcpserver.ReadOnly {
		t.Fatal("read-only listener did not start")
	}
	readOnly, err := runtime.server.Connection()
	if err != nil {
		t.Fatal(err)
	}
	readonlyClient := gioMCPClient(t, readOnly)
	gioMCPCall(t, readonlyClient, "get_context", map[string]any{})
	if _, err := readonlyClient.CallTool(ctx, &mcp.CallToolParams{Name: "create_member", Arguments: map[string]any{}}); err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatal("read-only client unexpectedly reached a write")
	}

	h.click(i18n.English.Text(i18n.MCPShowConnection), false)
	finishMCPSettings(h, p)
	if !strings.Contains(p.mcp.connection.Text(), readOnly.Token) {
		t.Fatal("explicit Show did not display the connection configuration")
	}
	h.click(i18n.English.Text(i18n.MCPHide), false)
	if p.mcp.connection.Text() != "" {
		t.Fatal("Hide retained plaintext")
	}
	h.click(i18n.English.Text(i18n.MCPShowConnection), false)
	finishMCPSettings(h, p)
	h.click("Directory", false)
	members.workers.Wait()
	h.frame()
	if p.mcp.connection.Text() != "" {
		t.Fatal("leaving Settings retained plaintext")
	}
	h.click("Back", false)
	finishMCPSettings(h, p)
	if p.active != settingsAgent || p.mcp.connection.Text() != "" {
		t.Fatal("Back did not restore the Agent tab without the connection secret")
	}

	h.click(i18n.English.Text(i18n.MCPPermission), true)
	h.press(key.NameDownArrow)
	h.press(key.NameReturn)
	if p.mcp.selectedMode() != mcpserver.ReadWrite || runtime.server.Status().Mode != mcpserver.ReadOnly {
		t.Fatal("selection silently applied the permission")
	}
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.MCPWriteHelp))
	h.click(i18n.English.Text(i18n.MCPApply), false)
	finishMCPSettings(h, p)
	readWrite, err := runtime.server.Connection()
	if err != nil || readWrite.Token == readOnly.Token || p.mcp.status.Mode != mcpserver.ReadWrite {
		t.Fatal("explicit Apply did not rotate the credential and enable read/write")
	}
	// The normal revoked credential is denied by the shared server.
	readOnly.Endpoint = readWrite.Endpoint
	if status := gioMCPStatus(t, readOnly); status != http.StatusUnauthorized {
		t.Fatalf("revoked credential status %d", status)
	}

	h.click("Directory", false)
	members.workers.Wait()
	h.frame()
	client := gioMCPClient(t, readWrite)
	args := map[string]any{"operationId": uuid.NewString(), "input": map[string]string{"name": "Synthetic external member"}}
	gioMCPCall(t, client, "create_member", args)
	gioMCPCall(t, client, "create_member", args)
	h.frame()
	members.workers.Wait()
	h.frame()
	assertPageLabel(t, &h.router, "Synthetic external member")
	count := 0
	for _, row := range members.rows {
		if row.Name == "Synthetic external member" {
			count++
		}
	}
	if count != 1 || runtime.events.data.Load() != 1 {
		t.Fatalf("retry did not retain exactly one member and one invalidation: rows=%d revisions=%d", count, runtime.events.data.Load())
	}
	h.click("Back", false)
	finishMCPSettings(h, p)
	assertPageLabel(t, &h.router, "create_member")
	assertPageLabel(t, &h.router, i18n.English.Text(i18n.MCPOperationSucceeded))
	if p.mcp.connection.Text() != "" {
		t.Fatal("the operation history exposed a token")
	}

	// Normal quit closes the endpoint, preserving the user's preference and
	// receipt in the isolated configuration repository. Reopen from disk.
	_ = client.Close()
	_ = readonlyClient.Close()
	p.prefs.wait()
	members.workers.Wait()
	runtime.Close()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopenedDB, reopenedService := openMCPProfile(t, dbPath, clock)
	resumed := NewMCPRuntime(reopenedService, reopenedDB, settingsPath)
	t.Cleanup(resumed.Close)
	if err := resumed.Resume(); err != nil {
		t.Fatal(err)
	}
	after, err := resumed.server.Connection()
	if err != nil || after.Token != readWrite.Token || resumed.server.Status().Mode != mcpserver.ReadWrite {
		t.Fatal("reopen lost the authorized connection")
	}
	durable := newMembersList(ctx, reopenedService, func() {})
	durable.start(directoryChange{})
	durable.workers.Wait()
	durable.receive()
	count = 0
	for _, row := range durable.rows {
		if row.Name == "Synthetic external member" {
			count++
		}
	}
	ops, err := resumed.server.RecentOperations()
	if count != 1 || err != nil || len(ops) != 1 || ops[0].Status != "succeeded" {
		t.Fatal("reopen did not retain the member and one operation receipt")
	}
	if err := resumed.RevokeForRestore(ctx); err != nil {
		t.Fatal(err)
	}
	if resumed.server.Status().Running || gioMCPStatus(t, after) != http.StatusUnauthorized {
		t.Fatal("restore fence did not revoke the running generation")
	}

	// Fail Resume using an occupied local port, then use the same settings
	// entry to retry. No remote service or production credential is involved.
	resumed.Close()
	parsed, err := url.Parse(after.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	blocker, err := net.Listen("tcp4", parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	retrying := NewMCPRuntime(reopenedService, reopenedDB, settingsPath)
	t.Cleanup(retrying.Close)
	if err := retrying.Resume(); err == nil || retrying.server.Status().Error != "port_unavailable" {
		t.Fatal("occupied port was not reported")
	}
	retryHarness, retryPage := generalSettingsHarness(t)
	retrying.attach(retryHarness.shell, func() {})
	retryHarness.click(i18n.English.Text(settingsTabs[settingsAgent]), false)
	finishMCPSettings(retryHarness, retryPage)
	assertPageLabel(t, &retryHarness.router, i18n.English.Text(i18n.MCPPortUnavailable))
	_ = blocker.Close()
	retryHarness.click(i18n.English.Text(i18n.MCPEnable), false)
	finishMCPSettings(retryHarness, retryPage)
	if !retrying.server.Status().Running {
		t.Fatal("explicit retry after port recovery did not start")
	}
	retryHarness.click(i18n.English.Text(i18n.MCPDisable), false)
	finishMCPSettings(retryHarness, retryPage)
	if retrying.server.Status().Running {
		t.Fatal("Disable did not revoke the listener")
	}
	retrying.Close()
	disabled := NewMCPRuntime(reopenedService, reopenedDB, settingsPath)
	t.Cleanup(disabled.Close)
	if err := disabled.Resume(); err != nil || disabled.server.Status().Running {
		t.Fatal("disabled listener resumed on reopen")
	}
	if _, err := disabled.server.Connection(); err == nil {
		t.Fatal("disabled listener offered a connection")
	}
}

// Reconciliation-only events do not invalidate all the financial captures,
// but they do schedule the existing reconciliation badges. A broad event
// marks hidden Wealth History and analysis references stale without rerouting.
func TestGioMCPExternalReadScope(t *testing.T) {
	h := newShellHarness(t)
	s := h.shell
	events := new(externalWorkspaceEvents)
	s.externalMCP = events
	s.wealthHistory = &wealthHistoryPage{lens: wealthTrendLens, current: &wealthHistoryCapture{}, requested: wealthDateRange{from: "2026-11-01", to: "2026-11-02"}}
	s.returns = &returnAnalysisPage{refs: analysisContext{origin: &wealthHistoryOrigin{first: "2026-11-01", location: time.UTC}}}
	s.assets = &assetChangesPage{refs: analysisContext{origin: &wealthHistoryOrigin{first: "2026-11-01", location: time.UTC}}}
	events.reconciliationChanged()
	h.frame()
	if s.wealthHistory.resumeRead || s.returns.refs.origin == nil || s.assets.refs.origin == nil || s.seenExternalReconciliation != 1 {
		t.Fatal("session-only event invalidated unrelated financial captures")
	}
	events.changed()
	h.frame()
	if !s.wealthHistory.resumeRead || s.returns.refs.origin != nil || s.assets.refs.origin != nil || s.seenExternalMCP != 1 {
		t.Fatal("general MCP write did not stale hidden analysis")
	}
	if s.activeRoute() != overviewRoute {
		t.Fatal("external invalidation changed the navigation route")
	}
}

func TestGioMCPExternalFinancialPosting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "synthetic-posting.db")
	clock := func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	db, service := openMCPProfile(t, path, clock)
	ctx := t.Context()
	if err := service.CompleteOnboarding(ctx, application.OnboardingInput{
		HouseholdName: "Synthetic external posting", BaseCurrency: "USD", MemberNames: []string{"Synthetic owner"},
		Timezone: "UTC", HistoryStartDate: "2026-11-29",
	}); err != nil {
		t.Fatal(err)
	}
	members, err := service.ListMembers(ctx, false)
	if err != nil || len(members) != 1 {
		t.Fatal("synthetic owner unavailable", err)
	}
	record, err := service.CreateAccount(ctx, application.AccountInput{
		Name: "Synthetic checking", AccountType: "bank_account", BalanceSheetRole: "asset",
		TrackingMode: "balance", DefaultCurrency: "USD", InitialAmount: "0",
		OwnerIDs: []domain.MemberID{members[0].ID}, IncludeInNetWorth: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	runtime := NewMCPRuntime(service, db, filepath.Join(dir, "settings.json"))
	t.Cleanup(runtime.Close)
	overview := newOverviewPage(ctx, service, clock, func() {})
	ledger := newLedgerHistory(ctx, service, clock, func() {})
	t.Cleanup(func() { overview.workers.Wait(); ledger.model.Wait(); ledger.reads.workers.Wait() })
	h := newShellHarnessWithPages(t, ledgerPages{overview: overview, history: ledger, version: service.MobileDataVersion})
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	wake := make(chan struct{}, 1)
	t.Cleanup(attachExternalIntegrations(h.shell, Integrations{MCP: runtime}, func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}))
	if _, err := runtime.server.Enable(mcpserver.ReadWrite); err != nil {
		t.Fatal(err)
	}
	connection, err := runtime.server.Connection()
	if err != nil {
		t.Fatal(err)
	}
	client := gioMCPClient(t, connection)
	settle := func() {
		for range 3 {
			h.frame()
			overview.workers.Wait()
			ledger.model.Wait()
			ledger.reads.workers.Wait()
		}
		h.frame()
	}
	settle()
	if overview.current == nil || overview.current.value.NetWorth.String() != "0" {
		t.Fatal("initial Overview did not read zero cash")
	}
	before, err := service.ListActivities(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"commands": []any{map[string]any{
		"kind": "money_added", "accountId": record.Account.ID.String(), "amount": "12.3456",
		"currency": "USD", "reason": "income", "effectiveAt": clock().Format(time.RFC3339),
		"note": "Synthetic MCP receipt",
	}}}
	preview := func() string {
		t.Helper()
		answer, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "preview_batch", Arguments: input})
		if err != nil || answer == nil || answer.IsError {
			t.Fatal("synthetic preview failed", err)
		}
		raw, err := jsoncodec.Marshal(answer.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			Data struct {
				PlanID string `json:"planId"`
			} `json:"data"`
		}
		if err := jsoncodec.Unmarshal(raw, &response); err != nil || response.Data.PlanID == "" {
			t.Fatal("preview did not return a plan", err)
		}
		return response.Data.PlanID
	}
	_ = preview() // abandoning a preview writes no ledger activity
	afterPreview, err := service.ListActivities(ctx, 100)
	if err != nil || len(afterPreview) != len(before) || runtime.events.data.Load() != 0 {
		t.Fatal("abandoned preview changed the ledger or refresh generation")
	}
	h.click("Ledger activity", false)
	settle()
	args := map[string]any{"operationId": uuid.NewString(), "input": map[string]string{"planId": preview()}}
	gioMCPCall(t, client, "commit_plan", args)
	select {
	case <-wake:
	default:
		t.Fatal("the MCP commit did not request a frame on the open ledger")
	}
	gioMCPCall(t, client, "commit_plan", args)
	settle()
	rows := ledger.model.Rows()
	if len(rows) != len(before)+1 || runtime.events.data.Load() != 1 {
		t.Fatalf("external receipt or exact retry count differs: activities=%d, events=%d", len(rows), runtime.events.data.Load())
	}
	if rows[0].Note == nil || *rows[0].Note != "Synthetic MCP receipt" {
		t.Fatal("Ledger did not show the intended external activity")
	}
	h.click("Overview", false)
	settle()
	if overview.current == nil || overview.current.value.NetWorth.String() != "12.3456" {
		t.Fatal("external posting did not refresh Overview")
	}
}

type delayedMCPReveal struct {
	mcpManagement
	started, finish chan struct{}
}

func (d delayedMCPReveal) Status() mcpserver.Status {
	return mcpserver.Status{Running: true, Mode: mcpserver.ReadOnly, Endpoint: "http://127.0.0.1:12345/mcp", InstanceID: "synthetic"}
}

func (d delayedMCPReveal) Connection() (mcpserver.Connection, error) {
	close(d.started)
	<-d.finish
	return mcpserver.Connection{JSON: "synthetic secret"}, nil
}

func TestGioMCPDelayedRevealRetired(t *testing.T) {
	h, p := generalSettingsHarness(t)
	server := mcpserver.New(nil, t.TempDir(), nil)
	t.Cleanup(server.Close)
	// Simulate an in-flight reveal across the leave hook rather than
	// injecting a live credential or allowing the UI to bypass its busy lock.
	fallback := delayedMCPReveal{mcpManagement: server, started: make(chan struct{}), finish: make(chan struct{})}
	p.mcp.server = fallback
	p.mcp.loaded, p.mcp.status = true, fallback.Status()
	p.mcp.begin(p.prefs, mcpReveal)
	<-fallback.started
	p.mcp.leave()
	close(fallback.finish)
	p.prefs.wait()
	p.mcp.update()
	if p.mcp.connection.Text() != "" {
		t.Fatal("retired reveal delivered plaintext after panel exit")
	}
	_ = h // preference harness owns worker cleanup
}
