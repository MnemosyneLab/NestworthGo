package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gioui.org/app"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/desktop"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/preferences"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/assistantdesktop"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/appports"
	"github.com/waltwang/nestworth-go/internal/infrastructure/backup"
	"github.com/waltwang/nestworth-go/internal/infrastructure/continuousbackup"
	"github.com/waltwang/nestworth-go/internal/infrastructure/marketdata"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
	wailsbackup "github.com/waltwang/nestworth-go/internal/wailsapi/continuousbackup"
)

func main() {
	desktop.PrepareNativeApplication()
	go func() {
		if started, err := run(time.Now); err != nil {
			fmt.Fprintln(os.Stderr, pilot.DisplayName+":", err)
			if !started {
				if err := desktop.ShowStartupBlocked(startupMessage(err), 0, 0, desktop.Integrations{}); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			}
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func startupMessage(err error) i18n.MessageID {
	switch {
	case errors.Is(err, backup.ErrAlreadyRunning):
		return i18n.StartupInUse
	case errors.Is(err, pilot.ErrStartupRecovery):
		return i18n.StartupRecoveryPending
	}
	var bootstrap *sqlite.BootstrapError
	if errors.As(err, &bootstrap) {
		switch bootstrap.SafeError().Code {
		case domain.ErrDatabaseUpgradeRequired:
			return i18n.StartupUpgradeRequired
		case domain.ErrDatabaseFromNewerVersion:
			return i18n.StartupNewerDatabase
		case domain.ErrDatabaseIntegrityFailed:
			return i18n.StartupIntegrityFailed
		}
	}
	return i18n.StartupUnavailable
}

func run(clock func() time.Time) (started bool, result error) {
	paths, err := pilot.PathsFromEnv()
	if err != nil {
		return false, err
	}
	wordmark, err := loadBrandImage("wordmark.png")
	if err != nil {
		return false, err
	}
	mark, err := loadBrandImage("mark.png")
	if err != nil {
		return false, err
	}
	ctx := context.Background()
	session, blocked, fatal := pilot.OpenStartup(ctx, paths)
	if fatal != nil {
		return false, fatal
	}
	defer func() { result = errors.Join(result, session.Close()) }()
	var service *application.Service
	var prefs *preferences.Service
	if blocked == nil {
		repo := sqlite.NewRepository(session.DB).WithDefaultReviewOptimizations()
		service = application.NewService(repo)
		appports.Wire(service)
		appports.AttachSQLiteHistory(service, repo)
		service.SetLiveDatabasePath(session.DB.Path)
		service.SetClock(clock)
		prefs, blocked = preferences.Open(paths.SettingsPath(), session.DB, service)
		if blocked == nil {
			previousLogger := slog.Default()
			profileLog, logErr := prefs.OpenLog()
			if logErr != nil {
				slog.Warn("could not configure Gio application file logging")
			}
			if profileLog != nil {
				defer func() {
					slog.SetDefault(previousLogger)
					result = errors.Join(result, profileLog.Close())
				}()
				slog.SetDefault(profileLog.Logger())
			}
			service.SetMarketDataRegistry(application.NewMarketDataRegistryWithDefault(application.FrankfurterProviderKey,
				marketdata.NewFrankfurterProvider(nil), marketdata.NewYahooChartProvider(), marketdata.NewCoinGeckoProvider(prefs.CoinGeckoKey, nil),
			))
			blocked = prefs.ConfigureValuation()
			if blocked == nil {
				_, blocked = service.Bootstrap(ctx)
			}
		}
	}
	if blocked != nil {
		// Recovery writes only through the retained instance lock; no partial
		// database connection or business services remain active.
		if err := session.DropDatabase(); err != nil {
			return true, errors.Join(blocked, err)
		}
		service, prefs = nil, nil
	}
	integrations := desktop.Integrations{
		Recovery: application.NewRecovery(paths.DatabasePath(), backup.NewRuntime(), service),
		Store:    settings.NewStore(paths.SettingsPath()),
	}
	if prefs != nil {
		integrations.Store = prefs.Store()
	}
	integrations.Recovery.SetClock(clock)
	// Continuous backup uses the same verified ledger manager as Wails. In a
	// blocked startup the manager has no live database and offers recovery only.
	cloud, cloudErr := continuousbackup.New(paths.DatabasePath(), session.DB)
	if cloudErr != nil {
		slog.Warn("continuous backup configuration is unavailable")
	}
	if cloud != nil {
		if err := cloud.Start(ctx); err != nil {
			slog.Warn("continuous backup did not start")
		}
	}
	integrations.Cloud = wailsbackup.NewService(cloud, service, integrations.Recovery, nil)
	if service != nil {
		integrations.MCP = desktop.NewMCPRuntime(service, session.DB, paths.SettingsPath())
		integrations.Mobile, err = pilot.NewMobileAccess(service, paths.SettingsPath())
		if err != nil {
			slog.Warn("mobile assets or access settings unavailable")
		}
		integrations.Assistant, err = assistantdesktop.Open(service, paths.DatabasePath(), paths.SettingsPath(), session.DB,
			assistantdesktop.WorkspaceChanges{Data: integrations.MCP.NotifyWorkspaceChanged, Reconciliation: integrations.MCP.NotifyReconciliationChanged})
		if err != nil {
			slog.Info("assistant runtime unavailable; activation remains closed")
		}
	}
	integrations.BeforeRestore = func(ctx context.Context) error {
		if integrations.Assistant != nil {
			if err := integrations.Assistant.FenceForRestore(); err != nil {
				return err
			}
		}
		if integrations.Mobile != nil {
			if err := integrations.Mobile.RevokeForRestore(); err != nil {
				return err
			}
			if service != nil {
				service.CancelMobileMarketAndWait()
			}
		}
		if cloud != nil {
			if err := cloud.PauseForRestore(ctx); err != nil {
				return err
			}
		}
		// MCP revocation fences new calls but does not drain them while
		// Recovery holds the exclusive application write permit.
		if integrations.MCP != nil {
			return integrations.MCP.RevokeForRestore(ctx)
		}
		return nil
	}
	defer func() {
		// Match Wails shutdown ordering: stop external writers, permanently
		// fence and drain business writes, then stop replication before the
		// database descriptor and lock are released by Session.Close.
		if integrations.Assistant != nil {
			result = errors.Join(result, integrations.Assistant.Close())
		}
		if integrations.Mobile != nil {
			result = errors.Join(result, integrations.Mobile.Close())
		}
		if service != nil {
			service.QuiesceWritesForShutdown()
			service.CancelMobileMarketAndWait()
		}
		if integrations.MCP != nil {
			integrations.MCP.Close()
		}
		// A previously admitted MCP repair request can start its independent
		// provider job while the listener is being drained. Join provider
		// workers after all access transports are closed, not just before.
		if service != nil {
			service.CancelMarketDataSyncAndWait()
		}
		integrations.Recovery.Shutdown()
		if cloud != nil {
			flush, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := cloud.Close(flush); err != nil {
				slog.Warn("continuous backup shutdown was incomplete")
			}
		}
	}()
	if blocked != nil {
		integrations.Recovery.SetBeforeRestore(integrations.BeforeRestore)
		var found, supported int
		var schema *sqlite.BootstrapError
		if errors.As(blocked, &schema) {
			found, supported = schema.Found, schema.Supported
		}
		return true, desktop.ShowStartupBlocked(startupMessage(blocked), found, supported, integrations)
	}
	slog.Info("Gio application starting")
	return true, desktop.Run(ctx, service, prefs, session.CashReceipts, clock, wordmark, mark, integrations)
}

func loadBrandImage(name string) (image.Image, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(filepath.Dir(executable), "..", "Resources", name)
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open bundled image %q: %w", name, err)
	}
	defer file.Close()
	return png.Decode(file)
}
