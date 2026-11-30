package desktop

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	giotext "gioui.org/text"
	"gioui.org/widget"
	"github.com/google/uuid"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/assistant"
)

// desktopAssistant owns presentation and draft state only. All conversation,
// credential, provider and financial authority stays in assistant.Runtime.
// Worker results arrive on the UI thread; no provider or storage work occurs
// during layout. Closing the panel retains its draft and does not replay Send.
type desktopAssistant struct {
	toolDetails                                                                                                                      map[assistantToolKey]*assistantToolDisclosure
	usageOpen                                                                                                                        bool
	usageButton                                                                                                                      widget.Clickable
	more, info                                                                                                                       widget.Clickable
	moreOpen, infoOpen                                                                                                               bool
	suggestions                                                                                                                      [3]widget.Clickable
	usageTotal, usageCurrent                                                                                                         *assistant.UsageReport
	usageStamp                                                                                                                       string
	voice                                                                                                                            assistantVoiceState
	ctx                                                                                                                              context.Context
	runtime                                                                                                                          *assistant.Runtime
	invalidate                                                                                                                       func()
	workers                                                                                                                          sync.WaitGroup
	pending                                                                                                                          <-chan assistantResult
	nextRead                                                                                                                         time.Time
	status                                                                                                                           assistant.Snapshot
	list                                                                                                                             []assistant.Conversation
	latest                                                                                                                           assistant.Conversation
	earlier                                                                                                                          []assistant.Run
	reviews                                                                                                                          []assistant.ChangeReview
	selected                                                                                                                         string
	err, reviewErr                                                                                                                   bool
	loaded                                                                                                                           bool
	open, expanded, restoreFocus, renameOpen, deleteOpen                                                                             bool
	trigger, expand, settings, refresh, create, rename, remove, saveName, cancelName, confirmDelete, cancelDelete, send, stop, older widget.Clickable
	conversation, model, effort, permission                                                                                          ui.Select
	prompt, name                                                                                                                     ui.TextField
	sheet                                                                                                                            analysisSheet
	overlay                                                                                                                          ui.Overlay
	transcript                                                                                                                       widget.List
	leaseID, requestID                                                                                                               string
	leaseStamp                                                                                                                       uint64
	leaseVersion                                                                                                                     string
	captureDirty                                                                                                                     bool
	controlRefs                                                                                                                      map[assistantControlKey]string
	pageControls                                                                                                                     map[string]assistantPageControl
	claimedPageOp                                                                                                                    *assistantClaim
	pageCapture                                                                                                                      assistant.PageContent
	pageCaptureRecord                                                                                                                bool
	pageCaptureVersion                                                                                                               string
	pageCaptureVisit                                                                                                                 uint64
	navigationNotice                                                                                                                 i18n.MessageID
}

type assistantResult struct {
	status                   assistant.Snapshot
	list                     []assistant.Conversation
	latest                   assistant.Conversation
	reviews                  []assistant.ChangeReview
	selected                 string
	err, reviewErr           bool
	earliers                 []assistant.Run
	readEarlier              bool
	start                    *assistant.Run
	leaseID, requestID       string
	leaseStamp               uint64
	leaseVersion             string
	navigation               *assistant.ModelNavigationTarget
	navigationTried          bool
	clearPrompt              bool
	claimedPageOp            *assistantClaim
	usageRead                bool
	usageTotal, usageCurrent *assistant.UsageReport
	usageStamp               string
}

func newDesktopAssistant(ctx context.Context, runtime *assistant.Runtime, invalidate func()) *desktopAssistant {
	return &desktopAssistant{ctx: ctx, runtime: runtime, voice: assistantVoiceState{recorder: platformAssistantVoice()}, invalidate: invalidate, prompt: ui.NewTextField(false), name: ui.NewTextField(true), transcript: widget.List{List: layout.List{Axis: layout.Vertical, ScrollToEnd: true}}}
}

func (s *shell) attachAssistant(ctx context.Context, runtime *assistant.Runtime, invalidate func()) {
	s.assistantPanel = newDesktopAssistant(ctx, runtime, invalidate)
	s.settingsPage.ai.runtime = runtime
}

func (a *desktopAssistant) running() bool {
	return len(a.latest.Runs) != 0 && assistantActive(a.latest.Runs[0].State)
}

func assistantActive(state string) bool {
	return state == "accepted" || state == "running"
}

func (a *desktopAssistant) enabledSelection() bool {
	return slices.Contains(a.status.Config.Models(), a.status.Selection.Model)
}

// Fetch a single bounded page of the latest turn. Read failures do not discard
// the prior UI; retry only rereads state and never starts another model request.
func (a *desktopAssistant) readResult(selected string) assistantResult {
	result := assistantResult{selected: selected}
	if a.runtime == nil {
		result.status.Reason = assistantRuntimeUnavailable
		return result
	}
	result.status = a.runtime.Snapshot()
	if result.status.Epoch == "" || result.status.Reason == "secure_runtime_unavailable" {
		return result
	}
	var err error
	result.list, err = a.runtime.List(a.ctx, result.status.Epoch)
	if err != nil {
		result.err = true
		return result
	}
	slices.SortStableFunc(result.list, func(a, b assistant.Conversation) int { return b.Updated.Compare(a.Updated) })
	if !slices.ContainsFunc(result.list, func(c assistant.Conversation) bool { return c.ID == selected }) {
		result.selected = ""
		if len(result.list) != 0 {
			result.selected = result.list[0].ID
		}
	}
	if result.selected == "" {
		return result
	}
	result.latest, err = a.runtime.Inspect(a.ctx, result.status.Epoch, result.selected)
	if err != nil {
		result.err = true
		return result
	}
	result.reviews, err = a.runtime.Reviews(a.ctx, result.status.Epoch, result.selected)
	result.reviewErr = err != nil
	return result
}

