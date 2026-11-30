package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/preferences"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/settings"
	recoveryapi "github.com/waltwang/nestworth-go/internal/wailsapi/recovery"
)

// ShowStartupBlocked uses the isolated presentation settings when this
// process owns the profile lock. The lock-less second process only uses
// system defaults and receives no data or recovery services.
func ShowStartupBlocked(reason i18n.MessageID, foundSchema, supportedSchema int, integrations Integrations) error {
	window := new(app.Window)
	height := 440
	if integrations.Recovery != nil {
		height = 640
	}
	window.Option(app.Title(pilot.DisplayName), app.Size(760, unit.Dp(height)), app.MinSize(430, 320))
	ctx, cancel := context.WithCancel(context.Background())
	cancelUI := func() {
		cancel()
		if integrations.Cloud != nil {
			integrations.Cloud.CancelCleanup()
		}
	}
	state := blockedPreferenceState(ctx, integrations.Store, window.Invalidate)
	prefs := state.appearance()
	colors := prefs.colors()
	theme := ui.NewTheme()
	theme.Palette = material.Palette{Bg: colors.PageBackground, Fg: colors.Ink, ContrastBg: colors.Accent, ContrastFg: colors.OnAccent}
	view := ui.View{Language: prefs.language, Colors: colors, Theme: theme,
		DateFormat: state.saved.DateFormat, TimeFormat: state.saved.TimeFormat,
		DecimalSeparator: state.saved.DecimalSeparator, GroupingSeparator: state.saved.GroupingSeparator,
		WeekStart: state.saved.WeekStart, TimeLocation: state.displayLocation()}
	storage := newSettingsBackup(nil, integrations.Recovery, integrations.Store, window.Invalidate, nil, nil)
	cloud := settingsCloud{service: integrations.Cloud}
	cloud.openRestore = func(preview recoveryapi.RestorePreviewDTO) {
		storage.showPreview(preview, restoreCloudBlocked)
		storage.externalRestoreFocus = cloud.restoreFocus
	}
	storage.onCloudError = func(problem i18n.MessageID) { cloud.problem = problem }
	if integrations.Recovery != nil {
		integrations.Recovery.SetBeforeRestore(func(ctx context.Context) error {
			cancelUI()
			state.wait()
			if integrations.BeforeRestore != nil {
				return integrations.BeforeRestore(ctx)
			}
			return nil
		})
	}
	defer func() {
		storage.wait()
		cancelUI()
		state.wait()
	}()
	menu := newNativeMenu(window)
	defer menu.Close()
	storage.quit = func() { menu.RequestClose(window) }
	ax := accessibility.New(window)
	defer ax.Close()
	var ops op.Ops
	var closeButton, cloudButton, diagnosisButton widget.Clickable
	list := widget.List{List: layout.List{Axis: layout.Vertical}}
	firstFrame, cloudOpen, diagnosisOpen := true, false, false
	events := newWindowEvents(window.Event, menu.Closed())
	for {
		next, open := events.Next()
		if !open {
			return nil
		}
		switch event := next.(type) {
		case app.DestroyEvent:
			return event.Err
		case app.ViewEvent:
			menu.View(event)
			ax.View(event)
		case app.FrameEvent:
			gtx := ax.Begin(app.NewContext(&ops, event))
			gtx.Locale.Language = string(view.Language)
			menu.Language(view.Language)
			storage.update()
			paint.Fill(gtx.Ops, colors.PageBackground)
			if storage.committing() {
				storage.layoutReview(gtx, view)
				storage.completeFrame(func() { event.Frame(gtx.Ops) }, func() { ax.Publish(gtx) }, nil)
				continue
			}
			cloud.update()
			windowContext := gtx
			if storage.preview != nil || cloud.reviewOpen() {
				gtx = gtx.Disabled()
			}
			if !storage.busy() && !cloud.busy() && closeButton.Clicked(gtx) {
				storage.requestQuit()
			}
			if firstFrame {
				gtx.Execute(key.FocusCmd{Tag: &closeButton})
				firstFrame = false
			}
			layoutContent := func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(24).Layout(gtx, func(g layout.Context) layout.Dimensions {
					return layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
						g = ui.LimitWidth(g, 520)
						g.Constraints.Min.Y = 0
						// The review card scrolls when details or cloud recovery
						// exceed the visible window. All recovery services keep
						// their existing instance-lock/verification/quit semantics.
						return view.List(&list).Layout(g, 1, func(g layout.Context, _ int) layout.Dimensions {
							l := view.Language
							title, guidance := startupBlockedCopy(reason)
							return view.Card(g, func(g layout.Context) layout.Dimensions {
								return layout.UniformInset(20).Layout(g, func(g layout.Context) layout.Dimensions {
									rows := []layout.FlexChild{
										layout.Rigid(view.Body(ui.TextHeading, l.Text(title), colors.Ink)),
										layout.Rigid(view.Message(l.Text(reason), colors.SecondaryInk)),
										layout.Rigid(view.Message(l.Text(guidance), colors.SecondaryInk)),
									}
									if supportedSchema > 0 && (reason == i18n.StartupUpgradeRequired || reason == i18n.StartupNewerDatabase) {
										var accepted []string
										for version := 1; version < supportedSchema; version++ {
											if sqlite.SupportsSchemaVersion(version) {
												accepted = append(accepted, fmt.Sprint(version))
											}
										}
										schema := fmt.Sprintf(l.Text(i18n.StartupSchemaSupported), foundSchema, strings.Join(accepted, ", "), supportedSchema)
										rows = append(rows, layout.Rigid(view.Message(schema, colors.SecondaryInk)))
									}
									rows = append(rows, layout.Rigid(func(g layout.Context) layout.Dimensions {
										return view.Surface(g, ui.SurfaceSpec{Fill: ui.Mix(colors.Surface, colors.Warning, .12), Border: ui.Mix(colors.Divider, colors.Warning, .45)}, func(g layout.Context) layout.Dimensions {
											return layout.UniformInset(10).Layout(g, view.Message(l.Text(i18n.StartupWritesBlocked), colors.Ink))
										})
									}), layout.Rigid(func(g layout.Context) layout.Dimensions {
										if storage.busy() || cloud.controlsBusy() {
											g = g.Disabled()
										}
										return layout.Flex{Alignment: layout.Start, Gap: g.Dp(8)}.Layout(g,
											layout.Rigid(view.ButtonOf(&closeButton, ui.ButtonSpec{Variant: ui.ButtonPrimary, Title: l.Text(i18n.StartupQuitReopen), Name: l.Text(i18n.StartupQuit)})),
											layout.Flexed(1, func(g layout.Context) layout.Dimensions {
												if !storage.available() {
													return layout.Dimensions{}
												}
												return storage.restoreTrigger(g, view, restoreBlocked)
											}))
									}), layout.Rigid(func(g layout.Context) layout.Dimensions {
										if diagnosisButton.Clicked(g) {
											diagnosisOpen = !diagnosisOpen
											g.Execute(op.InvalidateCmd{})
										}
										return view.ButtonOf(&diagnosisButton, ui.ButtonSpec{Title: l.Text(i18n.StartupDiagnosis), Variant: ui.ButtonGhost, Toggle: true, Selected: diagnosisOpen})(g)
									}))
									if diagnosisOpen {
										rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.StartupDiagnosisHelp), colors.SecondaryInk)), layout.Rigid(view.Message(startupDiagnosticCode(reason, l), colors.SecondaryInk)))
									}
									if storage.available() && integrations.Cloud != nil {
										rows = append(rows, layout.Rigid(func(g layout.Context) layout.Dimensions {
											if storage.busy() || cloud.busy() {
												g = g.Disabled()
											}
											if cloudButton.Clicked(g) {
												cloudOpen = !cloudOpen
												if !cloudOpen {
													cloud.leave()
												}
												g.Execute(op.InvalidateCmd{})
											}
											return view.ButtonOf(&cloudButton, ui.ButtonSpec{Title: l.Text(i18n.CloudRecovery), Variant: ui.ButtonOutline, Toggle: true, Selected: cloudOpen})(g)
										}))
										if cloudOpen {
											rows = append(rows, layout.Rigid(func(g layout.Context) layout.Dimensions {
												if storage.busy() {
													g = g.Disabled()
												}
												return cloud.card(g, view, state)
											}))
										}
									}
									return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(10)}.Layout(g, rows...)
								})
							})
						})
					})
				})
			}

			if storage.preview != nil {
				accessibility.Hidden(gtx, layoutContent)
				storage.layoutReview(windowContext, view)
			} else if cloud.reviewOpen() {
				accessibility.Hidden(gtx, layoutContent)
				cloud.layoutReview(windowContext, view, state)
			} else {
				layoutContent(gtx)
			}
			storage.completeFrame(func() { event.Frame(gtx.Ops) }, func() { ax.Publish(windowContext) }, nil)
		}
	}
}

