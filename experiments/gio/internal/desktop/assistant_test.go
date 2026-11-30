package desktop

import (
	"context"
	"encoding/json"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aicredentials"
	"github.com/waltwang/nestworth-go/internal/infrastructure/aistate"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type gioAssistantEngine struct {
	complete func(context.Context, string) (assistant.Completion, error)
}

func (e gioAssistantEngine) Complete(ctx context.Context, _ []byte, prompt string) (assistant.Completion, error) {
	return e.complete(ctx, prompt)
}
func (gioAssistantEngine) Close() {}

type gioAssistantReviewProvider struct{}

func (gioAssistantReviewProvider) AcquireReview(context.Context, string) (assistant.ReviewSession, error) {
	return nil, assistant.ErrUnavailable
}

type gioAssistantFixture struct {
	db             *sqlite.DB
	directory      string
	calls          atomic.Int32
	transcriptions atomic.Int32
}

func newGioAssistantFixture(t *testing.T) *gioAssistantFixture {
	t.Helper()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "synthetic.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &gioAssistantFixture{db: db, directory: filepath.Join(root, "assistant-private")}
}
func (f *gioAssistantFixture) open(t *testing.T, complete func(context.Context, string) (assistant.Completion, error)) *assistant.Runtime {
	t.Helper()
	store, err := aistate.Open(f.directory, "synthetic-gio-assistant")
	if err != nil {
		t.Fatal(err)
	}
	if complete == nil {
		complete = func(_ context.Context, prompt string) (assistant.Completion, error) {
			return assistant.Completion{Text: "Synthetic answer: " + prompt, History: []byte("synthetic provider history")}, nil
		}
	}
	r, err := assistant.NewRuntime(assistant.Options{Ledger: "synthetic-gio-assistant", Store: store, Reviews: gioAssistantReviewProvider{}, Credentials: aicredentials.New(sqlite.NewConfigurationRepository(f.db)), Validate: func(ctx context.Context) bool { return ctx.Err() == nil }, Factory: func(_ context.Context, _ assistant.ModelConfig, key []byte, _ string) (assistant.Engine, error) {
		if string(key) != "synthetic-assistant-key" {
			return nil, assistant.ErrUnavailable
		}
		f.calls.Add(1)
		return gioAssistantEngine{complete: complete}, nil
	}, Transcriber: func(_ context.Context, key, audio []byte, format string) (string, error) {
		if string(key) != "synthetic-assistant-key" || string(audio) != "synthetic audio" || format != "wav" {
			return "", assistant.ErrUnavailable
		}
		f.transcriptions.Add(1)
		return "Synthetic transcription", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func enableGioAssistant(t *testing.T, r *assistant.Runtime) {
	t.Helper()
	snapshot := r.Snapshot()
	if err := r.SetCredential(t.Context(), snapshot.Epoch, []byte("synthetic-assistant-key")); err != nil {
		t.Fatal(err)
	}
	snapshot = r.Snapshot()
	if err := r.Configure(t.Context(), snapshot.Epoch, snapshot.Revision, assistant.ModelConfig{Provider: "openai-responses", Model: "gpt-6-sol", Enabled: true, EnabledModels: []string{"gpt-6-sol"}}); err != nil {
		t.Fatal(err)
	}
}
func waitGioAssistant(t *testing.T, h *previewHarness, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		h.frame()
		if condition() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("assistant state did not settle: %+v", h.shell.assistantPanel.status)
}

func TestGioAssistantHeaderSettingsAndChatReopen(t *testing.T) {
	fixture := newGioAssistantFixture(t)
	runtime := fixture.open(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h := newShellHarness(t)
	h.size = image.Pt(1450, 950)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.attachAssistant(ctx, runtime, nil)
	panel := h.shell.assistantPanel
	defer func() { cancel(); panel.workers.Wait(); _ = runtime.Close() }()
	h.frame()
	h.click("AI Assistant", false)
	waitGioAssistant(t, h, func() bool { return panel.open && panel.loaded && panel.pending == nil })
	if fixture.calls.Load() != 0 || panel.status.Available {
		t.Fatal("opening assistant called provider or activated runtime")
	}
	h.click("Open AI Settings", false)
	h.frame()
	if h.shell.activeRoute() != settingsRoute || h.shell.settingsPage.active != settingsAgent {
		t.Fatalf("AI settings link: %s/%v", h.shell.activeRoute(), h.shell.settingsPage.active)
	}
	enableGioAssistant(t, runtime)
	// The same normal header entry reconnects after explicit desktop setup.
	h.click("AI Assistant", false)
	waitGioAssistant(t, h, func() bool { return panel.open && panel.status.Available && panel.pending == nil })
	panel.prompt.Editor.SetText("Read the synthetic balance")
	h.frame()
	h.click("Send", false)
	waitGioAssistant(t, h, func() bool {
		return len(panel.latest.Runs) > 0 && panel.latest.Runs[0].State == "succeeded" && panel.pending == nil
	})
	if fixture.calls.Load() != 1 || panel.prompt.Text() != "" || panel.latest.Runs[0].Text != "Synthetic answer: Read the synthetic balance" {
		t.Fatalf("unexpected chat result or duplicate request: %d %+v", fixture.calls.Load(), panel.latest.Runs)
	}
	conversation := panel.latest.ID
	panel.close()
	cancel()
	panel.workers.Wait()
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := fixture.open(t, nil)
	defer reopened.Close()
	s := reopened.Snapshot()
	if !s.Available || s.FullAccess || s.Epoch == panel.status.Epoch {
		t.Fatal("reopen lost setup or reused permission epoch")
	}
	stored, err := reopened.Inspect(t.Context(), s.Epoch, conversation)
	if err != nil || len(stored.Runs) != 1 || stored.Runs[0].Text != "Synthetic answer: Read the synthetic balance" || fixture.calls.Load() != 1 {
		t.Fatalf("reopen unexpectedly called provider or lost history: %+v %v", stored, err)
	}
}

func TestGioAssistantCancelAndCompactDraft(t *testing.T) {
	fixture := newGioAssistantFixture(t)
	entered := make(chan struct{})
	runtime := fixture.open(t, func(ctx context.Context, _ string) (assistant.Completion, error) {
		close(entered)
		<-ctx.Done()
		return assistant.Completion{}, ctx.Err()
	})
	defer runtime.Close()
	enableGioAssistant(t, runtime)
	h := newShellHarness(t)
	h.size = image.Pt(665, 480)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.attachAssistant(t.Context(), runtime, nil)
	panel := h.shell.assistantPanel
	defer panel.workers.Wait()
	h.frame()
	panel.trigger.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool { return panel.status.Available && panel.pending == nil })
	panel.prompt.Editor.SetText("Synthetic draft")
	panel.close()
	h.frame()
	panel.trigger.Click()
	h.frame()
	if panel.prompt.Text() != "Synthetic draft" {
		t.Fatal("compact close reopened with lost draft")
	}
	waitGioAssistant(t, h, func() bool { return panel.pending == nil && panel.status.Available })
	// The same composer sends on the compact sheet; no background page action.
	panel.send.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool { return panel.running() && panel.pending == nil })
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("fake engine not reached")
	}
	panel.stop.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool {
		return len(panel.latest.Runs) > 0 && panel.latest.Runs[0].State == "cancelled" && panel.pending == nil
	})
	if fixture.calls.Load() != 1 {
		t.Fatal("cancel replayed model call")
	}
}

type gioFakeVoice struct{}

func (gioFakeVoice) record(ctx context.Context, stop <-chan struct{}, state func(i18n.MessageID)) ([]byte, int, error) {
	state(i18n.AssistantVoiceRecording)
	select {
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	case <-stop:
		return []byte("synthetic audio"), 2000, nil
	}
}
func TestGioAssistantVoiceAppendsDraftWithoutSending(t *testing.T) {
	fixture := newGioAssistantFixture(t)
	runtime := fixture.open(t, nil)
	defer runtime.Close()
	enableGioAssistant(t, runtime)
	h := newShellHarness(t)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.size = image.Pt(1400, 920)
	h.shell.attachAssistant(t.Context(), runtime, nil)
	panel := h.shell.assistantPanel
	panel.voice.recorder = gioFakeVoice{}
	defer panel.workers.Wait()
	panel.trigger.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool { return panel.status.Available && panel.pending == nil })
	panel.prompt.Editor.SetText("Existing draft")
	panel.startVoice()
	waitGioAssistant(t, h, func() bool { return panel.voice.state == i18n.AssistantVoiceRecording })
	panel.prompt.Editor.SetText("Edited while recording")
	close(panel.voice.stop)
	panel.voice.stop = nil
	waitGioAssistant(t, h, func() bool {
		return panel.voice.cancel == nil && panel.prompt.Text() == "Edited while recording Synthetic transcription"
	})
	if fixture.calls.Load() != 0 || fixture.transcriptions.Load() != 1 {
		t.Fatal("transcription started chat or replayed")
	}
	panel.startVoice()
	waitGioAssistant(t, h, func() bool { return panel.voice.state == i18n.AssistantVoiceRecording })
	panel.close()
	h.frame()
	panel.workers.Wait()
	if fixture.transcriptions.Load() != 1 {
		t.Fatal("closing panel sent audio")
	}
}

func TestGioAssistantAuditedPageTabOperation(t *testing.T) {
	fixture := newGioAssistantFixture(t)
	runtime := fixture.open(t, func(ctx context.Context, _ string) (assistant.Completion, error) {
		reader := assistant.CurrentPageReader(ctx)
		operator := assistant.CurrentPageOperator(ctx)
		raw, err := reader(ctx, json.RawMessage(`{"limit":64}`))
		if err != nil {
			return assistant.Completion{}, err
		}
		var capture struct {
			SnapshotID string               `json:"snapshotId"`
			Nodes      []assistant.PageNode `json:"nodes"`
		}
		if jsoncodec.Unmarshal(raw, &capture) != nil {
			return assistant.Completion{}, assistant.ErrUnavailable
		}
		ref := ""
		for _, n := range capture.Nodes {
			if n.Name == i18n.English.Text(i18n.ReturnTrend) && n.Effect == "presentation" {
				ref = n.TargetRef
			}
		}
		if ref == "" {
			return assistant.Completion{}, assistant.ErrUnavailable
		}
		args, _ := jsoncodec.Marshal(map[string]any{"snapshotId": capture.SnapshotID, "actions": []map[string]string{{"targetRef": ref, "action": "activate"}}})
		result, err := operator(ctx, args)
		if err != nil || !strings.Contains(string(result), `"state":"dispatched"`) {
			return assistant.Completion{}, assistant.ErrUnavailable
		}
		return assistant.Completion{Text: "Synthetic tab changed", History: []byte("synthetic history")}, nil
	})
	defer runtime.Close()
	enableGioAssistant(t, runtime)
	page := &returnAnalysisPage{ctx: t.Context(), clock: time.Now}
	h := newShellHarnessWithPages(t, ledgerPages{returns: page})
	h.size = image.Pt(1450, 950)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.trail = newNavigationTrail(returnAnalysisRoute)
	h.shell.attachAssistant(t.Context(), runtime, nil)
	panel := h.shell.assistantPanel
	defer panel.workers.Wait()
	panel.trigger.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool { return panel.status.Available && panel.pending == nil && len(panel.pageControls) > 0 })
	panel.prompt.Editor.SetText("Switch to trend")
	panel.send.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool {
		return len(panel.latest.Runs) > 0 && !assistantActive(panel.latest.Runs[0].State) && panel.pending == nil
	})
	if panel.latest.Runs[0].State != "succeeded" || page.tab != returnTrendTab || panel.status.FullAccess {
		t.Fatalf("audited read-only tab not applied: %+v tab=%v", panel.latest.Runs, page.tab)
	}
	// Same displayed visit has a stable cursor; credentials/settings remain
	// outside the capture contract, even if a stale prior capture exists.
	h.shell.trail = newNavigationTrail(settingsRoute)
	h.frame()
	if content := h.shell.assistantPageContent(); content.Page != "unsupported" || len(content.Nodes) > 0 {
		t.Fatal("settings page was exposed")
	}
}

