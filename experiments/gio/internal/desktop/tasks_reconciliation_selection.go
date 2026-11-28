package desktop

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const noReconciliationInstitution = "-"

type reconciliationSelection struct {
	selected                                                  map[string]bool
	checks                                                    map[domain.AccountID]*widget.Bool
	evidence                                                  map[string]*holdingEvidenceDisclosure
	owner, kind, institution                                  string
	ownerPick, typePick, institutionPick                      ui.Select
	clear, selectVisible, deselectVisible, deselectAll, retry widget.Clickable
	openingNote                                               widget.Clickable
	noteOpen, focusNote                                       bool
}

func (s *reconciliationSelection) includes(id domain.AccountID) bool {
	if box := s.checks[id]; box != nil {
		return box.Value
	}
	return s.selected == nil || s.selected[id.String()]
}

func (s *reconciliationSelection) chosen(accounts []domain.AccountRecord) []string {
	var ids []string
	for _, row := range accounts {
		if s.includes(row.Account.ID) {
			ids = append(ids, row.Account.ID.String())
		}
	}
	return ids
}

func (s *reconciliationSelection) freeze(ids []string) {
	s.selected = make(map[string]bool, len(ids))
	for _, id := range ids {
		s.selected[id] = true
	}
	for id, box := range s.checks {
		box.Value = s.selected[id.String()]
	}
}

func (s *reconciliationSelection) setChoice(id domain.AccountID, selected bool) {
	s.selected[id.String()] = selected
	if box := s.checks[id]; box != nil {
		box.Value = selected
	}
}

func (s *reconciliationSelection) visible(accounts []domain.AccountRecord) []domain.AccountRecord {
	var rows []domain.AccountRecord
	for _, row := range accounts {
		a := row.Account
		institution := noReconciliationInstitution
		if a.InstitutionID != nil {
			institution = a.InstitutionID.String()
		}
		if s.kind != "" && a.AccountType.String() != s.kind || s.institution != "" && institution != s.institution {
			continue
		}
		if s.owner != "" && !slices.ContainsFunc(row.Ownership.Shares(), func(share domain.OwnershipShare) bool {
			return share.MemberID.String() == s.owner
		}) {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func reconciliationScopeOverlaps(sessions []domain.ReconciliationSession, ids []string) bool {
	for _, session := range sessions {
		if session.Status == "completed" {
			continue
		}
		for _, id := range ids {
			if slices.Contains(session.AccountIDs, id) {
				return true
			}
		}
	}
	return false
}

func (p *tasksPage) reconciliationSelectionCard(view ui.View, d *holdingReconDraft) layout.Widget {
	c, l := p.holdingRecon, view.Language
	view = view.WithScrollAnchors(&p.list)
	return func(gtx layout.Context) layout.Dimensions {
		if c.draft != d {
			// A session or page visit may have abandoned the last preview while
			// keeping the account selection in the task list.
			d.reading, d.review, d.startSheet = nil, nil, nil
		}
		ready := d.reading == nil && d.review == nil && p.request == nil && p.err == nil
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
			padding := gtx.Dp(ui.Space20)
			origin := p.reconciliationList.rowOrigin.Add(image.Pt(padding, padding))
			rows := []layout.Widget{tradeTitle(view, i18n.ReconciliationSelectAccounts)}
			rows = append(rows, p.reconciliationSelectionRows(view, &origin, d, ready)...)
			if d.selection.noteOpen {
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					dims := d.note.Layout(gtx, view, ui.FieldOptions{Label: i18n.ReconciliationOpeningNote, MaxBytes: 2000, Disabled: !ready})
					if d.selection.focusNote && ready && gtx.Enabled() {
						viewport := p.reconciliationList.viewport
						top := origin.Y - view.PageScrollOffset()
						if viewport.Dy() >= dims.Size.Y && (top < viewport.Min.Y || top+dims.Size.Y > viewport.Max.Y) {
							margin := min(gtx.Dp(ui.Space8), viewport.Dy()-dims.Size.Y)
							view.RestorePageScroll(max(0, origin.Y-viewport.Min.Y-margin))
							gtx.Execute(op.InvalidateCmd{})
						} else {
							d.note.Focus(gtx)
							d.selection.focusNote = false
						}
					}
					return dims
				})
			}
			if d.problem != i18n.NoMessage {
				rows = append(rows, view.Message(l.Text(d.problem), view.Colors.ErrorInk))
			}
			if d.reading != nil {
				rows = append(rows, view.Message(l.Text(i18n.TasksChecksLoading), view.Colors.SecondaryInk))
			}
			rows = append(rows, view.Hairline, func(gtx layout.Context) layout.Dimensions {
				canReview := ready && c.canReview(d)
				if canReview && c.start.Clicked(gtx) {
					c.draft = d
					p.previewHoldingReconciliation()
					gtx.Execute(op.InvalidateCmd{})
				}
				c.restoreFocus(gtx, &c.start)
				s := d.selection
				if ready && s.openingNote.Clicked(gtx) {
					s.noteOpen = !s.noteOpen
					s.focusNote = s.noteOpen
					gtx.Execute(op.InvalidateCmd{})
				}
				actions := []layout.Widget{
					func(gtx layout.Context) layout.Dimensions {
						if !canReview {
							gtx = gtx.Disabled()
						}
						return view.PrimaryButton(&c.start, l.Text(i18n.ReconciliationStart))(gtx)
					},
					func(gtx layout.Context) layout.Dimensions {
						if !ready {
							gtx = gtx.Disabled()
						}
						icon := lucide.ChevronDown
						if s.noteOpen {
							icon = lucide.ChevronUp
						}
						return view.ButtonOf(&s.openingNote, ui.ButtonSpec{
							Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Title: l.Text(i18n.ReconciliationOpeningNote),
							Icon: icon, Toggle: true, Selected: s.noteOpen,
						})(gtx)
					},
				}
				return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, len(actions), func(gtx layout.Context, i int) layout.Dimensions {
					return actions[i](gtx)
				})
			})
			children := make([]layout.FlexChild, 0, len(rows))
			for _, row := range rows {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fieldPosition(gtx, &origin, row)
				}))
			}
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space8)}.Layout(gtx, children...)
		})
	}
}

