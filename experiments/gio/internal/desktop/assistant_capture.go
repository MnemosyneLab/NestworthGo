package desktop

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
)

// No widget reference, arbitrary selector, UI event or form draft crosses the
// runtime boundary. Page interaction is deliberately limited to audited
// presentation controls and dispatches their existing page methods directly.
const (
	assistantRoleText           = "text"
	assistantRoleGroup          = "group"
	assistantRoleButton         = "button"
	assistantRoleCombo          = "combobox"
	assistantRoleTextbox        = "textbox"
	assistantRoleList           = "list"
	assistantRoleDialog         = "dialog"
	assistantRoleCheckbox       = "checkbox"
	assistantRoleRadio          = "radio"
	assistantRoleOption         = "option"
	assistantSelectOption       = "select_option"
	assistantSetValue           = "set_value"
	assistantDisabledState      = "disabled=true"
	assistantSelectedState      = "selected=true"
	assistantEffectPresentation = "presentation"
	assistantActivate           = "activate"
	assistantNotDispatched      = "not_dispatched"
	assistantDispatched         = "dispatched"
)

type assistantControlKey struct {
	tag  any
	name string
}
type assistantPageControl struct {
	route    routeID
	full     bool
	activate func()
	choose   func(string)
	setValue func(string) bool
	options  map[string]string
}
type assistantClaim struct {
	id, epoch string
	revision  uint64
	operation assistant.PageOperation
}

func assistantRole(role int) string {
	switch role {
	case int(accessibility.PageRoleText):
		return assistantRoleText
	case int(accessibility.PageRoleGroup):
		return assistantRoleGroup
	case int(accessibility.PageRoleButton):
		return assistantRoleButton
	case int(accessibility.PageRolePicker):
		return assistantRoleCombo
	case int(accessibility.PageRoleEditor), int(accessibility.PageRoleTextArea):
		return assistantRoleTextbox
	case int(accessibility.PageRoleList):
		return assistantRoleList
	case int(accessibility.PageRoleSheet):
		return assistantRoleDialog
	case int(accessibility.PageRoleCheckbox):
		return assistantRoleCheckbox
	case int(accessibility.PageRoleRadio):
		return assistantRoleRadio
	default:
		return assistantRoleText
	}
}
func assistantBoundedText(text string) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "")
	if len(text) <= 2048 {
		return text
	}
	text = text[:2048]
	for !utf8.ValidString(text) {
		text = text[:len(text)-1]
	}
	return text
}

// Select and date controls are allowed only by exact typed owner. Generic UI
// controls may register current choices for observation but do not gain model
// authority unless explicitly listed here. Portfolio catalog fields, record
// forms, credential/settings controls and repair/provider actions are excluded.
func analysisPicker(c *analysisFilterControls, tag any) bool {
	return tag == &c.scope.Trigger || tag == &c.target.Trigger || tag == &c.valuation.Trigger || tag == &c.account.Trigger || tag == &c.currency.Trigger || tag == &c.cash.Trigger || tag == &c.assetClass.Trigger || tag == &c.member.Trigger || tag == &c.instrument.Trigger || tag == &c.from.Trigger || tag == &c.to.Trigger
}
func (s *shell) assistantPresentationPicker(tag any) bool {
	if tag == nil {
		return false
	}
	switch s.activeRoute() {
	case returnAnalysisRoute:
		p := s.returns
		return p != nil && (analysisPicker(&p.filters, tag) || tag == &p.output.mode.Trigger || tag == &p.output.kind.Trigger || tag == &p.output.groupBy.Trigger || tag == &p.output.order.Trigger)
	case assetChangesRoute:
		p := s.assets
		return p != nil && (analysisPicker(&p.filters, tag) || tag == &p.category.Trigger)
	case wealthHistoryRoute:
		p := s.wealthHistory
		return p != nil && (tag == &p.from.Trigger || tag == &p.to.Trigger || tag == &p.accounts.earlier.Trigger || tag == &p.accounts.later.Trigger)
	}
	return false
}