func (a *desktopAssistant) launch(work func() assistantResult) {
	if a.pending != nil {
		return
	}
	ch := make(chan assistantResult, 1)
	a.pending = ch
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		ch <- work()
		if a.invalidate != nil {
			a.invalidate()
		}
	}()
}

func (a *desktopAssistant) read() {
	selected := a.selected
	a.launch(func() assistantResult { return a.readResult(selected) })
}

// Actions always reconcile the saved state, even if their immediate return was
// an error. Admission is single-use; a failed response never triggers replay.
func (a *desktopAssistant) action(work func(context.Context, assistant.Snapshot, string) (string, error)) {
	if a.pending != nil || a.runtime == nil {
		return
	}
	status, selected := a.status, a.selected
	a.cancelVoice()
	a.clearNavigation()
	a.launch(func() assistantResult {
		id, err := work(a.ctx, status, selected)
		result := a.readResult(id)
		result.err = result.err || err != nil
		return result
	})
}

func (a *desktopAssistant) clearNavigation() {
	a.leaseID, a.requestID, a.leaseStamp, a.leaseVersion = "", "", 0, ""
}

func (a *desktopAssistant) start(page assistant.PageSelection, stamp uint64, version string) {
	if a.pending != nil || !a.status.Available || !a.enabledSelection() || a.running() || a.err || a.reviewErr {
		return
	}
	prompt := a.prompt.Text()
	if strings.TrimSpace(prompt) == "" || len(prompt) > assistant.MaxPromptBytes {
		return
	}
	status, id := a.status, a.selected
	request := uuid.NewString()
	a.cancelVoice()
	a.clearNavigation()
	a.navigationNotice = i18n.NoMessage
	a.launch(func() assistantResult {
		if id == "" {
			created, err := a.runtime.Create(a.ctx, status.Epoch)
			if err != nil {
				result := a.readResult(id)
				result.err = true
				return result
			}
			id = created.ID
		}
		// Optional desktop page binding. If publication fails, Send still
		// asks the question exactly once and with no navigation authority.
		lease, _ := a.runtime.PublishPage(a.ctx, status.Epoch, status.Revision, page)
		run, err := a.runtime.Start(a.ctx, assistant.StartRequest{Epoch: status.Epoch, Revision: status.Revision, Page: page, PageLeaseID: lease.ID,
			ConversationID: id, RequestID: request, Prompt: prompt, Model: status.Selection.Model, ReasoningEffort: status.Selection.ReasoningEffort})
		result := a.readResult(id)
		result.err = result.err || err != nil
		// In case of an uncertain response, reconcile the explicit UUID but
		// never resubmit it automatically or invent a new retry identity.
		if err == nil || slices.ContainsFunc(result.latest.Runs, func(saved assistant.Run) bool { return saved.RequestID == request }) {
			result.clearPrompt = true
			result.start = &run
			result.leaseID, result.requestID, result.leaseStamp, result.leaseVersion = lease.ID, request, stamp, version
		}
		return result
	})
}

func (a *desktopAssistant) loadEarlier() {
	if a.pending != nil || a.runtime == nil || a.latest.ID == "" {
		return
	}
	status, selected := a.status, a.selected
	offset := a.latest.Offset - len(a.earlier) - 1
	if offset < 0 {
		return
	}
	// Bound each read to the shared one-turn page; retain up to five earlier
	// chronological turns per explicit request rather than a giant transcript.
	a.launch(func() assistantResult {
		out := a.readResult(selected)
		out.readEarlier = true
		for i := offset; i >= max(0, offset-4); i-- {
			page, err := a.runtime.Messages(a.ctx, status.Epoch, selected, i)
			if err != nil {
				out.err = true
				break
			}
			out.earliers = append(page.Runs, out.earliers...)
		}
		return out
	})
}

func (a *desktopAssistant) poll(gtx layout.Context, s *shell) {
	if a.pending != nil {
		select {
		case result := <-a.pending:
			a.pending = nil
			a.apply(result, s)
		default:
		}
	}
	if a.leaseStamp != 0 && (!a.open || a.leaseStamp != s.trail.current().id || a.leaseVersion != s.seenLedgerVersion) {
		a.clearNavigation()
		a.navigationNotice = i18n.AssistantNavigationStopped
	}
	a.updateVoice()
	if s.assistantBlocked() {
		a.cancelVoice()
		a.clearNavigation()
	}
	if !s.assistantLedgerRecordVisible() && (!a.open || s.assistantBlocked() || s.activeRoute() == settingsRoute) {
		a.captureDirty = false
		a.pageCapture.ID = ""
		a.controlRefs = nil
	}
	if a.claimedPageOp != nil && (!a.open || s.assistantBlocked() && !s.assistantLedgerRecordVisible() || s.activeRoute() == settingsRoute) {
		a.dispatchPageOperation(s, false)
	}
	if s.settingsPage.backup.committing() {
		a.cancelVoice()
		a.clearNavigation()
		return
	}
	if a.pending == nil && (a.open || a.running()) {
		now := time.Now()
		if a.open && !a.loaded || !a.nextRead.After(now) {
			a.pollRuntime(s)
			return
		}
		gtx.Execute(op.InvalidateCmd{At: a.nextRead})
	}
}

