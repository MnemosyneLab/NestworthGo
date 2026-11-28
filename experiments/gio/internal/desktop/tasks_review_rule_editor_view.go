package desktop

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/preferences"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func (p *tasksPage) layoutReviewRuleEditor(gtx layout.Context, view ui.View, sheet *taskReviewManagementSheet) {
	p.pollReviewRuleEditor(sheet)
	d := sheet.editor
	if d == nil {
		return
	}
	commands := p.checks.(taskReviewRuleCommands)
	if d.archive {
		p.layoutReviewRuleArchive(gtx, view, sheet, commands)
		return
	}
	view.Overlay = &d.overlay
	d.overlay.BeginFrame(gtx)
	canDismiss := d.dismissalAllowed()
	if d.panel.dismissed(gtx, d.tags...) && canDismiss {
		p.leaveReviewRuleEditor(sheet, false)
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	d.tags = d.tags[:0]
	form := reviewRuleEditorForm{draft: d, view: view, instruments: sheet.current.instruments, archived: sheet.current.archivedInstruments}
	body := func(gtx layout.Context, view ui.View) layout.Dimensions {
		bounds := image.Rectangle{Min: view.Origin, Max: view.Origin.Add(gtx.Constraints.Max)}
		view = view.WithScrollAnchors(&d.panel.list)
		d.overlay.ScrollOutsidePanel(gtx, &d.panel.list, bounds)
		form.view = view
		rows := form.rows(p, commands)
		if d.request != nil || d.intent != nil || d.conflict {
			gtx = gtx.Disabled()
		}
		dims := view.List(&d.panel.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			origin := view.Origin
			return (ui.Column{Gap: ui.Space8}).Layout(gtx, reviewRuleColumnRows(rows, &origin)...)
		})
		d.overlay.OffsetScrollAnchor(&d.panel.list, bounds)
		return dims
	}
	d.panel.layoutPanel(gtx, view, view.Language.Text(d.title()), body, p.reviewRuleEditorFooter(view, sheet, commands), canDismiss)
	d.overlay.Layout(gtx, view)
}