func (p *tasksPage) reconciliationSelectionRows(view ui.View, origin *image.Point, d *holdingReconDraft, ready bool) []layout.Widget {
	s, directory, l := d.selection, p.holdingRecon.directory, view.Language
	var rows []layout.Widget
	if directory.ownersFailed {
		rows = append(rows, view.Message(l.Text(i18n.DirectoryLoadError), view.Colors.SecondaryInk),
			reconciliationSelectionButton(view, &s.retry, i18n.HistoryRetry, ui.ButtonLink, ready, p.read))
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		if !ready {
			gtx = gtx.Disabled()
		}
		if d.initialFocus && gtx.Enabled() {
			gtx.Execute(key.FocusCmd{Tag: &s.ownerPick.Trigger})
			d.initialFocus = false
		}
		view.Origin = *origin
		return s.filters(gtx, view, directory)
	}, func(gtx layout.Context) layout.Dimensions {
		rows := s.visible(directory.accounts)
		chosen, visibleChosen := s.chosen(directory.accounts), s.chosen(rows)
		items := []layout.Widget{
			reconciliationSelectionButton(view, &s.clear, i18n.ReconciliationClearFilters, ui.ButtonGhost, ready && (s.owner != "" || s.kind != "" || s.institution != ""), func() {
				s.owner, s.kind, s.institution = "", "", ""
			}),
			reconciliationSelectionButton(view, &s.selectVisible, i18n.ReconciliationSelectVisible, ui.ButtonOutline, ready && len(visibleChosen) < len(rows), func() {
				s.freeze(chosen)
				for _, row := range rows {
					s.setChoice(row.Account.ID, true)
				}
			}),
			reconciliationSelectionButton(view, &s.deselectVisible, i18n.ReconciliationDeselectVisible, ui.ButtonOutline, ready && len(visibleChosen) != 0, func() {
				s.freeze(chosen)
				for _, row := range rows {
					s.setChoice(row.Account.ID, false)
				}
			}),
			reconciliationSelectionButton(view, &s.deselectAll, i18n.ReconciliationDeselectAll, ui.ButtonGhost, ready && len(chosen) != 0, func() {
				s.freeze(nil)
			}),
		}
		return (ui.Wrap{Gap: 6}).Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
			return items[i](gtx)
		})
	}, func(gtx layout.Context) layout.Dimensions {
		visible := s.visible(directory.accounts)
		chosen := s.chosen(directory.accounts)
		visibleChosen := len(s.chosen(visible))
		summary := fmt.Sprintf(l.Text(i18n.ReconciliationSelectionSummary), len(chosen), len(directory.accounts), visibleChosen, len(visible), len(chosen)-visibleChosen)
		return view.Message(summary, view.Colors.SecondaryInk)(gtx)
	}, func(gtx layout.Context) layout.Dimensions {
		visible := s.visible(directory.accounts)
		if len(visible) == 0 {
			return view.Message(l.Text(i18n.ReconciliationNoMatches), view.Colors.SecondaryInk)(gtx)
		}
		if !ready {
			gtx = gtx.Disabled()
		}
		return (ui.Grid{MinColumn: 245, MaxColumns: 2, Gap: 8}).Layout(gtx, view, len(visible), func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
			return s.accountCheck(gtx, view, directory, visible[i])
		})
	}, func(gtx layout.Context) layout.Dimensions {
		if !reconciliationScopeOverlaps(directory.sessions, s.chosen(directory.accounts)) {
			return layout.Dimensions{}
		}
		return view.Message(l.Text(i18n.ReconciliationOverlap), view.Colors.SecondaryInk)(gtx)
	})
	return rows
}