func (a *desktopAssistant) apply(result assistantResult, s *shell) {
	if result.status.Epoch != a.status.Epoch && a.status.Epoch != "" {
		a.prompt.Editor.SetText("")
		a.clearNavigation()
		a.earlier = nil
	}
	a.status, a.loaded, a.err = result.status, true, result.err
	if result.list != nil || !result.err {
		if a.selected != result.selected || a.latest.ID != result.latest.ID || (a.latest.RunCount > result.latest.RunCount) {
			a.earlier = nil
			a.toolDetails = nil
			a.usageTotal, a.usageCurrent, a.usageStamp = nil, nil, ""
			a.transcript.Position = layout.Position{}
		} else if a.latest.RunCount > 0 && result.latest.RunCount == a.latest.RunCount+1 && len(a.latest.Runs) > 0 && !assistantActive(a.latest.Runs[0].State) {
			a.earlier = append(a.earlier, a.latest.Runs...)
		}
		a.list, a.selected, a.latest = result.list, result.selected, result.latest
		a.reviews, a.reviewErr = result.reviews, result.reviewErr
	}
	if result.usageRead {
		a.usageTotal, a.usageCurrent, a.usageStamp = result.usageTotal, result.usageCurrent, result.usageStamp
	}
	if result.readEarlier {
		a.earlier = append(result.earliers, a.earlier...)
	}
	if result.clearPrompt {
		a.prompt.Editor.SetText("")
		a.leaseID, a.requestID, a.leaseStamp, a.leaseVersion = result.leaseID, result.requestID, result.leaseStamp, result.leaseVersion
	}
	if result.claimedPageOp != nil {
		a.claimedPageOp = result.claimedPageOp
	}
	if result.navigationTried {
		a.clearNavigation()
		a.navigationNotice = i18n.AssistantNavigationStopped
		if result.navigation != nil && a.open && result.leaseStamp == s.trail.current().id && result.leaseVersion == s.seenLedgerVersion && !s.assistantBlocked() {
			if req := assistantNavigation(*result.navigation); req != nil {
				a.close()
				s.pendingNavigation = req
				// updateNavigation verifies the requested route and scope before reporting success.
			}
		}
	}
	interval := 2 * time.Second
	if a.running() || a.voice.cancel != nil {
		interval = 200 * time.Millisecond
	}
	a.nextRead = time.Now().Add(interval)
}

func (a *desktopAssistant) pollRuntime(s *shell) {
	selected, lease, request, stamp, version := a.selected, a.leaseID, a.requestID, a.leaseStamp, a.leaseVersion
	// Only the source visit that admitted the question can consume its one-shot
	// navigation intent. No persistent history can grant UI navigation.
	allowNavigation := a.open && stamp == s.trail.current().id && version == s.seenLedgerVersion && !s.assistantBlocked()
	pageContent := s.assistantPageContent()
	usageOpen, usageStamp := a.usageOpen, a.usageStamp
	captureReady := !a.captureDirty
	a.launch(func() assistantResult {
		result := a.readResult(selected)
		if a.runtime == nil || result.err || result.status.Epoch == "" {
			return result
		}
		if usageOpen && result.latest.ID != "" && assistantUsageStamp(result.latest) != usageStamp {
			a.readConversationUsage(&result)
		}
		// Deliver only host-owned, bounded presentation facts. Gio never
		// passes credential fields, drafts, app controls or raw UI events.
		if pending, err := a.runtime.PendingPageReads(a.ctx, result.status.Epoch); err == nil && captureReady {
			for _, q := range pending {
				content := pageContent
				content.CapturedAt = time.Now()
				_ = a.runtime.DeliverPageContent(a.ctx, result.status.Epoch, q.ID, content)
			}
		}
		if pending, err := a.runtime.PendingPageOperations(a.ctx, result.status.Epoch); err == nil && len(pending) > 0 {
			if operation, err := a.runtime.ClaimPageOperation(a.ctx, result.status.Epoch, pending[0].ID); err == nil {
				result.claimedPageOp = &assistantClaim{id: pending[0].ID, operation: operation, epoch: result.status.Epoch, revision: result.status.Revision}
			}
		}
		if allowNavigation && lease != "" && request != "" && result.selected == selected && result.latest.Navigation != nil && len(result.latest.Runs) > 0 {
			intent, run := result.latest.Navigation, result.latest.Runs[0]
			if run.State == "succeeded" && intent.RequestID == request && intent.LeaseID == lease && run.RequestID == request {
				result.navigationTried = true
				result.leaseStamp, result.leaseVersion = stamp, version
				target, err := a.runtime.ConsumeNavigation(a.ctx, result.status.Epoch, selected, intent.RunID, intent.ID, lease)
				if err == nil {
					result.navigation = &target
				}
			}
		}
		return result
	})
}

func (a *desktopAssistant) close() {
	a.cancelVoice()
	a.open, a.expanded, a.restoreFocus, a.renameOpen, a.deleteOpen = false, false, true, false, false
	a.name.Editor.SetText("")
	a.moreOpen, a.infoOpen = false, false
	a.overlay.Close()
	a.clearNavigation()
}

func (a *desktopAssistant) show(gtx layout.Context) {
	a.open, a.restoreFocus = true, false
	a.sheet = newAnalysisSheet()
	a.sheet.width, a.sheet.modal = 520, true
	a.nextRead = time.Time{}
	gtx.Execute(op.InvalidateCmd{})
}