func (a *desktopAssistant) capturePage(s *shell, elements []accessibility.PageElement, enabled, record bool) {
	if s.assistantBlocked() && !(record && s.assistantLedgerRecordVisible()) || s.activeRoute() == settingsRoute {
		a.pageCapture = assistant.PageContent{}
		a.pageControls = nil
		return
	}
	entry := s.trail.current()
	out := assistant.PageContent{Page: string(entry.target.route), Limitations: []string{s.preferences.language.Text(i18n.AssistantPageLimited)}}
	if item := s.routes[entry.target.route]; item != nil {
		out.Nodes = append(out.Nodes, assistant.PageNode{ID: assistantPageModule, Module: assistantPageModule, Role: assistantRoleHeading, Name: s.preferences.language.Text(item.label)})
	}
	ids := map[uint64]string{}
	textBudget := 64 << 10
	controls := make(map[string]assistantPageControl)
	oldRefs := a.controlRefs
	if a.pageCaptureVisit != entry.id || a.pageCaptureRecord != record {
		oldRefs = nil
	}
	liveRefs := make(map[assistantControlKey]string)
	if len(elements) >= 256 {
		out.Limitations = append(out.Limitations, s.preferences.language.Text(i18n.AssistantCaptureTruncated))
	}
	for i, e := range elements {
		id := fmt.Sprintf("%d", i+1)
		ids[e.ID] = id
		parent := ids[e.Parent]
		if parent == "" {
			parent = assistantPageModule
		}
		node := assistant.PageNode{ID: id, Parent: parent, Module: assistantPageModule, Role: assistantRole(int(e.Role)), Name: assistantBoundedText(e.Name), Value: assistantBoundedText(e.Value)}
		textBudget -= len(node.Name) + len(node.Value)
		if textBudget < 0 {
			out.Limitations = append(out.Limitations, s.preferences.language.Text(i18n.AssistantCaptureTruncated))
			break
		}
		if !e.Enabled {
			node.State = append(node.State, assistantDisabledState)
		}
		if e.Selected {
			node.State = append(node.State, assistantSelectedState)
		}
		// A compact sheet covers the page; no automation authority. An
		// activation is registered explicitly by its owning read-only page;
		// choices and dates additionally require the exact picker allowlist.
		var options []assistant.PageNode
		if enabled && e.Enabled && a.overlay.Trigger == nil && e.Control != nil {
			interaction := e.Interaction
			presentationPicker := !record && s.assistantPresentationPicker(e.Control)
			fullDraft := record && s.assistantLedgerDraftControl(e.Control)
			picker := presentationPicker || fullDraft
			full := record || interaction.RequiresFull || fullDraft
			allowed := !full || a.status.FullAccess
			if record && !s.assistantLedgerDraftEditable() {
				allowed = false
			}
			if allowed && (interaction.Activate != nil || picker && (interaction.Choose != nil || interaction.SetValue != nil)) {
				key := assistantControlKey{tag: e.Control, name: e.Name}
				ref := oldRefs[key]
				if ref == "" {
					ref = uuid.NewString()
				}
				liveRefs[key] = ref
				if _, exists := controls[ref]; !exists {
					control := assistantPageControl{route: s.activeRoute(), activate: interaction.Activate, full: full}
					node.TargetRef = ref
					if !full {
						node.Effect = assistantEffectPresentation
					}
					if interaction.Activate != nil {
						node.Actions = append(node.Actions, assistantActivate)
					}
					if picker && interaction.SetValue != nil {
						node.Actions = append(node.Actions, assistantSetValue)
						control.setValue = interaction.SetValue
					}
					if picker && interaction.Choose != nil {
						control.options = make(map[string]string)
						seenOptions := map[string]bool{}
						control.choose = interaction.Choose
						for j, choice := range interaction.Choices {
							if j >= 80 || len(out.Nodes)+len(options) >= 500 {
								out.Limitations = append(out.Limitations, s.preferences.language.Text(i18n.AssistantCaptureTruncated))
								break
							}
							label := assistantBoundedText(choice.Label)
							textBudget -= len(label)
							if textBudget < 0 {
								break
							}
							optionRef := uuid.NewSHA1(uuid.NameSpaceOID, []byte(ref+":"+choice.Key)).String()
							if seenOptions[optionRef] {
								continue
							}
							seenOptions[optionRef] = true
							option := assistant.PageNode{ID: fmt.Sprintf("%d.%d", i+1, j+1), Parent: id, TargetRef: optionRef, Module: assistantPageModule, Role: assistantRoleOption, Name: label}
							if choice.Disabled {
								option.State = append(option.State, assistantDisabledState)
							} else {
								control.options[optionRef] = choice.Key
							}
							if choice.Selected {
								option.State = append(option.State, assistantSelectedState)
							}
							options = append(options, option)
						}
						if len(control.options) > 0 {
							node.Actions = append(node.Actions, assistantSelectOption)
						}
					}
					controls[ref] = control
				}
			}
		}
		out.Nodes = append(out.Nodes, node)
		out.Nodes = append(out.Nodes, options...)

	}
	if len(out.Limitations) > 2 {
		out.Limitations = out.Limitations[:2]
	}
	if raw, err := jsoncodec.Marshal(out); err == nil {
		// Content-equivalent snapshots retain their ID for bounded paging,
		// while every route/ledger/content change retires the previous one.
		seed := fmt.Sprintf("%d:%s:%d:", entry.id, s.seenLedgerVersion, assistantCaptureScope(record))
		out.ID = uuid.NewSHA1(uuid.NameSpaceOID, append([]byte(seed), raw...)).String()
	}
	// Keep one stable ref for currently mounted controls. A disappeared or
	// relabelled control retires its reference; remounts cannot reuse it.
	a.controlRefs = liveRefs
	a.pageCaptureRecord = record
	a.captureDirty = false
	a.pageCapture, a.pageCaptureVisit, a.pageCaptureVersion, a.pageControls = out, entry.id, s.seenLedgerVersion, controls
	a.dispatchPageOperation(s, enabled)
	// Closures capture the live layout context; never retain one after dispatch.
	for ref, control := range a.pageControls {
		control.activate, control.choose, control.setValue, control.options = nil, nil, nil, nil
		a.pageControls[ref] = control
	}
}