func reconciliationStartEvidence(view ui.View, s *reconciliationSelection, accounts []domain.ReconciliationAccount) []layout.Widget {
	if s.evidence == nil {
		s.evidence = make(map[string]*holdingEvidenceDisclosure)
	}
	l := view.Language
	var rows []layout.Widget
	for _, account := range accounts {
		disclosure := s.evidence[account.AccountID]
		if disclosure == nil {
			disclosure = new(holdingEvidenceDisclosure)
			s.evidence[account.AccountID] = disclosure
		}
		show := fmt.Sprintf(l.Text(i18n.ReconciliationShowScope), account.Name)
		hide := fmt.Sprintf(l.Text(i18n.ReconciliationHideScope), account.Name)
		rows = append(rows, disclosure.toggle(view, show, hide))
		if disclosure.open {
			for _, item := range account.Items {
				rows = append(rows, holdingBatchItem(view, item))
			}
		}
	}
	return rows
}

func reconciliationSelectionButton(view ui.View, button *widget.Clickable, label i18n.MessageID, variant ui.ButtonVariant, enabled bool, action func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if enabled && button.Clicked(gtx) {
			action()
			gtx.Execute(op.InvalidateCmd{})
		}
		if !enabled {
			gtx = gtx.Disabled()
		}
		return view.ButtonOf(button, ui.ButtonSpec{
			Variant: variant, Size: ui.ButtonSmall, Title: view.Language.Text(label),
		})(gtx)
	}
}