const assistantHeaderLabelMinWidth = 680

func (a *desktopAssistant) headerTrigger(gtx layout.Context, view ui.View) layout.Dimensions {
	if a.restoreFocus && gtx.Enabled() {
		a.restoreFocus = false
		gtx.Execute(key.FocusCmd{Tag: &a.trigger})
	}
	if a.trigger.Clicked(gtx) {
		if a.open {
			a.close()
		} else {
			a.show(gtx)
		}
	}
	// At compact widths avoid competing with the existing page actions.
	title := view.Language.Text(i18n.AssistantTitle)
	if gtx.Constraints.Max.X < gtx.Dp(assistantHeaderLabelMinWidth) {
		title = ""
	}
	return view.ButtonOf(&a.trigger, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: title, Name: view.Language.Text(i18n.AssistantTitle), Icon: lucide.Sparkles, Toggle: true, Selected: a.open})(gtx)
}

func (a *desktopAssistant) layoutPanel(gtx layout.Context, view ui.View, s *shell) {
	if !a.open {
		return
	}
	view.Overlay = &a.overlay
	a.overlay.BeginFrame(gtx)
	if a.overlay.Trigger == nil {
		if a.sheet.dismissed(gtx, a.focusTargets()...) {
			a.close()
			gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	a.sheet.width = 520

	a.sheet.layoutPanel(gtx, view, view.Language.Text(i18n.AssistantTitle), func(gtx layout.Context, view ui.View) layout.Dimensions { return a.body(gtx, view, s) }, nil, true)
	a.overlay.Layout(gtx, view)
}

func (a *desktopAssistant) body(gtx layout.Context, v ui.View, s *shell) layout.Dimensions {
	l := v.Language
	text := func(id i18n.MessageID) layout.Widget {
		return v.Body(ui.TextCaption, l.Text(id), v.Colors.SecondaryInk)
	}
	button := func(c *widget.Clickable, id i18n.MessageID, enabled bool, action func()) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if !enabled {
				gtx = gtx.Disabled()
			}
			if c.Clicked(gtx) {
				action()
				gtx.Execute(op.InvalidateCmd{})
			}
			return v.ButtonOf(c, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: l.Text(id)})(gtx)
		}
	}
	busy := a.pending != nil
	ready := a.runtime != nil && a.loaded && a.status.Epoch != "" && a.status.Reason != "secure_runtime_unavailable"
	models := make([]ui.Choice, 0, len(a.status.Config.Models()))
	for _, id := range a.status.Config.Models() {
		models = append(models, ui.Choice{ID: id, Label: id})
	}
	conversations := make([]ui.Choice, 0, len(a.list))
	for _, c := range a.list {
		title := c.Title
		if title == "" {
			title = l.Text(i18n.AssistantUntitled)
		}
		conversations = append(conversations, ui.Choice{ID: c.ID, Label: title})
	}
	efforts := []ui.Choice{{ID: "", Label: l.Text(i18n.AssistantDefaultEffort)}}
	for _, id := range assistant.ReasoningEfforts(a.status.Selection.Model) {
		efforts = append(efforts, ui.Choice{ID: id, Label: l.Text(assistantEffortLabel(id))})
	}
	mode := assistantModeReadOnly
	if a.status.FullAccess {
		mode = assistantModeReadWrite
	}
	modeChoices := []ui.Choice{{ID: "readonly", Label: l.Text(i18n.AssistantReadOnly)}, {ID: "readwrite", Label: l.Text(i18n.AssistantReadWrite)}}
	picker := func(g layout.Context, v ui.View, selectField *ui.Select, id i18n.MessageID, choices []ui.Choice, selected, placeholder string, disabled bool, change func(string)) layout.Dimensions {
		selectField.Layout(g, v, ui.PickerField{Label: id, HideLabel: true, Origin: v.Origin, Disabled: disabled}, ui.SelectOptions{Items: choices, ValueLabel: placeholder}, selected, change)
		return layout.Dimensions{Size: image.Pt(g.Constraints.Max.X, g.Dp(ui.ControlDefault))}
	}
	iconButton := func(c *widget.Clickable, id i18n.MessageID, glyph ui.Glyph, variant ui.ButtonVariant, enabled bool, action func()) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			if !enabled {
				g = g.Disabled()
			}
			if c.Clicked(g) {
				action()
				g.Execute(op.InvalidateCmd{})
			}
			return v.ButtonOf(c, ui.ButtonSpec{Variant: variant, Size: ui.ButtonDefault, Name: l.Text(id), Icon: glyph})(g)
		}
	}
	openSettings := func() {
		a.close()
		s.pendingNavigation = &navigationRequest{target: navigationTarget{route: settingsRoute}, assistantSettings: true}
	}
	// The switcher is independent of the transcript and the pinned composer.
	header := func(g layout.Context, v ui.View) layout.Dimensions {
		return settingsFlow(g, v, 6, func(g layout.Context, v ui.View) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(6)}.Layout(g,
				layout.Flexed(1, func(g layout.Context) layout.Dimensions {
					placeholder := ""
					if a.selected == "" {
						placeholder = l.Text(i18n.AssistantConversations)
					}
					return picker(g, v, &a.conversation, i18n.AssistantConversation, conversations, a.selected, placeholder, !ready || busy || len(conversations) == 0, func(id string) {
						a.action(func(context.Context, assistant.Snapshot, string) (string, error) { return id, nil })
					})
				}),
				layout.Rigid(iconButton(&a.create, i18n.AssistantNewConversation, lucide.Plus, ui.ButtonOutline, ready && !busy, func() {
					a.action(func(ctx context.Context, status assistant.Snapshot, id string) (string, error) {
						c, e := a.runtime.Create(ctx, status.Epoch)
						return c.ID, e
					})
				})),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					if a.selected == "" && !a.moreOpen {
						return layout.Dimensions{}
					}
					return iconButton(&a.more, i18n.AssistantConversationActions, lucide.Ellipsis, ui.ButtonGhost, ready, func() { a.moreOpen = !a.moreOpen })(g)
				}),
			)
		}, func(g layout.Context, v ui.View) layout.Dimensions {
			if !a.moreOpen {
				return layout.Dimensions{}
			}
			controls := []layout.Widget{
				button(&a.rename, i18n.AssistantRename, !busy && a.selected != "" && !a.running(), func() {
					a.moreOpen, a.renameOpen, a.deleteOpen = false, true, false
					a.name.Editor.SetText(a.latest.Title)
				}),
				button(&a.remove, i18n.AssistantDelete, !busy && a.selected != "" && !a.running(), func() { a.moreOpen, a.deleteOpen, a.renameOpen = false, true, false }),
				button(&a.refresh, i18n.AssistantRefresh, !busy, a.read),
			}
			return ui.Wrap{Gap: ui.Space8}.Layout(g, len(controls), func(g layout.Context, i int) layout.Dimensions { return controls[i](g) })
		})
	}
	if a.deleteOpen {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(12)}.Layout(gtx, layout.Rigid(text(i18n.AssistantDeleteHelp)),
			layout.Rigid(button(&a.cancelDelete, i18n.FieldDismiss, true, func() { a.deleteOpen = false })),
			layout.Rigid(button(&a.confirmDelete, i18n.AssistantDelete, !busy, func() {
				a.deleteOpen = false
				a.action(func(ctx context.Context, status assistant.Snapshot, id string) (string, error) {
					return "", a.runtime.Delete(ctx, status.Epoch, id)
				})
			})))
	}
	if a.renameOpen {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(12)}.Layout(gtx, layout.Rigid(func(g layout.Context) layout.Dimensions {
			return a.name.Layout(g, v, ui.FieldOptions{Label: i18n.AssistantTitleField, MaxBytes: 120, Disabled: busy})
		}),
			layout.Rigid(button(&a.cancelName, i18n.FieldDismiss, true, func() { a.renameOpen = false; a.name.Editor.SetText("") })),
			layout.Rigid(button(&a.saveName, i18n.AssistantRename, !busy && strings.TrimSpace(a.name.Text()) != "", func() {
				name := a.name.Text()
				a.renameOpen = false
				a.name.Editor.SetText("")
				a.action(func(ctx context.Context, status assistant.Snapshot, id string) (string, error) {
					return id, a.runtime.Rename(ctx, status.Epoch, id, name)
				})
			})))
	}
	// A status notice has exactly one primary explanation, sourced from the
	// runtime snapshot rather than inferred from an empty model dropdown.
	notice := a.statusNotice()
	top := func(g layout.Context, v ui.View) layout.Dimensions {
		return settingsFlow(g, v, 8, header, func(g layout.Context, v ui.View) layout.Dimensions {
			if notice == i18n.NoMessage {
				return layout.Dimensions{}
			}
			return v.Surface(g, ui.SurfaceSpec{Fill: v.Colors.HoverSurface}, func(g layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(g, func(g layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(6)}.Layout(g,
						layout.Rigid(func(g layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Start, Gap: g.Dp(ui.Space8)}.Layout(g,
								layout.Rigid(func(g layout.Context) layout.Dimensions {
									return ui.LayoutGlyph(g, lucide.Info, 16, v.Colors.SecondaryInk)
								}),
								layout.Flexed(1, text(notice)))
						}),
						layout.Rigid(func(g layout.Context) layout.Dimensions {
							if notice == i18n.AssistantLoading {
								return layout.Dimensions{}
							}
							return button(&a.settings, i18n.AssistantOpenSettings, true, openSettings)(g)
						}))
				})
			})
		})
	}
	scroll := func(g layout.Context, v ui.View) layout.Dimensions {
		list := &a.sheet.list
		turns := append(slices.Clone(a.earlier), a.latest.Runs...)
		bounds := image.Rectangle{Min: v.Origin, Max: v.Origin.Add(g.Constraints.Max)}
		viewportHeight := g.Constraints.Max.Y
		a.overlay.ScrollOutsidePanel(g, list, bounds)
		dims := v.List(list).Layout(g, 1, func(g layout.Context, _ int) layout.Dimensions {
			rows := []func(layout.Context, ui.View) layout.Dimensions{}
			plain := func(w layout.Widget) func(layout.Context, ui.View) layout.Dimensions {
				return func(g layout.Context, _ ui.View) layout.Dimensions { return w(g) }
			}
			if a.err || a.reviewErr {
				msg := i18n.AssistantFailed
				if a.reviewErr {
					msg = i18n.AssistantReviewFailed
				}
				rows = append(rows, plain(text(msg)))
				if !a.moreOpen {
					rows = append(rows, plain(button(&a.refresh, i18n.AssistantRefresh, !busy, a.read)))
				}
			}
			if a.navigationNotice != i18n.NoMessage {
				rows = append(rows, plain(text(a.navigationNotice)))
			}
			if a.infoOpen {
				rows = append(rows, plain(text(i18n.AssistantPermissionHelp)), plain(text(i18n.AssistantPrivacy)))
				if a.voice.recorder != nil {
					rows = append(rows, plain(text(i18n.AssistantVoicePrivacy)))
				} else {
					rows = append(rows, plain(text(i18n.AssistantVoiceUnsupported)))
				}
			}
			if a.latest.Offset-len(a.earlier) > 0 {
				rows = append(rows, plain(button(&a.older, i18n.AssistantEarlier, !busy, a.loadEarlier)))
			}
			if len(turns) == 0 {
				rows = append(rows, func(g layout.Context, v ui.View) layout.Dimensions {
					if !a.infoOpen && !a.err && !a.reviewErr && a.navigationNotice == i18n.NoMessage {
						g.Constraints.Min.Y = min(g.Constraints.Max.Y, viewportHeight)
					}
					return layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
						g = ui.LimitWidth(g, 280)
						g.Constraints.Min.Y = 0
						return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: g.Dp(12)}.Layout(g,
							layout.Rigid(func(g layout.Context) layout.Dimensions {
								return v.IconTile(g, lucide.Sparkles, 48, ui.Mix(v.Colors.Surface, v.Colors.Category[0], 0.18), v.Colors.Category[0])
							}),
							layout.Rigid(func(g layout.Context) layout.Dimensions {
								label := v.TextLabelStyle(ui.TextBody, l.Text(i18n.AssistantEmpty), v.Colors.SecondaryInk)
								label.Alignment = giotext.Middle
								return label.Layout(g)
							}),
							layout.Rigid(func(g layout.Context) layout.Dimensions {
								if !a.status.Available {
									return layout.Dimensions{}
								}
								ids := []i18n.MessageID{i18n.AssistantSuggestPosition, i18n.AssistantSuggestChange, i18n.AssistantSuggestPage}
								return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(4)}.Layout(g,
									layout.Rigid(button(&a.suggestions[0], ids[0], !busy, func() { a.prompt.Editor.SetText(l.Text(ids[0])); a.prompt.Focus(g) })),
									layout.Rigid(button(&a.suggestions[1], ids[1], !busy, func() { a.prompt.Editor.SetText(l.Text(ids[1])); a.prompt.Focus(g) })),
									layout.Rigid(button(&a.suggestions[2], ids[2], !busy, func() { a.prompt.Editor.SetText(l.Text(ids[2])); a.prompt.Focus(g) })))
							}))
					})
				})
			}
			for _, turn := range turns {
				rows = append(rows, func(g layout.Context, v ui.View) layout.Dimensions { return a.turn(g, v, turn) })
			}
			if len(a.reviews) > 0 {
				rows = append(rows, func(g layout.Context, v ui.View) layout.Dimensions { return a.operationResults(g, v) })
			}
			if a.latest.ID != "" {
				rows = append(rows, func(g layout.Context, v ui.View) layout.Dimensions { return a.usageLayout(g, v) })
			}
			return settingsFlow(g, v.WithScrollAnchors(list), 10, rows...)
		})
		a.overlay.OffsetScrollAnchor(list, bounds)
		return dims
	}
	composer := func(g layout.Context, v ui.View) layout.Dimensions {
		return v.Card(g, func(g layout.Context) layout.Dimensions {
			pad := g.Dp(10)
			v.Origin = v.Origin.Add(image.Pt(pad, pad))
			return layout.UniformInset(10).Layout(g, func(g layout.Context) layout.Dimensions {
				return settingsFlow(g, v, 6,
					func(g layout.Context, v ui.View) layout.Dimensions {
						return a.prompt.Layout(g, v, ui.FieldOptions{AccessibleName: l.Text(i18n.AssistantPrompt), Hint: i18n.AssistantPromptHint, MaxBytes: assistant.MaxPromptBytes, HideByteCount: true, Height: 44, Disabled: busy || a.running() || !a.status.Available})
					},
					func(g layout.Context, v ui.View) layout.Dimensions {
						placeholder := ""
						if !a.enabledSelection() {
							placeholder = l.Text(i18n.AssistantChooseModel)
						}
						choose := func(g layout.Context, v ui.View) layout.Dimensions {
							return picker(g, v, &a.model, i18n.AssistantModel, models, a.status.Selection.Model, placeholder, !ready || busy || a.running() || len(models) == 0, func(id string) {
								a.action(func(ctx context.Context, s assistant.Snapshot, selected string) (string, error) {
									return selected, a.runtime.SelectModel(ctx, s.Epoch, s.Revision, assistant.ModelSelection{Model: id})
								})
							})
						}
						if !a.enabledSelection() || len(efforts) <= 1 {
							return choose(ui.LimitWidth(g, 220), v)
						}
						return (ui.Grid{MinColumn: 130, Gap: 6, MaxColumns: 2}).Layout(ui.LimitWidth(g, 376), v, 2, func(g layout.Context, v ui.View, i int) layout.Dimensions {
							if i == 0 {
								return choose(g, v)
							}
							return picker(g, v, &a.effort, i18n.AssistantEffort, efforts, a.status.Selection.ReasoningEffort, "", busy || a.running(), func(id string) {
								a.action(func(ctx context.Context, s assistant.Snapshot, selected string) (string, error) {
									return selected, a.runtime.SelectModel(ctx, s.Epoch, s.Revision, assistant.ModelSelection{Model: s.Selection.Model, ReasoningEffort: id})
								})
							})
						})
					},
					func(g layout.Context, v ui.View) layout.Dimensions {
						if !a.enabledSelection() && len(models) > 0 {
							return text(i18n.AssistantModelUnavailable)(g)
						}
						return layout.Dimensions{}
					},
					func(g layout.Context, v ui.View) layout.Dimensions {
						action := iconButton(&a.send, i18n.AssistantSend, lucide.ArrowRight, ui.ButtonPrimary, !busy && !a.err && !a.reviewErr && a.status.Available && a.enabledSelection() && strings.TrimSpace(a.prompt.Text()) != "" && len(a.prompt.Text()) <= assistant.MaxPromptBytes, func() { a.start(s.assistantPageSelection(), s.trail.current().id, s.seenLedgerVersion) })
						if a.running() {
							run := a.latest.Runs[0]
							action = iconButton(&a.stop, i18n.AssistantStop, lucide.X, ui.ButtonOutline, !busy, func() {
								a.action(func(ctx context.Context, state assistant.Snapshot, id string) (string, error) {
									return id, a.runtime.Cancel(ctx, state.Epoch, id, run.ID)
								})
							})
						}
						return layout.Flex{Gap: g.Dp(6), Alignment: layout.Middle}.Layout(g,
							layout.Rigid(func(g layout.Context) layout.Dimensions {
								return picker(ui.LimitWidth(g, 166), v, &a.permission, i18n.AssistantPermission, modeChoices, mode, "", busy || (!a.status.Available || a.running()) && !a.status.FullAccess, func(id string) {
									a.action(func(ctx context.Context, s assistant.Snapshot, selected string) (string, error) {
										return selected, a.runtime.SetFullAccess(ctx, s.Epoch, s.Revision, id == "readwrite")
									})
								})
							}),
							layout.Rigid(iconButton(&a.info, i18n.AssistantInformation, lucide.Info, ui.ButtonGhost, true, func() { a.infoOpen = !a.infoOpen })),
							layout.Flexed(1, func(g layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: image.Pt(g.Constraints.Max.X, 0)}
							}),
							layout.Rigid(func(g layout.Context) layout.Dimensions { return a.voiceControls(g, v) }), layout.Rigid(action))
					},
					func(g layout.Context, _ ui.View) layout.Dimensions {
						if a.status.FullAccess {
							return text(i18n.AssistantPermissionHelp)(g)
						}
						return layout.Dimensions{}
					})
			})
		})
	}
	// Lay out the composer once before reserving its measured height. Then
	// translate its popover anchor by the same offset as the recorded ops.
	size := gtx.Constraints.Max
	bottomCtx := gtx
	bottomCtx.Constraints.Min.Y = 0
	bottom := op.Record(gtx.Ops)
	cd := composer(bottomCtx, v)
	bottomCall := bottom.Stop()
	y := max(0, size.Y-cd.Size.Y)
	if trigger := a.overlay.Trigger; trigger == &a.model.Trigger || trigger == &a.effort.Trigger || trigger == &a.permission.Trigger {
		a.overlay.OffsetAnchor(trigger, image.Pt(0, y), image.Rectangle{Min: v.Origin, Max: v.Origin.Add(size)})
	}
	topCtx := gtx
	topCtx.Constraints.Min.Y = 0
	topCtx.Constraints.Max.Y = max(0, y)
	td := top(topCtx, v)
	topHeight := td.Size.Y + gtx.Dp(8)
	midHeight := max(0, y-topHeight-gtx.Dp(8))
	middle := gtx
	middle.Constraints = layout.Exact(image.Pt(size.X, midHeight))
	midView := v
	midView.Origin.Y += topHeight
	push := op.Offset(image.Pt(0, topHeight)).Push(gtx.Ops)
	scroll(middle, midView)
	push.Pop()
	push = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	bottomCall.Add(gtx.Ops)
	push.Pop()
	return layout.Dimensions{Size: size}
}