func (a *desktopAssistant) dispatchPageOperation(s *shell, enabled bool) {
	claim := a.claimedPageOp
	if claim == nil {
		return
	}
	a.claimedPageOp = nil
	result := assistant.PageOperationResult{SnapshotID: claim.operation.SnapshotID, State: assistantNotDispatched}
	op := claim.operation
	control, found := a.pageControls[op.TargetRef]
	if enabled && a.open && a.overlay.Trigger == nil && (!s.assistantBlocked() || a.pageCaptureRecord && s.assistantLedgerDraftEditable()) && a.pending == nil && claim.epoch == a.status.Epoch && claim.revision == a.status.Revision && op.RequiresFull == control.full && (!control.full || a.status.FullAccess) && found && op.SnapshotID == a.pageCapture.ID && op.ExpiresAt != nil && time.Now().Before(*op.ExpiresAt) && s.activeRoute() == control.route {
		switch op.Action {
		case assistantActivate:
			if control.activate != nil && op.Value == nil && op.OptionRef == "" {
				control.activate()
				result.State = assistantDispatched
			}
		case assistantSelectOption:
			if control.choose != nil && op.Value == nil {
				if key, ok := control.options[op.OptionRef]; ok {
					control.choose(key)
					result.State = assistantDispatched
				}
			}
		case assistantSetValue:
			if control.setValue != nil && op.Value != nil && op.OptionRef == "" && control.setValue(*op.Value) {
				result.State = assistantDispatched
			}
		}
	}
	if result.State == assistantDispatched {
		a.pageCapture.ID = ""
		a.captureDirty = true
	}
	if a.pending != nil {
		return
	} // No delayed gesture; backend lease times out conservatively.
	selected := a.selected
	a.launch(func() assistantResult {
		err := a.runtime.DeliverPageOperation(a.ctx, claim.epoch, claim.id, result)
		out := a.readResult(selected)
		out.err = out.err || err != nil
		return out
	})
	if a.invalidate != nil {
		a.invalidate()
	}
}

func assistantCaptureScope(record bool) int {
	if record {
		return 1
	}
	return 0
}