func blockedPreferenceState(ctx context.Context, store *settings.Store, invalidate func()) *preferenceState {
	state := &preferenceState{ctx: ctx, invalidate: invalidate, saved: preferences.Default(), ready: true,
		systemLanguage: preferences.SystemLanguage(), systemDark: preferences.SystemDark(), systemTimezone: preferences.SystemTimezone()}
	if store != nil {
		// Construct a wholly unattached store inside ReadPresentation; never
		// accidentally reload a partially attached/closed database.
		state.saved = preferences.ReadPresentation(store.Path)
	}
	state.systemLocation, _ = time.LoadLocation(state.systemTimezone)
	state.savedLocation, _ = time.LoadLocation(state.saved.Timezone)
	return state
}

func startupBlockedCopy(reason i18n.MessageID) (i18n.MessageID, i18n.MessageID) {
	switch reason {
	case i18n.StartupUpgradeRequired:
		return i18n.StartupUpgradeTitle, i18n.StartupUpgradeGuidance
	case i18n.StartupNewerDatabase:
		return i18n.StartupNewerTitle, i18n.StartupNewerGuidance
	case i18n.StartupIntegrityFailed:
		return i18n.StartupIntegrityTitle, i18n.StartupIntegrityGuidance
	case i18n.StartupInUse:
		return i18n.StartupInUseTitle, i18n.StartupInUseGuidance
	case i18n.StartupRecoveryPending:
		return i18n.StartupRecoveryTitle, i18n.StartupRecoveryGuidance
	default:
		return i18n.StartupUnavailableTitle, i18n.StartupUnavailableGuidance
	}
}

func startupDiagnosticCode(reason i18n.MessageID, l i18n.Language) string {
	switch reason {
	case i18n.StartupUpgradeRequired:
		return string(domain.ErrDatabaseUpgradeRequired)
	case i18n.StartupNewerDatabase:
		return string(domain.ErrDatabaseFromNewerVersion)
	case i18n.StartupIntegrityFailed:
		return string(domain.ErrDatabaseIntegrityFailed)
	case i18n.StartupInUse:
		return l.Text(i18n.StartupInUse)
	case i18n.StartupRecoveryPending:
		return l.Text(i18n.StartupRecoveryPending)
	default:
		return string(domain.ErrDatabaseUnavailable)
	}
}