func (s *reconciliationSelection) filters(gtx layout.Context, view ui.View, directory holdingReconDirectory) layout.Dimensions {
	l := view.Language
	all := ui.Choice{Label: l.Text(i18n.ReconciliationAllFilters)}
	owners, kinds, institutions := []ui.Choice{all}, []ui.Choice{all}, []ui.Choice{all}
	owned := make(map[domain.MemberID]bool)
	types := make(map[domain.AccountType]bool)
	banks := make(map[domain.InstitutionID]bool)
	for _, row := range directory.accounts {
		for _, share := range row.Ownership.Shares() {
			owned[share.MemberID] = true
		}
		a := row.Account
		types[a.AccountType] = true
		if a.InstitutionID != nil && !banks[*a.InstitutionID] {
			name := row.InstitutionName
			if name == "" {
				name = l.Text(i18n.AccountReferenceUnavailable)
			}
			banks[*a.InstitutionID] = true
			institutions = append(institutions, ui.Choice{ID: a.InstitutionID.String(), Label: name})
		}
	}
	for _, owner := range directory.members {
		if owned[owner.ID] {
			owners = append(owners, ui.Choice{ID: owner.ID.String(), Label: owner.Name})
		}
	}
	var orderedTypes []domain.AccountType
	for kind := range types {
		orderedTypes = append(orderedTypes, kind)
	}
	slices.Sort(orderedTypes)
	for _, kind := range orderedTypes {
		kinds = append(kinds, ui.Choice{ID: kind.String(), Label: l.Text(accountTypes[kind])})
	}
	institutions = append(institutions, ui.Choice{ID: noReconciliationInstitution, Label: l.Text(i18n.AccountNoInstitution)})
	fields := []struct {
		label   i18n.MessageID
		picker  *ui.Select
		value   *string
		options []ui.Choice
	}{
		{i18n.ReconciliationOwner, &s.ownerPick, &s.owner, owners},
		{i18n.PreviewAccountType, &s.typePick, &s.kind, kinds},
		{i18n.ReconciliationInstitution, &s.institutionPick, &s.institution, institutions},
	}
	return (ui.Grid{MinColumn: 175, MaxColumns: 3, Gap: 8}).Layout(gtx, view, len(fields), func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
		f := fields[i]
		f.picker.Layout(gtx, view, ui.PickerField{Label: f.label, Origin: view.Origin, Disabled: !gtx.Enabled()},
			ui.SelectOptions{Items: f.options}, *f.value, func(id string) {
				*f.value = id
				gtx.Execute(op.InvalidateCmd{})
			})
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.PickerHeight))}
	})
}

func (s *reconciliationSelection) accountCheck(gtx layout.Context, view ui.View, directory holdingReconDirectory, row domain.AccountRecord) layout.Dimensions {
	a, l := row.Account, view.Language
	box := s.checks[a.ID]
	if box == nil {
		box = &widget.Bool{Value: s.includes(a.ID)}
		s.checks[a.ID] = box
	}
	var detail []string
	for _, share := range row.Ownership.Shares() {
		at := slices.IndexFunc(directory.members, func(m domain.Member) bool { return m.ID == share.MemberID })
		name := l.Text(i18n.AccountReferenceUnavailable)
		if at >= 0 {
			name = directory.members[at].Name
		}
		detail = append(detail, name)
	}
	if row.InstitutionName != "" {
		detail = append(detail, row.InstitutionName)
	}
	detail = append(detail, l.Text(accountTypes[a.AccountType]))
	name := a.Name + " · " + a.DefaultCurrency.String()
	subtitle := strings.Join(detail, " · ")
	before := box.Value
	view.Focus.Watch(gtx, box)
	dims := accessibility.Checkbox(gtx, box, name, func(gtx layout.Context) layout.Dimensions {
		return box.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.CheckBox.Add(gtx.Ops)
			semantic.LabelOp(name).Add(gtx.Ops)
			if gtx.Enabled() {
				pointer.CursorPointer.Add(gtx.Ops)
			}
			fill, border := view.Colors.Surface, view.Colors.Divider
			if box.Value {
				fill = ui.Mix(fill, view.Colors.Accent, 0.05)
				border = ui.Mix(border, view.Colors.Accent, 0.40)
			}
			return view.Surface(gtx, ui.SurfaceSpec{Fill: fill, Border: border, Radius: ui.RadiusXL}, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Bottom: 10, Left: ui.Space12, Right: ui.Space12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space12)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return checkBox(gtx, view, box.Value) }),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(2)}.Layout(gtx,
								layout.Rigid(view.Body(ui.TextLabel, name, view.Colors.Ink)),
								layout.Rigid(view.Body(ui.TextCaption, subtitle, view.Colors.SecondaryInk)))
						}))
				})
			})
		})
	})
	if gtx.Enabled() && gtx.Focused(box) {
		view.Colors.FocusRing(gtx, image.Rectangle{Max: dims.Size}, ui.RadiusXL)
	}
	if box.Value != before {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}
