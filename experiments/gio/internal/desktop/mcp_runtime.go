package desktop

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/mcpserver"
)

// MCPRuntime owns the same loopback/authenticated MCP service that Wails
// hosts. It never opens another database or implements ledger tools.
type MCPRuntime struct {
	server *mcpserver.Service
	events externalWorkspaceEvents
}

// ExternalWorkspaceChanged can be called by an integration worker while the
// frame goroutine is busy. Only the frame goroutine consumes its revisions.
// The callback cannot wait for the frame: MCP can emit it under a write's
// operation lock.
type externalWorkspaceEvents struct {
	data, reconciliation atomic.Uint64
	mu                   sync.Mutex
	invalidate           func()
}

func (e *externalWorkspaceEvents) attach(invalidate func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.invalidate = invalidate
}

func (e *externalWorkspaceEvents) signal() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.invalidate != nil {
		e.invalidate()
	}
}

func (e *externalWorkspaceEvents) changed() {
	e.data.Add(1)
	e.signal()
}

func (e *externalWorkspaceEvents) reconciliationChanged() {
	e.reconciliation.Add(1)
	e.signal()
}

func NewMCPRuntime(service *application.Service, db *sqlite.DB, settingsPath string) *MCPRuntime {
	r := &MCPRuntime{}
	r.server = mcpserver.New(service, mcpserver.Directory(settingsPath, db.Path), r.events.changed,
		sqlite.NewConfigurationRepository(db))
	r.server.SetReconciliationChanged(r.events.reconciliationChanged)
	return r
}

func (r *MCPRuntime) attach(s *shell, invalidate func()) {
	r.events.attach(invalidate)
	s.externalMCP = &r.events
	s.settingsPage.mcp.server = r.server
}

func (r *MCPRuntime) Resume() error {
	if r == nil {
		return nil
	}
	return r.server.Resume()
}

// NotifyWorkspaceChanged accepts a committed-write notification from another
// local integration (built-in assistant or an asynchronous shared repair).
// It is only a presentation event; it does not grant or alter MCP access.
func (r *MCPRuntime) NotifyWorkspaceChanged() {
	if r != nil {
		r.events.changed()
	}
}

func (r *MCPRuntime) NotifyReconciliationChanged() {
	if r != nil {
		r.events.reconciliationChanged()
	}
}

// Close preserves the configured preference for a normal subsequent launch.
func (r *MCPRuntime) Close() {
	if r != nil {
		r.events.attach(nil)
		r.server.Close()
	}
}

// RevokeForRestore uses the generation fence rather than waiting on business
// operations: restore already owns the application's exclusive permit.
func (r *MCPRuntime) RevokeForRestore(ctx context.Context) error {
	if r == nil {
		return nil
	}
	return r.server.RevokeForRestore(ctx)
}

// attachExternalIntegrations runs after frame-owned pages have been created.
// Opening a saved listener is a best-effort operation; Status exposes the
// localized recovery reason and the UI can retry Enable. This is the same
// behavior as Wails: a failed listener does not block the local ledger.
func attachExternalIntegrations(s *shell, integrations Integrations, invalidate func()) func() {
	if runtime := integrations.MCP; runtime != nil {
		runtime.attach(s, invalidate)
		if err := runtime.Resume(); err != nil {
			slog.Warn("agent runtime unavailable; review AI / MCP settings")
		}
	}
	var mobileEvents *externalWorkspaceEvents
	if mobile := integrations.Mobile; mobile != nil {
		mobileEvents = new(externalWorkspaceEvents)
		mobileEvents.attach(invalidate)
		s.externalMobile = mobileEvents
		mobile.SetDataChangedListener(mobileEvents.changed)
		if err := mobile.Resume(); err != nil {
			slog.Warn("mobile runtime unavailable; review mobile access settings")
		}
	}
	return func() {
		if runtime := integrations.MCP; runtime != nil {
			runtime.events.attach(nil)
		}
		if mobile := integrations.Mobile; mobile != nil {
			mobile.SetDataChangedListener(nil)
			mobileEvents.attach(nil)
		}
	}
}