func TestGioAssistantPermissionSelectionAndReopen(t *testing.T) {
	fixture := newGioAssistantFixture(t)
	var readOnly, full atomic.Bool
	runtime := fixture.open(t, func(ctx context.Context, prompt string) (assistant.Completion, error) {
		if prompt == "Synthetic read" {
			readOnly.Store(assistant.CurrentFullHandler(ctx) == nil)
		} else {
			full.Store(assistant.CurrentFullHandler(ctx) != nil)
		}
		return assistant.Completion{Text: "Synthetic permission result", History: []byte("synthetic provider state")}, nil
	})
	enableGioAssistant(t, runtime)
	h := newShellHarness(t)
	h.size = image.Pt(1450, 950)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.shell.attachAssistant(t.Context(), runtime, nil)
	a := h.shell.assistantPanel
	h.frame()
	a.trigger.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool { return a.status.Available && a.pending == nil })
	if a.status.FullAccess {
		t.Fatal("assistant started in read-write mode")
	}
	a.prompt.Editor.SetText("Synthetic read")
	h.frame()
	a.send.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool {
		return len(a.latest.Runs) > 0 && a.latest.Runs[0].State == "succeeded" && a.pending == nil
	})
	a.permission.Trigger.Click()
	h.frame()
	h.click("Read & Write", false)
	waitGioAssistant(t, h, func() bool { return a.status.FullAccess && a.pending == nil })
	a.prompt.Editor.SetText("Synthetic full")
	h.frame()
	a.send.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool {
		return a.latest.RunCount == 2 && a.latest.Runs[0].State == "succeeded" && a.pending == nil
	})
	if !readOnly.Load() || !full.Load() {
		t.Fatal("explicit UI permission not reflected in run authority")
	}
	a.close()
	a.workers.Wait()
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := fixture.open(t, nil)
	defer reopened.Close()
	if reopened.Snapshot().FullAccess {
		t.Fatal("read-write permission survived process restart")
	}
}

