package desktop

import (
	"context"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/assistant"
)

// These controls own only typed drafts and public status. The installed
// assistant runtime remains the sole authority for credential storage,
// model configuration, revision fences, activation and usage accounting.
type settingsAI struct {
	runtime *assistant.Runtime

	status  *assistant.Snapshot
	request <-chan historyResult[assistant.Snapshot]
	writing bool
	problem i18n.MessageID

	input                 ui.TextField
	replace, remove, show widget.Clickable
	cancel, save, retry   widget.Clickable
	editing, visible      bool
	focusSecret           bool
	focusConfigured       bool
	models                map[string]*widget.Bool
	modelIDs              []string
	selectionOrder        []string
	enabled               widget.Bool
	custom                ui.TextField
	addModel, configSave  widget.Clickable
	disable               widget.Clickable
	usage                 settingsAIUsage
}

func (a *settingsAI) busy() bool { return a.writing }
func (a *settingsAI) clearSecret() {
	a.input.Editor.SetText("")
	a.input.Editor.Mask = '•'
	a.editing, a.visible, a.focusSecret = false, false, false
}
func (a *settingsAI) leave() {
	a.clearSecret()
	a.custom.Editor.SetText("")
	a.usage.leave()
	a.focusConfigured = false
	// A user navigation is gated while a credential or configuration write
	// is outstanding. Background status reads have no side effects.
	if !a.writing {
		a.request = nil
		a.status = nil
		a.problem = i18n.NoMessage
	}
}

func (a *settingsAI) read(prefs *preferenceState) {
	if a.runtime == nil || a.request != nil || prefs.ctx.Err() != nil {
		return
	}
	runtime := a.runtime
	a.request = runHistoryRead(&prefs.workers, prefs.invalidate, func() (assistant.Snapshot, error) {
		return runtime.Snapshot(), nil
	})
}

func (a *settingsAI) write(prefs *preferenceState, problem i18n.MessageID, action func(context.Context, *assistant.Runtime) error) bool {
	if !a.available() || a.request != nil || prefs.ctx.Err() != nil {
		return false
	}
	a.writing = true
	a.problem = problem
	runtime := a.runtime
	a.request = runHistoryRead(&prefs.workers, prefs.invalidate, func() (assistant.Snapshot, error) {
		err := action(prefs.ctx, runtime)
		// On either success or failure return the authoritative public state,
		// not the submitted draft. A failing store may revoke activation.
		return runtime.Snapshot(), err
	})
	return true
}

func (a *settingsAI) update() {
	select {
	case response := <-a.request:
		changed := a.status == nil || a.status.Epoch != response.value.Epoch || a.status.Revision != response.value.Revision
		a.request, a.writing = nil, false
		if response.err == nil {
			a.problem = i18n.NoMessage
		}
		a.status = &response.value
		if changed {
			a.configureDraft(response.value)
		}
		if a.focusSecret && a.configured() {
			a.focusSecret, a.focusConfigured = false, true
		}
	default:
	}
	a.usage.update()
}

func (a *settingsAI) available() bool {
	return a.runtime != nil && a.status != nil && a.status.Epoch != "" &&
		(a.status.Credentials == "missing" || a.status.Credentials == "present")
}

func (a *settingsAI) configured() bool {
	return a.status != nil && a.status.Credentials == "present"
}

func (a *settingsAI) configureDraft(status assistant.Snapshot) {
	a.modelIDs = nil
	a.models = make(map[string]*widget.Bool)
	selected := status.Config.Models()
	a.selectionOrder = slices.Clone(selected)
	for _, option := range status.ModelCatalog {
		a.modelIDs = append(a.modelIDs, option.ID)
		a.models[option.ID] = &widget.Bool{Value: slices.Contains(selected, option.ID)}
	}
	for _, id := range selected {
		if a.models[id] == nil {
			a.modelIDs = append(a.modelIDs, id)
			a.models[id] = &widget.Bool{Value: true}
		}
	}
	a.enabled = widget.Bool{Value: status.Config.Enabled}
	a.custom = ui.NewTextField(true)
}

func (a *settingsAI) selectedModels() []string {
	return slices.Clone(a.selectionOrder)
}

func (a *settingsAI) configDraft() assistant.ModelConfig {
	cfg := a.status.Config
	cfg.Enabled = a.enabled.Value
	cfg.ReasoningEffort = "" // model settings, like Wails, leave per-chat selection separate
	cfg.EnabledModels = a.selectedModels()
	if !slices.Contains(cfg.EnabledModels, cfg.Model) && len(cfg.EnabledModels) != 0 {
		cfg.Model = cfg.EnabledModels[0]
	}
	return cfg
}

