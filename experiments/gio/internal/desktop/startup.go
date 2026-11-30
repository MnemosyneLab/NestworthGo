package desktop

import (
	"context"
	"fmt"
	"time"

	"gioui.org/app"
	"gioui.org/font"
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
	"github.com/waltwang/nestworth-go/internal/settings"
	recoveryapi "github.com/waltwang/nestworth-go/internal/wailsapi/recovery"
)

// ShowStartupBlocked uses the isolated presentation settings when this
// process owns the profile lock. The lock-less second process only uses
// system defaults and receives no data or recovery services.
func ShowStartupBlocked(reason i18n.MessageID, foundSchema, supportedSchema int, integrations Integrations) error {
	window := new(app.Window)
	height := 280
	if integrations.Recovery != nil {
		height = 440
	}
	window.Option(app.Title(pilot.DisplayName), app.Size(580, unit.Dp(height)), app.MinSize(430, 250))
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
	var closeButton, cloudButton widget.Clickable
	list := widget.List{List: layout.List{Axis: layout.Vertical}}
	firstFrame, cloudOpen := true, false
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
				return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return (ui.Column{Gap: ui.Space12, MinFill: 96}).Layout(gtx,
						ui.Fill(func(gtx layout.Context) layout.Dimensions {
							return view.List(&list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
								l := view.Language
								rows := []ui.ColumnChild{
									ui.Rigid(func(gtx layout.Context) layout.Dimensions {
										return view.Label(gtx, l.Text(i18n.StartupBlocked), 24, font.Bold, colors.Ink)
									}),
									ui.Rigid(view.Message(l.Text(reason), colors.SecondaryInk)),
								}
								if supportedSchema > 0 && (reason == i18n.StartupUpgradeRequired || reason == i18n.StartupNewerDatabase) {
									rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.BackupStartupSchema), foundSchema, supportedSchema), colors.SecondaryInk)))
								}
								if storage.available() {
									rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
										if cloud.controlsBusy() {
											gtx = gtx.Disabled()
										}
										return storage.restoreTrigger(gtx, view, restoreBlocked)
									}))
									if integrations.Cloud != nil {
										rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
											if storage.busy() || cloud.busy() {
												gtx = gtx.Disabled()
											}
											if cloudButton.Clicked(gtx) {
												cloudOpen = !cloudOpen
												if !cloudOpen {
													cloud.leave()
												}
											}
											return view.Button(&cloudButton, l.Text(i18n.CloudRecovery))(gtx)
										}))
										if cloudOpen {
											rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
												if storage.busy() {
													gtx = gtx.Disabled()
												}
												return cloud.card(gtx, view, state)
											}))
										}
									}
								}
								return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
							})
						}),
						ui.Rigid(func(gtx layout.Context) layout.Dimensions {
							if storage.busy() || cloud.busy() {
								gtx = gtx.Disabled()
							}
							return view.PrimaryButton(&closeButton, view.Language.Text(i18n.StartupQuit))(gtx)
						}))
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