func (p *tasksPage) layoutReviewRuleArchive(gtx layout.Context, view ui.View, sheet *taskReviewManagementSheet, commands taskReviewRuleCommands) {
	d, l := sheet.editor, view.Language
	title := l.Text(i18n.TasksReviewRuleArchive)
	options := ui.ConfirmationOptions{
		Title: title, Body: fmt.Sprintf(l.Text(i18n.TasksReviewRuleArchiveConfirm), d.original.Name),
		Cancel: l.Text(i18n.InstitutionsCancel), Confirm: title, Busy: d.request != nil,
	}
	if d.writeMessage != i18n.NoMessage {
		options.Problem = l.Text(d.writeMessage)
	}
	switch {
	case d.conflict:
		options.Confirm = l.Text(i18n.FieldDismiss)
	case d.intent != nil:
		options.Cancel = l.Text(i18n.FieldDismiss)
		options.Confirm = l.Text(i18n.HistoryRetry)
	}
	dismiss := func() {
		// Closing an unverified archive rereads the rule before another request
		// can be prepared. An archive against the old revision cannot be replayed.
		p.leaveReviewRuleEditor(sheet, false)
		gtx.Execute(op.InvalidateCmd{})
	}
	accessibility.Modal(gtx, &d.archiveDialog, title, func(gtx layout.Context) layout.Dimensions {
		d.archiveDialog.Layout(gtx, view, options, dismiss, func() {
			switch {
			case d.conflict:
				dismiss()
			case d.intent != nil:
				p.submitReviewRule(d)
			default:
				p.prepareReviewRuleArchive(d, commands)
			}
			gtx.Execute(op.InvalidateCmd{})
		})
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

type reviewRuleField func(layout.Context, image.Point) layout.Dimensions

func reviewRuleColumnRows(rows []reviewRuleField, origin *image.Point) []ui.ColumnChild {
	children := make([]ui.ColumnChild, 0, len(rows))
	for _, row := range rows {
		children = append(children, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return fieldPosition(gtx, origin, func(gtx layout.Context) layout.Dimensions { return row(gtx, *origin) })
		}))
	}
	return children
}

type reviewRuleEditorForm struct {
	draft       *taskReviewRuleDraft
	view        ui.View
	instruments map[domain.InstrumentID]string
	archived    map[domain.InstrumentID]bool
	fields      []reviewRuleField
}

func (f *reviewRuleEditorForm) append(widget layout.Widget) {
	f.fields = append(f.fields, func(gtx layout.Context, _ image.Point) layout.Dimensions { return widget(gtx) })
}

func (f *reviewRuleEditorForm) caption(text string) {
	f.append(f.view.Message(text, f.view.Colors.SecondaryInk))
}

func (f *reviewRuleEditorForm) heading(label i18n.MessageID) {
	f.append(f.view.Body(ui.TextLabel, f.view.Language.Text(label), f.view.Colors.Ink))
}

func (f *reviewRuleEditorForm) text(field *ui.TextField, label i18n.MessageID, unit string, affectsPreview bool) {
	f.append(func(gtx layout.Context) layout.Dimensions {
		d := f.draft
		d.tags = append(d.tags, &field.Editor)
		if field == &d.name && d.focus && gtx.Enabled() {
			field.Focus(gtx)
			d.focus = false
		}
		before := field.Text()
		options := ui.FieldOptions{Label: label, MaxBytes: 480}
		var dims layout.Dimensions
		if unit == "" {
			dims = field.Layout(gtx, f.view, options)
		} else {
			dims = field.LayoutCurrency(gtx, f.view, options, unit)
		}
		if field.Text() != before {
			d.writeMessage = i18n.NoMessage
			if affectsPreview {
				d.clearPreview()
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		return dims
	})
}

func (f *reviewRuleEditorForm) picker(picker *ui.Select, label i18n.MessageID, choices []ui.Choice, value string, searchable bool, change func(string)) {
	f.fields = append(f.fields, func(gtx layout.Context, origin image.Point) layout.Dimensions {
		f.draft.tags = append(f.draft.tags, &picker.Trigger)
		picker.Layout(gtx, f.view, ui.PickerField{Label: label, Origin: origin, Disabled: !gtx.Enabled()},
			ui.SelectOptions{Items: choices, Searchable: searchable}, value, func(selected string) {
				if selected != value {
					f.draft.writeMessage = i18n.NoMessage
					change(selected)
					gtx.Execute(op.InvalidateCmd{})
				}
			})
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(24+ui.ControlDefault))}
	})
}

func (f *reviewRuleEditorForm) button(button *widget.Clickable, label i18n.MessageID, enabled bool, action func()) {
	f.append(f.action(button, label, "", enabled, action))
}

func (f *reviewRuleEditorForm) action(button *widget.Clickable, label i18n.MessageID, subject string, enabled bool, action func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !enabled {
			gtx = gtx.Disabled()
		}
		f.draft.tags = append(f.draft.tags, button)
		f.view.Focus.Watch(gtx, button)
		if gtx.Enabled() && button.Clicked(gtx) {
			action()
			gtx.Execute(op.InvalidateCmd{})
		}
		title := f.view.Language.Text(label)
		name := title
		if subject != "" {
			name += " · " + subject
			title = subject + " ×"
		}
		return layout.W.Layout(gtx, f.view.ButtonOf(button, ui.ButtonSpec{Title: title, Name: name, Variant: ui.ButtonOutline, Size: ui.ButtonSmall}))
	}
}

func (f *reviewRuleEditorForm) option(id string, label i18n.MessageID) ui.Choice {
	return ui.Choice{ID: id, Label: f.view.Language.Text(label)}
}