// Use the shared config validator for manual IDs, instead of maintaining a
// second regexp or a second model catalogue in the desktop.
func (a *settingsAI) canAddModel(id string) bool {
	if id == "unconfigured" || slices.Contains(a.selectedModels(), id) || len(a.selectedModels()) >= 32 {
		return false
	}
	cfg := a.status.Config
	cfg.Model, cfg.EnabledModels, cfg.Enabled, cfg.ReasoningEffort = id, nil, false, ""
	return cfg.Valid()
}

func (a *settingsAI) submitSecret(prefs *preferenceState, remove bool) {
	if a.writing || !a.available() || a.request != nil {
		return
	}
	epoch := a.status.Epoch
	value := []byte(a.input.Text())
	if !remove && strings.TrimSpace(string(value)) == "" {
		clear(value)
		return
	}
	// Never cache, return, or render the submitted plaintext again, even
	// after failed validation. The user may enter a new value and retry.
	a.clearSecret()
	a.focusSecret = true
	if !a.write(prefs, i18n.AISettingsKeyError, func(ctx context.Context, runtime *assistant.Runtime) error {
		defer clear(value)
		if remove {
			return runtime.DeleteCredential(ctx, epoch)
		}
		return runtime.SetCredential(ctx, epoch, value)
	}) {
		clear(value)
	}
}

func (a *settingsAI) submitConfig(prefs *preferenceState, disable bool) {
	if a.writing || !a.available() || a.request != nil {
		return
	}
	epoch, revision := a.status.Epoch, a.status.Revision
	cfg := a.configDraft()
	if disable {
		cfg = a.status.Config
		cfg.Enabled = false
	} else if len(cfg.EnabledModels) == 0 || !cfg.Valid() || (cfg.Enabled && !a.configured()) {
		return
	}
	a.write(prefs, i18n.AISettingsConfigError, func(ctx context.Context, runtime *assistant.Runtime) error {
		return runtime.Configure(ctx, epoch, revision, cfg)
	})
}

func (a *settingsAI) card(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	a.readIfNeeded(prefs)
	return settingsParityCard(gtx, view, l.Text(i18n.AISettingsCredentialsTitle), func(gtx layout.Context, view ui.View) layout.Dimensions {
		return settingsStack(gtx, view,
			func(gtx layout.Context, view ui.View) layout.Dimensions { return a.credentialForm(gtx, view, prefs) },
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				if a.status == nil || a.status.Epoch == "" {
					return layout.Dimensions{}
				}
				return a.modelForm(gtx, view, prefs)
			},
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				if a.status == nil || a.status.Epoch == "" || a.runtime == nil {
					return layout.Dimensions{}
				}
				return a.usage.layout(gtx, view, prefs, a.runtime, a.status.Epoch)
			})
	})
}

func (a *settingsAI) readIfNeeded(prefs *preferenceState) {
	if a.status == nil && a.request == nil {
		a.read(prefs)
	}
}

func (a *settingsAI) credentialForm(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	loading := a.status == nil && a.request != nil
	unavailable := !a.available()
	blocked := unavailable || a.request != nil || prefs.busy || !gtx.Enabled()
	rows := []layout.FlexChild{
		layout.Rigid(view.Message(l.Text(i18n.AISettingsCredentialsHelp), view.Colors.SecondaryInk)),
		layout.Rigid(view.Message(l.Text(i18n.AISettingsCredentialsBackup), view.Colors.SecondaryInk)),
	}
	if loading {
		rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.SettingsLoading), view.Colors.SecondaryInk)))
	} else if unavailable {
		rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.AISettingsKeyUnavailable), view.Colors.SecondaryInk)))
		if a.runtime != nil {
			if a.retry.Clicked(gtx) {
				a.read(prefs)
			}
			rows = append(rows, layout.Rigid(view.Button(&a.retry, l.Text(i18n.SettingsLoadRetry))))
		}
	} else {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if blocked {
				gtx = gtx.Disabled()
			}
			return a.secretEditor(gtx, view, prefs)
		}))
		msg, ink := i18n.AISettingsKeyMissing, view.Colors.SecondaryInk
		if a.configured() {
			msg, ink = i18n.AISettingsKeyConfigured, view.Colors.Success
		}
		rows = append(rows, layout.Rigid(view.Message(l.Text(msg), ink)))
	}
	if a.writing {
		rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.SettingsPending), view.Colors.SecondaryInk)))
	} else if a.problem == i18n.AISettingsKeyError {
		rows = append(rows, layout.Rigid(view.Message(l.Text(a.problem), view.Colors.ErrorInk)))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx, rows...)
}