func (a *desktopAssistant) statusNotice() i18n.MessageID {
	switch {
	case a.runtime == nil || a.status.Reason == "secure_runtime_unavailable" || a.status.Reason == assistantRuntimeUnavailable:
		return i18n.AssistantUnavailable
	case !a.loaded:
		return i18n.AssistantLoading
	case a.status.Reason == "disabled":
		return i18n.AssistantDisabled
	case a.status.Reason == "credentials_unavailable" || len(a.status.Config.Models()) == 0:
		return i18n.AssistantSetup
	case !a.status.Available:
		return i18n.AssistantUnavailable
	case !a.enabledSelection():
		return i18n.AssistantModelUnavailable
	default:
		return i18n.NoMessage
	}
}

func (a *desktopAssistant) turn(gtx layout.Context, v ui.View, run assistant.Run) layout.Dimensions {
	l := v.Language
	body := run.Text
	tools := run.Tools
	status := i18n.NoMessage
	if assistantActive(run.State) {
		status = i18n.AssistantRunning
		if a.latest.Progress != nil && a.latest.Progress.RunID == run.ID {
			body = a.latest.Progress.Text
			tools = a.latest.Progress.Tools
		}
	} else if run.State == "cancelled" {
		status = i18n.AssistantCancelled
	} else if run.State != "succeeded" {
		status = i18n.AssistantRunFailed
	}
	return v.Card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{layout.Rigid(v.Body(ui.TextCaptionStrong, l.Text(i18n.AssistantYou), v.Colors.SecondaryInk)), layout.Rigid(v.Body(ui.TextBody, run.Prompt, v.Colors.Ink)), layout.Rigid(v.Body(ui.TextCaptionStrong, l.Text(i18n.AssistantTitle)+" · "+run.Model, v.Colors.SecondaryInk))}
			if status != i18n.NoMessage {
				rows = append(rows, layout.Rigid(v.Body(ui.TextCaption, l.Text(status), v.Colors.SecondaryInk)))
			}
			if body != "" {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return assistantAnswer(gtx, v, body) }))
			}
			if len(tools) > 0 {
				rows = append(rows, layout.Rigid(v.Body(ui.TextCaptionStrong, l.Text(i18n.AssistantTools), v.Colors.SecondaryInk)))
				for index, tool := range tools {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.toolDetail(gtx, v, run.ID, index, tool) }))
				}
			}
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx, rows...)
		})
	})
}