func TestGioAssistantCaptureOmitsEditableValues(t *testing.T) {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 100))}
	var editor widget.Editor
	editor.SetText("Synthetic private draft canary")
	_, elements := accessibility.CapturePage(gtx, func(gtx layout.Context) layout.Dimensions {
		return accessibility.Editor(gtx, &editor, "Draft", "", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(100, 30)} })
	})
	if len(elements) == 0 {
		t.Fatal("capture did not observe field")
	}
	for _, node := range elements {
		if strings.Contains(node.Value, "canary") || strings.Contains(node.Name, "canary") {
			t.Fatal("unsubmitted editor value in assistant capture")
		}
	}
}

// Exercise the shared backend page claim on the actual Ledger record entry and
// draft, not a replacement UI stub. The final confirmation stays human-only.
func TestGioAssistantFullLedgerDraftPreviewAndCancel(t *testing.T) {
	app, session := openBankFixture(t, createFixtureRoot(t))
	defer session.Close()
	before, err := app.ListActivityPage(t.Context(), domain.ActivityQuery{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	fixture := &gioAssistantFixture{db: session.DB, directory: filepath.Join(t.TempDir(), "assistant-private")}
	var readOnlyProtected, confirmProtected atomic.Bool
	runtime := fixture.open(t, func(ctx context.Context, prompt string) (assistant.Completion, error) {
		reader, operator := assistant.CurrentPageReader(ctx), assistant.CurrentPageOperator(ctx)
		type observation struct {
			SnapshotID string               `json:"snapshotId"`
			Nodes      []assistant.PageNode `json:"nodes"`
		}
		observe := func(label, action string) (observation, assistant.PageNode, error) {
			var latest observation
			for range 20 {
				raw, e := reader(ctx, json.RawMessage(`{"limit":64}`))
				if e != nil {
					return observation{}, assistant.PageNode{}, e
				}
				var page observation
				if e = jsoncodec.Unmarshal(raw, &page); e != nil {
					return page, assistant.PageNode{}, e
				}
				latest = page
				for _, n := range page.Nodes {
					if n.Name == label && (action == "" || slices.Contains(n.Actions, action)) {
						return page, n, nil
					}
				}
				if ctx.Err() != nil {
					return page, assistant.PageNode{}, ctx.Err()
				}
			}
			t.Logf("no mounted %q with action %q; matching observed nodes: %v", label, action, slices.DeleteFunc(slices.Clone(latest.Nodes), func(n assistant.PageNode) bool { return n.Name != label }))
			return observation{}, assistant.PageNode{}, assistant.ErrUnavailable
		}
		act := func(label, action, value string) error {
			page, node, e := observe(label, action)
			if e != nil {
				return e
			}
			if node.TargetRef == "" || node.Effect == "presentation" {
				t.Logf("unexpected non-Full target: %v", node)
				return assistant.ErrUnavailable
			}
			step := map[string]any{"targetRef": node.TargetRef, "action": action}
			if action == "set_value" {
				step["value"] = value
			}
			if action == "select_option" {
				for _, candidate := range page.Nodes {
					if candidate.Parent == node.ID && strings.Contains(candidate.Name, value) {
						step["optionRef"] = candidate.TargetRef
						break
					}
				}
				if step["optionRef"] == nil {
					t.Logf("mounted picker has no requested option %q: %v", value, slices.DeleteFunc(slices.Clone(page.Nodes), func(n assistant.PageNode) bool { return n.Parent != node.ID }))
					return assistant.ErrUnavailable
				}
			}
			args, _ := jsoncodec.Marshal(map[string]any{"snapshotId": page.SnapshotID, "actions": []map[string]any{step}})
			raw, e := operator(ctx, args)
			if e != nil || !strings.Contains(string(raw), `"state":"dispatched"`) {
				t.Logf("draft operation %s: %s %v", label, raw, e)
				return assistant.ErrUnavailable
			}
			return nil
		}
		if prompt == "Synthetic read-only draft check" {
			page, _, e := observe(i18n.English.Text(i18n.HistoryRecordChange), "")
			if e != nil {
				return assistant.Completion{}, e
			}
			readOnlyProtected.Store(!slices.ContainsFunc(page.Nodes, func(n assistant.PageNode) bool {
				return n.Name == i18n.English.Text(i18n.HistoryRecordChange) && (n.TargetRef != "" || len(n.Actions) > 0)
			}))
		} else {
			for _, step := range [][3]string{{i18n.English.Text(i18n.HistoryRecordChange), "activate", ""}, {"Receiving account", "select_option", "Harbor Checking"}, {i18n.English.Text(i18n.ContributionAmount), "set_value", "1.23"}, {i18n.English.Text(i18n.ContributionPreview), "activate", ""}} {
				if e := act(step[0], step[1], step[2]); e != nil {
					t.Logf("failed step %v", step)
					return assistant.Completion{}, e
				}
			}
			page, _, e := observe(i18n.English.Text(i18n.ContributionConfirm), "")
			if e != nil {
				return assistant.Completion{}, e
			}
			confirmProtected.Store(!slices.ContainsFunc(page.Nodes, func(n assistant.PageNode) bool {
				return n.Name == i18n.English.Text(i18n.ContributionConfirm) && (n.TargetRef != "" || len(n.Actions) > 0)
			}))
		}
		return assistant.Completion{Text: "Synthetic draft inspected", History: []byte("synthetic provider state")}, nil
	})
	defer runtime.Close()
	enableGioAssistant(t, runtime)
	cash, page, h, finish := cashMovementHarness(t, app)
	h.size = image.Pt(1450, 950)
	h.shell.attachAssistant(t.Context(), runtime, nil)
	a := h.shell.assistantPanel
	defer a.workers.Wait()
	h.frame()
	a.trigger.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool { return a.status.Available && a.pending == nil })
	a.prompt.Editor.SetText("Synthetic read-only draft check")
	h.frame()
	a.send.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool {
		return len(a.latest.Runs) > 0 && !assistantActive(a.latest.Runs[0].State) && a.pending == nil
	})
	if a.latest.Runs[0].State != "succeeded" || !readOnlyProtected.Load() || page.record.open {
		t.Fatal("read-only assistant gained Ledger draft control")
	}
	status := runtime.Snapshot()
	if err := runtime.SetFullAccess(t.Context(), status.Epoch, status.Revision, true); err != nil {
		t.Fatal(err)
	}
	a.read()
	waitGioAssistant(t, h, func() bool { return a.status.FullAccess && a.pending == nil })
	a.prompt.Editor.SetText("Synthetic full draft")
	h.frame()
	a.send.Click()
	h.frame()
	waitGioAssistant(t, h, func() bool {
		return a.latest.RunCount == 2 && !assistantActive(a.latest.Runs[0].State) && a.pending == nil
	})
	if a.latest.Runs[0].State != "succeeded" || !confirmProtected.Load() || cash.draft == nil || cash.draft.review == nil {
		t.Fatalf("Full draft failed or confirmation exposed: %+v", a.latest.Runs)
	}
	cash.draft.cancel.Click()
	finish()
	after, err := app.ListActivityPage(t.Context(), domain.ActivityQuery{Limit: 50})
	if err != nil || len(before.Activities) != len(after.Activities) || page.record.open || cash.draft != nil {
		t.Fatal("preview/cancel wrote or retained draft")
	}
}