func (f *reviewRuleEditorForm) instrumentChoices() []ui.Choice {
	choices := make([]ui.Choice, 0, len(f.instruments))
	for id, name := range f.instruments {
		if !f.archived[id] {
			choices = append(choices, ui.Choice{ID: id.String(), Label: name})
		}
	}
	slices.SortFunc(choices, func(a, b ui.Choice) int {
		if order := cmp.Compare(a.Label, b.Label); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return choices
}

func (f *reviewRuleEditorForm) zoneChoices() []ui.Choice {
	zones := preferences.Timezones()
	choices := make([]ui.Choice, 0, len(zones)+1)
	if zone := f.draft.timezone; zone != "" && !slices.Contains(zones, zone) {
		choices = append(choices, ui.Choice{ID: zone, Label: zone})
	}
	for _, zone := range zones {
		choices = append(choices, ui.Choice{ID: zone, Label: zone})
	}
	return choices
}

func (f *reviewRuleEditorForm) rows(p *tasksPage, commands taskReviewRuleCommands) []reviewRuleField {
	d, l := f.draft, f.view.Language
	f.text(&d.name, i18n.TasksReviewRuleName, "", false)
	f.append(func(gtx layout.Context) layout.Dimensions {
		label := l.Text(i18n.TasksReviewManageEnabled)
		d.tags = append(d.tags, &d.enabled)
		return accessibility.Checkbox(gtx, &d.enabled, label, f.view.Checkbox(&d.enabled, label))
	})
	f.picker(&d.priorityPicker, i18n.TasksReviewRulePriority, []ui.Choice{
		f.option(reviewRulePriorityHigh, i18n.TasksReviewPriorityHighest), f.option(reviewRulePriorityWarn, i18n.TasksReviewPriorityHigh), f.option(reviewRulePriorityNormal, i18n.TasksReviewPriorityNormal),
	}, d.severity, false, func(value string) { d.severity = value })
	f.picker(&d.targetPicker, i18n.TasksReviewRuleTarget, []ui.Choice{
		f.option(reviewRuleAllCurrent, i18n.TasksReviewManageAllCurrent), f.option(reviewRuleSelected, i18n.TasksReviewRuleSelected),
	}, d.targetKind, false, func(value string) { d.targetKind = value; d.clearPreview() })
	f.caption(l.Text(i18n.TasksReviewRuleTargetHelp))
	instruments := f.instrumentChoices()
	if d.targetKind == reviewRuleSelected {
		reviewRuleSetFields(f, &d.targetIDs, i18n.TasksReviewRuleAddInstrument, instruments, f.instruments)
	}
	f.heading(i18n.TasksReviewRuleConditions)
	f.caption(l.Text(i18n.TasksReviewRuleConditionHelp))
	f.group(d.predicate, instruments, 0)
	f.heading(i18n.TasksReviewRuleTrigger)
	f.picker(&d.policyPicker, i18n.TasksReviewRuleTrigger, []ui.Choice{
		f.option(reviewRuleSingle, i18n.TasksReviewManageSingle), f.option(reviewRuleStreak, i18n.TasksReviewRuleConsecutive), f.option(reviewRuleRolling, i18n.TasksReviewRuleRolling),
	}, d.policy, false, func(value string) { d.policy = value; d.clearPreview() })
	switch d.policy {
	case reviewRuleStreak:
		f.text(&d.count, i18n.TasksReviewRuleConsecutiveDays, "", true)
	case reviewRuleRolling:
		f.text(&d.window, i18n.TasksReviewRuleWindowDays, "", true)
		f.text(&d.hits, i18n.TasksReviewRuleMinHits, "", true)
	}
	f.picker(&d.zonePicker, i18n.TasksReviewRuleTimezone, f.zoneChoices(), d.timezone, true, func(value string) { d.timezone = value; d.clearPreview() })
	f.caption(fmt.Sprintf(l.Text(i18n.TasksReviewRuleDailyHelp), d.timezone))
	f.heading(i18n.TasksReviewRulePreview)
	if d.targetKind == reviewRuleSelected {
		instruments = slices.DeleteFunc(slices.Clone(instruments), func(choice ui.Choice) bool {
			return !slices.Contains(d.targetIDs.values, domain.InstrumentID(choice.ID))
		})
	}
	f.picker(&d.previewPicker, i18n.TasksReviewRulePreviewInstrument, instruments, d.previewInstrument.String(), true, func(value string) {
		d.previewInstrument = domain.InstrumentID(value)
		d.clearPreview()
	})
	activePreview := slices.ContainsFunc(instruments, func(choice ui.Choice) bool { return choice.ID == d.previewInstrument.String() })
	f.button(&d.previewButton, i18n.TasksReviewRulePreview, activePreview && d.previewEligible() && d.previewRequest == nil, func() {
		input, err := d.saveInput()
		if err != nil {
			d.writeMessage = reviewRuleEditorProblem(err)
			return
		}
		d.writeMessage = i18n.NoMessage
		p.startReviewRulePreview(d, commands, input.Spec)
	})
	if d.previewRequest != nil {
		f.caption(l.Text(i18n.TasksChecksLoading))
	} else if d.previewFailed {
		f.append(f.view.Message(l.Text(i18n.TasksReviewRulePreviewFailed), f.view.Colors.ErrorInk))
	} else if preview := d.previewResult; preview != nil {
		window := preview.Window
		f.caption(fmt.Sprintf(l.Text(i18n.TasksReviewRulePreviewResult), historyDay(f.view, window.WindowStart), historyDay(f.view, window.WindowEnd),
			window.HitCount, window.FalseCount, window.UnknownCount))
	}
	return f.fields
}

func (f *reviewRuleEditorForm) group(group *taskReviewPredicateDraft, instruments []ui.Choice, depth int) {
	if depth > 0 {
		start := len(f.fields)
		defer func() {
			for i, row := range f.fields[start:] {
				f.fields[start+i] = func(gtx layout.Context, origin image.Point) layout.Dimensions {
					origin.X += gtx.Dp(ui.Space12)
					return (layout.Inset{Left: ui.Space12}).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return row(gtx, origin) })
				}
			}
		}()
	}
	d := f.draft
	mode := reviewRuleAll
	if group.any {
		mode = reviewRuleAny
	}
	label := i18n.TasksReviewRuleGroupLogic
	if depth != 0 {
		label = i18n.TasksReviewRuleNestedGroupLogic
	}
	f.picker(&group.mode, label, []ui.Choice{
		f.option(reviewRuleAll, i18n.TasksReviewRuleGroupAll), f.option(reviewRuleAny, i18n.TasksReviewRuleGroupAny),
	}, mode, false, func(value string) { group.any = value == reviewRuleAny; d.clearPreview() })
	for index, child := range group.children {
		if child.leaf == nil {
			f.heading(i18n.TasksReviewRuleGroup)
			f.group(child, instruments, depth+1)
		} else {
			f.heading(i18n.TasksReviewRuleCondition)
			f.leaf(child, instruments)
		}
		label := i18n.TasksReviewRuleRemoveCondition
		if child.leaf == nil {
			label = i18n.TasksReviewRuleRemoveGroup
		}
		f.button(&child.remove, label, len(group.children) > 1, func() {
			group.children = slices.Delete(group.children, index, index+1)
			d.clearPreview()
		})
	}
	canAdd := d.predicate.leafCount() < reviewRuleMaxLeaves
	f.button(&group.addLeaf, i18n.TasksReviewRuleAddCondition, canAdd, func() {
		group.children = append(group.children, newTaskReviewLeaf(reviewRuleAmount, d.currency))
		d.clearPreview()
	})
	if depth == 0 {
		f.button(&group.addGroup, i18n.TasksReviewRuleAddGroup, canAdd, func() {
			group.children = append(group.children, &taskReviewPredicateDraft{children: []*taskReviewPredicateDraft{newTaskReviewLeaf(reviewRuleAmount, d.currency)}})
			d.clearPreview()
		})
	}
}