func (a *settingsAI) secretEditor(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	configured := a.configured()
	if !a.editing && configured {
		if a.replace.Clicked(gtx) {
			a.editing, a.focusSecret = true, true
			a.problem = i18n.NoMessage
			gtx.Execute(op.InvalidateCmd{})
		}
		if a.remove.Clicked(gtx) {
			a.submitSecret(prefs, true)
			gtx = gtx.Disabled()
		}
	}
	if configured && !a.editing {
		if a.focusConfigured && gtx.Enabled() {
			a.focusConfigured = false
			gtx.Execute(key.FocusCmd{Tag: &a.replace})
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx,
			layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.AISettingsKey), view.Colors.Ink)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return (ui.Wrap{Gap: ui.Space8, Middle: true}).Layout(gtx, 3, func(gtx layout.Context, i int) layout.Dimensions {
					switch i {
					case 0:
						return view.Body(ui.TextLabel, "••••••••", view.Colors.SecondaryInk)(gtx)
					case 1:
						return view.Button(&a.replace, l.Text(i18n.SettingsSecretReplace))(gtx)
					default:
						return view.Button(&a.remove, l.Text(i18n.AISettingsKeyRemove))(gtx)
					}
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return view.ButtonOf(&a.save, ui.ButtonSpec{Variant: ui.ButtonPrimary, Fill: true, Title: l.Text(i18n.AISettingsKeySave)})(ui.LimitWidth(gtx.Disabled(), 520))
			}))
	}
	if a.cancel.Clicked(gtx) {
		a.clearSecret()
		a.focusConfigured = configured
		a.problem = i18n.NoMessage
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	if a.show.Clicked(gtx) {
		a.visible = !a.visible
	}
	a.input.Editor.SingleLine = true
	a.input.Editor.Mask = '•'
	visibility := i18n.SettingsSecretShow
	if a.visible {
		a.input.Editor.Mask = 0
		visibility = i18n.SettingsSecretHide
	}
	if a.focusSecret && gtx.Enabled() {
		a.focusSecret = false
		a.input.Focus(gtx)
	}
	if a.save.Clicked(gtx) {
		a.submitSecret(prefs, false)
		gtx = gtx.Disabled()
	}
	gtx = ui.LimitWidth(gtx, 600)
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx,
		layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.AISettingsKey), view.Colors.Ink)),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Start, Gap: g.Dp(8)}.Layout(g,
				layout.Flexed(1, func(g layout.Context) layout.Dimensions {
					return a.input.Layout(g, view, ui.FieldOptions{AccessibleName: l.Text(i18n.AISettingsKey), MaxBytes: 4096, HideByteCount: true, Disabled: !g.Enabled()})
				}),
				layout.Rigid(view.ButtonOf(&a.show, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: l.Text(visibility), Toggle: true, Selected: a.visible})))
		}),
		layout.Rigid(func(g layout.Context) layout.Dimensions {
			buttons := []layout.FlexChild{layout.Flexed(1, func(g layout.Context) layout.Dimensions {
				if strings.TrimSpace(a.input.Text()) == "" || len(a.input.Text()) > 4096 {
					g = g.Disabled()
				}
				return view.ButtonOf(&a.save, ui.ButtonSpec{Variant: ui.ButtonPrimary, Fill: true, Title: l.Text(i18n.AISettingsKeySave)})(g)
			})}
			if configured {
				buttons = append(buttons, layout.Rigid(view.ButtonOf(&a.cancel, ui.ButtonSpec{Variant: ui.ButtonGhost, Title: l.Text(i18n.SettingsCancel)})))
			}
			return layout.Flex{Gap: g.Dp(8)}.Layout(g, buttons...)
		}))

}