func TestAssistantStatusNoticeAndExpandedDraft(t *testing.T) {
	fixture := newGioAssistantFixture(t)
	r := fixture.open(t, nil)
	defer r.Close()
	h := newShellHarness(t)
	h.size = image.Pt(1280, 800)
	h.shell.attachAssistant(t.Context(), r, nil)
	a := h.shell.assistantPanel
	defer a.workers.Wait()
	h.frame()
	a.trigger.Click()
	waitGioAssistant(t, h, func() bool { return a.open && a.loaded && a.pending == nil })
	if msg := a.statusNotice(); msg != i18n.AssistantSetup && msg != i18n.AssistantDisabled {
		t.Fatalf("unexpected initial status %v", msg)
	}
	enableGioAssistant(t, r)
	a.nextRead = time.Time{}
	waitGioAssistant(t, h, func() bool { return a.status.Available && a.pending == nil })
	if a.statusNotice() != i18n.NoMessage {
		t.Fatal("configured assistant incorrectly shows a notice")
	}
	a.prompt.Editor.SetText("Synthetic draft across presentation changes")
	h.frame()
	a.expand.Click()
	h.frame()
	if !a.expanded || a.prompt.Text() != "Synthetic draft across presentation changes" {
		t.Fatal("expanded draft lost")
	}
	h.size = image.Pt(900, 680)
	h.frame()
	if !a.open || a.prompt.Text() != "Synthetic draft across presentation changes" {
		t.Fatal("compact draft lost")
	}
	h.size = image.Pt(1280, 800)
	h.frame()
	a.expand.Click()
	h.frame()
	if a.expanded || a.prompt.Text() != "Synthetic draft across presentation changes" {
		t.Fatal("collapse lost draft")
	}
	if fixture.calls.Load() != 0 {
		t.Fatal("layout triggered provider")
	}
}