func (f *reviewRuleEditorForm) leaf(draft *taskReviewPredicateDraft, instruments []ui.Choice) {
	d, leaf := f.draft, draft.leaf
	f.picker(&draft.metric, i18n.TasksReviewRuleMetric, []ui.Choice{
		f.option(reviewRuleType, i18n.PortfolioInstrumentType), f.option(reviewRuleInstrument, i18n.TasksReviewRuleInstrumentCondition),
		f.option(reviewRuleAmount, i18n.TasksReviewAmount), f.option(reviewRuleCost, i18n.TasksReviewCost),
		f.option(reviewRuleChange, i18n.TasksReviewPriceChange), f.option(reviewRuleAnnual, i18n.TasksReviewAnnualized),
	}, leaf.Metric, false, func(value string) { draft.setMetric(value, d.currency); d.clearPreview() })
	switch leaf.Metric {
	case reviewRuleType:
		types := make([]ui.Choice, 0, len(taskReviewInstrumentTypes))
		for _, kind := range taskReviewInstrumentTypes {
			types = append(types, f.option(string(kind), instrumentDetailTypes[kind]))
		}
		reviewRuleSetFields(f, &draft.types, i18n.TasksReviewRuleAddType, types, nil)
	case reviewRuleInstrument:
		f.picker(&draft.operator, i18n.TasksReviewRuleOperator, []ui.Choice{
			f.option(reviewRuleInclude, i18n.TasksReviewRuleInclude), f.option(reviewRuleExclude, i18n.TasksReviewRuleExclude),
		}, leaf.Operator, false, func(value string) { leaf.Operator = value; d.clearPreview() })
		reviewRuleSetFields(f, &draft.instruments, i18n.TasksReviewRuleAddInstrument, instruments, f.instruments)
	default:
		f.picker(&draft.operator, i18n.TasksReviewRuleOperator, []ui.Choice{
			{ID: ">", Label: ">"}, {ID: ">=", Label: "≥"}, {ID: "<", Label: "<"}, {ID: "<=", Label: "≤"},
		}, leaf.Operator, false, func(value string) { leaf.Operator = value; d.clearPreview() })
		if leaf.Metric == reviewRuleAmount || leaf.Metric == reviewRuleCost {
			f.text(&draft.value, i18n.TasksReviewRuleThreshold, leaf.Currency.String(), true)
			var currencies []ui.Choice
			for _, code := range domain.SupportedCurrencies() {
				currencies = append(currencies, ui.Choice{ID: code.String(), Label: code.String()})
			}
			f.picker(&draft.currency, i18n.PortfolioInstrumentCurrency, currencies, leaf.Currency.String(), true, func(value string) {
				leaf.Currency = domain.CurrencyCode(value)
				d.clearPreview()
			})
			f.picker(&draft.fx, i18n.TasksReviewRuleFXMode, []ui.Choice{
				f.option(reviewRuleNative, i18n.TasksReviewRuleNative), f.option(reviewRuleConvert, i18n.TasksReviewManageConvertOnDay),
			}, leaf.FXMode, false, func(value string) { leaf.FXMode = value; d.clearPreview() })
		} else {
			f.text(&draft.value, i18n.TasksReviewRuleThreshold, "%", true)
			var lookbacks []ui.Choice
			for _, days := range []int{7, 30, 90, 180, 365} {
				lookbacks = append(lookbacks, ui.Choice{ID: strconv.Itoa(days), Label: fmt.Sprintf(f.view.Language.Text(i18n.TasksReviewLookbackDays), days)})
			}
			f.picker(&draft.lookback, i18n.TasksReviewRuleLookback, lookbacks, strconv.Itoa(leaf.LookbackDays), false, func(value string) {
				leaf.LookbackDays, _ = strconv.Atoi(value)
				d.clearPreview()
			})
		}
	}
}