func (a *settingsAI) modelForm(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	if !a.available() || a.request != nil || prefs.busy {
		gtx = gtx.Disabled()
	}
	known := len(a.status.ModelCatalog)
	// Consume model actions before measuring rows. Adding or removing a
	// custom model changes the following controls' screen positions; paint
	// the same state whose controls will receive the next input event.
	for _, id := range a.modelIDs {
		box := a.models[id]
		box.Update(gtx)
		// Native AXPress may have changed Value before this frame, so
		// compare against the ordered draft rather than only pointer events.
		if slices.Contains(a.selectionOrder, id) != box.Value {
			if box.Value {
				a.selectionOrder = append(a.selectionOrder, id)
			} else {
				a.selectionOrder = slices.DeleteFunc(a.selectionOrder, func(v string) bool { return v == id })
				if !slices.ContainsFunc(a.status.ModelCatalog, func(option assistant.ModelOption) bool { return option.ID == id }) {
					a.custom.Focus(gtx)
				}
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if a.configured() {
		a.enabled.Update(gtx)
	}
	id := a.custom.Text()
	if a.addModel.Clicked(gtx) && a.canAddModel(id) {
		if a.models[id] == nil {
			a.models[id] = &widget.Bool{}
			a.modelIDs = append(a.modelIDs, id)
		}
		a.models[id].Value = true
		a.selectionOrder = append(a.selectionOrder, id)
		a.custom.Editor.SetText("")
		a.custom.Focus(gtx)
		gtx.Execute(op.InvalidateCmd{})
	}
	rows := []func(layout.Context, ui.View) layout.Dimensions{
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsProvider), view.Colors.SecondaryInk)(gtx)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Body(ui.TextLabel, l.Text(i18n.AISettingsModelsEnabled), view.Colors.Ink)(gtx)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return a.modelGrid(gtx, view, a.modelIDs[:known])
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsCatalogHelp), view.Colors.SecondaryInk)(gtx)
		},
	}
	customs := slices.DeleteFunc(slices.Clone(a.modelIDs[known:]), func(id string) bool { return !a.models[id].Value })
	if len(customs) > 0 {
		rows = append(rows,
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return view.Body(ui.TextLabel, l.Text(i18n.AISettingsCustomSaved), view.Colors.Ink)(gtx)
			},
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return a.modelGrid(gtx, view, customs)
			})
	}
	rows = append(rows,
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.custom.Layout(ui.LimitWidth(gtx, 520), view, ui.FieldOptions{Label: i18n.AISettingsModel, MaxBytes: 96, HideByteCount: true, Disabled: !gtx.Enabled()})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !a.canAddModel(a.custom.Text()) {
						gtx = gtx.Disabled()
					}
					return view.Button(&a.addModel, l.Text(i18n.AISettingsModelAdd))(gtx)
				}),
			}
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx, children...)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsCustomHelp), view.Colors.SecondaryInk)(gtx)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			if !a.configured() {
				gtx = gtx.Disabled()
			}
			title := l.Text(i18n.AISettingsEnable)
			return accessibility.Checkbox(gtx, &a.enabled, title, view.Checkbox(&a.enabled, title))
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsConsent), view.Colors.SecondaryInk)(gtx)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsTitlePolicy), view.Colors.SecondaryInk)(gtx)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			cfg := a.configDraft()
			canSave := len(cfg.EnabledModels) > 0 && cfg.Valid() && (!cfg.Enabled || a.configured())
			if canSave && a.configSave.Clicked(gtx) {
				a.submitConfig(prefs, false)
				gtx = gtx.Disabled()
			}
			if a.status.Config.Enabled && a.disable.Clicked(gtx) {
				a.submitConfig(prefs, true)
				gtx = gtx.Disabled()
			}
			count := 1
			if a.status.Config.Enabled {
				count++
			}
			return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, count, func(gtx layout.Context, i int) layout.Dimensions {
				if i == 0 {
					if !canSave {
						gtx = gtx.Disabled()
					}
					return view.PrimaryButton(&a.configSave, l.Text(i18n.AISettingsConfigSave))(gtx)
				}
				return view.Button(&a.disable, l.Text(i18n.AISettingsDisable))(gtx)
			})
		})
	if !a.writing && a.problem == i18n.AISettingsConfigError {
		rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(a.problem), view.Colors.ErrorInk)(gtx)
		})
	}
	return settingsFlow(gtx, view, ui.Space8, rows...)
}

func (a *settingsAI) modelGrid(gtx layout.Context, view ui.View, ids []string) layout.Dimensions {
	gtx = ui.LimitWidth(gtx, 600)
	return (ui.Grid{MinColumn: 214, Gap: ui.Space4, MaxColumns: 2}).Layout(gtx, view, len(ids), func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
		id := ids[i]
		box := a.models[id]
		return accessibility.Checkbox(gtx, box, id, view.Checkbox(box, id))
	})
}
