// Package assistantdesktop owns the desktop host binding shared by Wails and Gio.
package assistantdesktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"time"

	nestworthapp "github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/builtinai"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aicredentials"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aistate"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aitranscription"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aiusage"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/providers/einoopenai"
)

// WorkspaceChanges relays already-authoritative committed changes to the host's
// page cache; it never grants financial or external MCP permissions.
type WorkspaceChanges struct{ Data, Reconciliation func() }

// Open derives all bindings and paths in the desktop host. No mobile principal or
// client-provided household/ledger/path/mode is accepted. Provider activation is
// disabled by default and requires explicit desktop configuration.
func Open(app *nestworthapp.Service, databasePath, settingsPath string, database *sqlite.DB, notifications ...WorkspaceChanges) (*assistant.Runtime, error) {
	if app == nil {
		return nil, assistant.ErrUnavailable
	}
	b, err := app.Bootstrap(context.Background())
	if err != nil || b.Household == nil {
		return nil, assistant.ErrUnavailable
	}
	path, err := filepath.EvalSymlinks(databasePath)
	if err != nil {
		return nil, assistant.ErrUnavailable
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, assistant.ErrUnavailable
	}
	sum := sha256.Sum256([]byte(path + "\x00" + b.Household.ID.String()))
	ledger := hex.EncodeToString(sum[:])
	directory := filepath.Join(filepath.Dir(settingsPath), "assistant-private", ledger)
	state, err := aistate.Open(directory, ledger)
	if err != nil {
		return nil, assistant.ErrStorage
	}
	usage, _ := aiusage.Open(directory) // Usage failure must not disable chat.
	var usageStore assistant.UsageStore
	if usage != nil {
		usageStore = usage
	}
	incarnation := app.MobileWorkspace()
	var listeners WorkspaceChanges
	if len(notifications) > 0 {
		listeners = notifications[0]
	}
	pool := builtinai.NewPoolWithChangeListeners(app, filepath.Join(directory, "capabilities"), listeners.Data, listeners.Reconciliation, sqlite.NewConfigurationRepository(database))
	factory := func(ctx context.Context, cfg assistant.ModelConfig, key []byte, conversationID string) (assistant.Engine, error) {
		session, err := pool.Get(ctx, conversationID)
		if err != nil {
			return nil, assistant.ErrUnavailable
		}
		engine, err := einoopenai.NewEngine(ctx, cfg, key, builtinai.New(session, assistant.SelectedPage(ctx), assistant.ModelNavigationEnabled(ctx)).WithPageReader(assistant.CurrentPageReader(ctx)).WithPageOperator(assistant.CurrentPageOperator(ctx)).WithFullAccess(assistant.CurrentFullHandler(ctx)), nil)
		if err != nil {
			return nil, assistant.ErrUnavailable
		}
		return engine, nil
	}
	r, err := assistant.NewRuntime(assistant.Options{Usage: usageStore, Reviews: pool, Capabilities: pool, Ledger: ledger, Store: state, Credentials: aicredentials.New(sqlite.NewConfigurationRepository(database)), Factory: factory, TitleGenerator: einoopenai.GenerateTitle,
		Transcriber: aitranscription.Transcribe,
		NavigationValidator: func(ctx context.Context, target assistant.ModelNavigationTarget) bool {
			if !target.Valid() || ctx.Err() != nil || app.MobileWorkspace() != incarnation {
				return false
			}
			if target.Kind == "return-trend" {
				origin, err := app.HistoryOrigin(ctx)
				if err != nil || !target.Trend.WithinHistory(origin, time.Now()) {
					return false
				}
			}
			if target.AccountID == "" {
				return true
			}
			accounts, err := app.ListAccounts(ctx, domain.AccountFilter{AccountIDs: []domain.AccountID{domain.AccountID(target.AccountID)}, IncludeArchived: target.Kind != "return-trend"})
			return err == nil && len(accounts) == 1 && accounts[0].Account.ID.String() == target.AccountID
		},
		Validate: func(ctx context.Context) bool { return ctx.Err() == nil && app.MobileWorkspace() == incarnation },
	})
	if err != nil {
		pool.Close()
		if usage != nil {
			_ = usage.Close()
		}
		_ = state.Close()
		return nil, err
	}
	return r, nil
}