func (a *desktopAssistant) operationResults(gtx layout.Context, v ui.View) layout.Dimensions {
	rows := []layout.FlexChild{layout.Rigid(v.Body(ui.TextCaptionStrong, v.Language.Text(i18n.AssistantOperationResults), v.Colors.Ink))}
	for _, review := range a.reviews {
		label := review.Summary
		if label == "" {
			label = review.ToolName
		}
		rows = append(rows, layout.Rigid(v.Body(ui.TextCaption, fmt.Sprintf("%s · %s", label, v.Language.Text(assistantOperationLabel(review.State))), v.Colors.SecondaryInk)))
		if review.State == "unknown" || review.State == "pending" || review.State == "committing" || review.State == "needs_preview" {
			rows = append(rows, layout.Rigid(v.Body(ui.TextCaption, v.Language.Text(i18n.AssistantOperationUnknown), v.Colors.Ink)))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx, rows...)
}

func assistantEffortLabel(id string) i18n.MessageID {
	switch id {
	case "none":
		return i18n.AssistantEffortNone
	case "low":
		return i18n.AssistantEffortLow
	case "medium":
		return i18n.AssistantEffortMedium
	case "high":
		return i18n.AssistantEffortHigh
	case "xhigh":
		return i18n.AssistantEffortXHigh
	case "max":
		return i18n.AssistantEffortMax
	default:
		return i18n.AssistantDefaultEffort
	}
}

// The sheet uses existing Gio keyboard focus and confirmation semantics.
func (a *desktopAssistant) focusTargets() []event.Tag {
	targets := []event.Tag{&a.prompt.Editor, &a.name.Editor, &a.send, &a.stop, &a.settings, &a.refresh, &a.create, &a.rename, &a.remove, &a.saveName, &a.cancelName, &a.confirmDelete, &a.cancelDelete, &a.older, &a.expand, &a.conversation.Trigger, &a.model.Trigger, &a.effort.Trigger, &a.permission.Trigger, &a.voice.startButton, &a.voice.cancelButton, &a.usageButton, &a.more, &a.info, &a.suggestions[0], &a.suggestions[1], &a.suggestions[2]}
	for _, detail := range a.toolDetails {
		targets = append(targets, &detail.button)
	}
	return targets
}

// Wails uses a right-hand dock at wide widths; keep the page interactive and
// collapse to the existing modal sheet on compact widths. The draft and run
// controller are shared across both presentations.
func (a *desktopAssistant) dock(gtx layout.Context, view ui.View, s *shell) layout.Dimensions {
	width := min(gtx.Constraints.Max.X, gtx.Dp(480))
	if a.expanded {
		width = gtx.Constraints.Max.X
	} else {
		view.Origin = image.Pt(max(0, s.assistantWindowWidth-width), 0)
	}
	gtx.Constraints = layout.Exact(image.Pt(width, gtx.Constraints.Max.Y))
	view.Origin = view.Origin.Add(image.Pt(gtx.Dp(16), gtx.Dp(16)))
	view.Overlay = &a.overlay
	a.overlay.BeginFrame(gtx)
	if a.overlay.Trigger == nil && a.sheet.dismissed(gtx, a.focusTargets()...) {
		a.close()
		gtx.Execute(op.InvalidateCmd{})
	}
	return view.Card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var headerHeight int
			return (ui.Column{Gap: 12, MinFill: 160}).Layout(gtx,
				ui.Rigid(func(gtx layout.Context) layout.Dimensions {
					dims := layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(8)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return view.IconTile(gtx, lucide.Sparkles, 28, ui.Mix(view.Colors.Surface, view.Colors.Category[0], 0.18), view.Colors.Category[0])
						}),
						layout.Flexed(1, view.Body(ui.TextHeading, view.Language.Text(i18n.AssistantTitle), view.Colors.Ink)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							label := i18n.AssistantExpand
							if a.expanded {
								label = i18n.AssistantCollapse
							}
							if a.expand.Clicked(gtx) {
								a.expanded = !a.expanded
								gtx.Execute(op.InvalidateCmd{})
							}
							return view.ButtonOf(&a.expand, ui.ButtonSpec{Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Name: view.Language.Text(label), Icon: lucide.ArrowUpRight})(gtx)
						}),
						layout.Rigid(view.ButtonOf(&a.sheet.close, ui.ButtonSpec{Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Name: view.Language.Text(i18n.FieldDismiss), Icon: lucide.X})))
					headerHeight = dims.Size.Y
					return dims
				}), ui.Fill(func(gtx layout.Context) layout.Dimensions {
					view.Origin.Y += headerHeight + gtx.Dp(12)
					return a.body(gtx, view, s)
				}))
		})
	})
}