func reviewRuleSetFields[T ~string](f *reviewRuleEditorForm, set *taskReviewRuleSet[T], add i18n.MessageID, choices []ui.Choice, savedNames map[T]string) {
	unavailable := f.view.Language.Text(i18n.TasksReviewManageUnnamedInstrument)
	names := make(map[T]string, len(choices))
	available := make([]ui.Choice, 0, len(choices))
	for _, choice := range choices {
		id := T(choice.ID)
		names[id] = choice.Label
		if !slices.Contains(set.values, id) {
			available = append(available, choice)
		}
	}
	if len(available) != 0 {
		f.picker(&set.picker, add, available, "", len(available) > 8, func(value string) {
			set.values = append(set.values, T(value))
			f.draft.clearPreview()
		})
	}
	chosen := slices.Clone(set.values)
	if len(chosen) != 0 {
		f.append(func(gtx layout.Context) layout.Dimensions {
			return (ui.Wrap{Gap: ui.Space4, Middle: true}).Layout(gtx, len(chosen), func(gtx layout.Context, index int) layout.Dimensions {
				id := chosen[index]
				name := names[id]
				if name == "" {
					name = savedNames[id]
				}
				if name == "" {
					name = unavailable
				}
				return f.action(set.button(id), i18n.TasksReviewRuleRemoveSelected, name, true, func() {
					set.values = slices.DeleteFunc(set.values, func(item T) bool { return item == id })
					f.draft.clearPreview()
				})(gtx)
			})
		})
	}
}

func (p *tasksPage) reviewRuleEditorFooter(view ui.View, sheet *taskReviewManagementSheet, commands taskReviewRuleCommands) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		d := sheet.editor
		if d.request != nil {
			return d.requestLayout(gtx, view)
		}
		allowDismiss := d.dismissalAllowed()
		d.tags = append(d.tags, &d.cancel, &d.save)
		if allowDismiss && d.cancel.Clicked(gtx) {
			p.leaveReviewRuleEditor(sheet, false)
			gtx.Execute(op.InvalidateCmd{})
			return layout.Dimensions{}
		}
		if !d.conflict && d.save.Clicked(gtx) {
			switch {
			case d.intent != nil:
				p.submitReviewRule(d)
			default:
				input, err := d.saveInput()
				if err != nil {
					d.writeMessage = reviewRuleEditorProblem(err)
				} else {
					d.clearPreview()
					p.prepareReviewRuleSave(d, commands, input)
				}
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		label := i18n.SettingsSave
		if d.intent != nil {
			label = i18n.HistoryRetry
		}
		if d.conflict {
			label = i18n.NoMessage
		}
		return (ui.Column{Gap: ui.Space8}).Layout(gtx,
			ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				if d.writeMessage == i18n.NoMessage {
					return layout.Dimensions{}
				}
				return view.Message(view.Language.Text(d.writeMessage), view.Colors.ErrorInk)(gtx)
			}),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				if d.request != nil {
					return d.requestLayout(gtx, view)
				}
				return layout.Flex{Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !allowDismiss {
							gtx = gtx.Disabled()
						}
						view.Focus.Watch(gtx, &d.cancel)
						return view.Button(&d.cancel, view.Language.Text(i18n.InstitutionsCancel))(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if label == i18n.NoMessage {
							return layout.Dimensions{}
						}
						view.Focus.Watch(gtx, &d.save)
						return view.PrimaryButton(&d.save, view.Language.Text(label))(gtx)
					}),
				)
			}),
		)
	}
}
