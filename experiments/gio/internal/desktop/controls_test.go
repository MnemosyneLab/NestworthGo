package desktop

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/settings"
)

type previewHarness struct {
	t       *testing.T
	shell   *shell
	preview *componentPreview
	router  input.Router
	ops     op.Ops
	now     time.Time
	size    image.Point
	drawn   image.Point
	// scale is the pixel density used by frame; zero means one pixel per dp.
	scale  float32
	locale system.Locale
}

func newShellHarness(t *testing.T) *previewHarness {
	return newShellHarnessWithPages(t, ledgerPages{})
}

func newShellHarnessWithPages(t *testing.T, pages ledgerPages) *previewHarness {
	t.Helper()
	if pages.prefs == nil {
		pages.prefs = newTestPreferenceState(t)
	}
	brand := image.NewRGBA(image.Rect(0, 0, 1, 1))
	return &previewHarness{t: t, shell: newShell(brand, brand, pages), size: image.Pt(1120, 840), now: time.Unix(1, 0)}
}

// installControlFixture mounts the synthetic form in the test shell's Directory
// slot so interaction tests can navigate to it with real sidebar and history controls.
func (h *previewHarness) installControlFixture() *componentPreview {
	h.preview = newComponentPreview()
	h.shell.routes[directoryRoute].body = h.preview.layout
	return h.preview
}

func newPreviewHarness(t *testing.T) *previewHarness {
	t.Helper()
	h := newShellHarness(t)
	h.installControlFixture()
	h.shell.trail = newNavigationTrail(directoryRoute)
	h.shell.prefs.saved.Language = settings.LanguageEnglish
	h.frame()
	return h
}

func (h *previewHarness) frame() {
	h.drawn = h.size
	h.ops.Reset()
	h.now = h.now.Add(time.Second / 60)
	h.shell.layout(layout.Context{
		Ops: &h.ops, Source: h.router.Source(), Now: h.now,
		Metric: h.metric(), Locale: h.locale, Constraints: layout.Exact(h.size),
	})
	h.shell.settingsPage.backup.completeFrame(func() { h.router.Frame(&h.ops) }, nil, nil)
}

func (h *previewHarness) metric() unit.Metric {
	scale := h.scale
	if scale == 0 {
		scale = 1
	}
	return unit.Metric{PxPerDp: scale, PxPerSp: scale}
}

func (h *previewHarness) click(label string, field bool) {
	h.t.Helper()
	bounds := h.revealed(label, field)
	h.clickAt(bounds.Min.Add(bounds.Max).Div(2))
}

func (h *previewHarness) assertTitlebarAction(label string) {
	h.t.Helper()
	bounds := semanticBounds(h.t, &h.router, label, false)
	if bounds.Empty() || bounds.Min.X < h.shell.chrome.split || bounds.Min.Y < 0 || bounds.Max.Y > h.shell.chrome.height {
		h.t.Fatalf("%q is outside the titlebar: %v", label, bounds)
	}
}

// revealed returns a control's bounds after scrolling the page when the control
// is page content that lies below the window or under the page header, so a
// click lands where a person could reach it. Header, sidebar and dialog
// controls are never scrolled, and a page that fits the window stays put.
func (h *previewHarness) revealed(label string, field bool) image.Rectangle {
	h.t.Helper()
	if h.drawn != h.size {
		h.frame()
	}
	top, bottom := headerHeight+8, h.size.Y
	hidden := func(bounds image.Rectangle) bool {
		return bounds.Max.Y > bottom || bounds.Min.Y < top
	}
	bounds := semanticBounds(h.t, &h.router, label, field)
	center := h.shell.chrome.height / 2
	if h.shell.titlebar.active {
		center = h.shell.chrome.center
	}
	inHeader := !field && absTitlebarPixel(bounds.Min.Y+bounds.Dy()/2-center) <= 1 &&
		bounds.Min.Y >= 0 && bounds.Max.Y <= h.shell.chrome.height
	// The record sheet owns its own scroll list. When a control in that
	// list is below the viewport, scroll inside the drawer rather than
	// returning an offscreen coordinate or moving the background page.
	recordSheet := h.shell.historyRecordOpen() && h.shell.historyPage != nil &&
		bounds.Min.X >= h.size.X-int(h.shell.historyPage.record.sheet.width)
	if recordSheet {
		top, bottom = 68, h.size.Y-16
	}
	if inHeader || !hidden(bounds) || !recordSheet && !h.inPage(label, field) {
		return bounds
	}
	for range 40 {
		delta := float32(100)
		if bounds.Min.Y < top {
			delta = -100
		}
		scrollX := h.size.X / 2
		if recordSheet {
			scrollX = h.size.X - int(h.shell.historyPage.record.sheet.width)/2
		}
		centre := f32.Pt(float32(scrollX), float32(h.size.Y/2))
		h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: centre, Scroll: f32.Pt(0, delta)})
		h.frame()
		moved := semanticBounds(h.t, &h.router, label, field)
		if !hidden(moved) || moved == bounds {
			// Either the control is reachable now or the page cannot scroll
			// further, as for a dialog; the click then goes where it is.
			return moved
		}
		bounds = moved
	}
	return bounds
}

// inPage reports whether the control belongs to the page content, which is the
// semantic subtree with the most nodes.
func (h *previewHarness) inPage(label string, field bool) bool {
	var count func(node input.SemanticNode) int
	count = func(node input.SemanticNode) int {
		total := 1
		for _, child := range node.Children {
			total += count(child)
		}
		return total
	}
	var hasLabel func(node input.SemanticNode) bool
	hasLabel = func(node input.SemanticNode) bool {
		if node.Desc.Label == label {
			return true
		}
		return slices.ContainsFunc(node.Children, hasLabel)
	}
	var matches func(node input.SemanticNode) bool
	matches = func(node input.SemanticNode) bool {
		if (field && node.Desc.Description == label) || (!field && (node.Desc.Class == semantic.Button || node.Desc.Class == semantic.CheckBox) && hasLabel(node)) {
			return true
		}
		return slices.ContainsFunc(node.Children, matches)
	}
	var page input.SemanticNode
	best := 0
	for _, node := range h.router.AppendSemantics(nil) {
		if n := count(node); n > best {
			page, best = node, n
		}
	}
	return best > 0 && matches(page)
}

func (h *previewHarness) clickAt(point image.Point) {
	pos := f32.Pt(float32(point.X), float32(point.Y))
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos})
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	h.frame()
}

func (h *previewHarness) press(name key.Name) {
	h.router.Queue(key.Event{Name: name, State: key.Press})
	h.frame()
	h.router.Queue(key.Event{Name: name, State: key.Release})
	h.frame()
}

func (h *previewHarness) focused(tag event.Tag) {
	h.t.Helper()
	if !h.router.Source().Focused(tag) {
		h.t.Fatalf("expected keyboard focus on %T", tag)
	}
}

func TestPreviewTextSearchAndExplicitSubmission(t *testing.T) {
	h := newPreviewHarness(t)
	p := h.preview
	h.click("Submit sample", false)
	if p.submissions != 0 || p.nameProblem(p.name.Text()) != i18n.PreviewNameRequired {
		t.Fatal("an empty institution name was accepted")
	}
	h.focused(&p.name.Editor)

	// Simulate toolkit events to cover editor routing, independently of native IME.
	h.router.Queue(key.EditEvent{Text: "ni"}, key.CompositionEvent{Start: 0, End: 2})
	h.frame()
	h.press(key.NameReturn)
	h.router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: 2}, Text: "你"}, key.CompositionEvent{Start: -1, End: -1})
	h.frame()
	if p.name.Text() != "你" || p.submissions != 0 {
		t.Fatalf("composition changed form submission or text: %q, %d", p.name.Text(), p.submissions)
	}

	overBudget := strings.Repeat("字", institutionNameBudget/3+1)
	h.router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: 1}, Text: overBudget})
	h.frame()
	h.click("Submit sample", false)
	if p.name.Text() != overBudget || p.submissions != 0 {
		t.Fatal("byte validation truncated or accepted an over-budget draft")
	}
	h.router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: p.name.Editor.Len()}, Text: "Harbor Bank"})
	h.frame()

	h.click("Search institutions", true)
	h.router.Queue(key.EditEvent{Text: "Harbor"})
	h.frame()
	h.press(key.NameReturn)
	if p.query != "Harbor" || p.submissions != 0 {
		t.Fatalf("unexpected search or submission: %q, %d", p.query, p.submissions)
	}
	h.router.MoveFocus(key.FocusForward)
	h.frame()
	h.focused(&p.search.Clear)
	h.press(key.NameReturn)
	if p.query != "" || p.search.Field.Text() != "" {
		t.Fatal("the clear button did not report the empty query")
	}
	h.focused(&p.search.Field.Editor)

	h.click("Submit sample", false)
	if p.submissions != 1 || p.submittedName != "Harbor Bank" {
		t.Fatalf("explicit submit did not commit the sample draft: %d, %q", p.submissions, p.submittedName)
	}

	h.click("Read-only example", true)
	h.focused(&p.readOnly.Editor)
	h.router.Queue(key.EditEvent{Text: "replacement"})
	h.frame()
	if p.readOnly.Text() != "Harbor Bank" {
		t.Fatal("the read-only field accepted an edit")
	}
	h.click("Disabled example", true)
	if h.router.Source().Focused(&p.disabled.Editor) {
		t.Fatal("the disabled field received focus")
	}
}

func TestPreviewPopoverFollowsAnchorAndRestoresFocus(t *testing.T) {
	h := newPreviewHarness(t)
	// The responsive form puts its footer too low at the default height for
	// the full popover to fit below it. Give the starting window room for it.
	h.size.Y = 1000
	h.frame()
	host := &h.shell.overlay
	anchor := &h.preview.info
	assertAnchor := func() {
		t.Helper()
		button := semanticBounds(t, &h.router, "About this form", false)
		if host.Trigger != anchor || host.Anchor != button {
			t.Fatalf("popover anchor %v does not follow the footer button %v", host.Anchor, button)
		}
	}
	h.click("About this form", false)
	h.focused(&host.Dismiss)
	assertAnchor()
	initial := host.Panel
	if initial.Empty() || initial.Min.Y <= host.Anchor.Max.Y {
		t.Fatalf("popover should open below the footer trigger in the tall window: panel %v, trigger %v", initial, host.Anchor)
	}

	h.size.Y = 840
	h.frame()
	assertAnchor()
	h.focused(&host.Dismiss)
	if host.Panel.Empty() || host.Panel.Max.Y >= host.Anchor.Min.Y {
		t.Fatalf("popover should flip above the footer when it no longer fits below: panel %v, trigger %v", host.Panel, host.Anchor)
	}
	above := host.Panel

	// The picker and action rows scroll with the page, so keep them in view.
	h.size = image.Pt(700, 460)
	h.preview.scroll.ScrollToEnd = true
	h.frame()
	assertAnchor()
	h.focused(&host.Dismiss)
	window := image.Rectangle{Max: h.size}
	if host.Panel.Empty() || !host.Panel.In(window) || host.Panel == above || host.Panel.Max.Y >= host.Anchor.Min.Y {
		t.Fatalf("popover should follow its scrolled trigger in the short window: panel %v, trigger %v", host.Panel, host.Anchor)
	}
	h.clickAt(host.Panel.Min.Add(image.Pt(18, 14)))
	if host.Trigger != anchor {
		t.Fatal("a press inside the panel dismissed it")
	}
	h.press(key.NameEscape)
	if host.Trigger != nil {
		t.Fatal("Escape did not dismiss the popover")
	}
	h.focused(anchor)

	h.press(key.NameReturn)
	h.focused(&host.Dismiss)
	h.click("Submit sample", false)
	if host.Trigger != nil || h.preview.checkName {
		t.Fatal("the outside press failed to close the popover or activated the covered button")
	}
	h.focused(anchor)

	h.press(key.NameReturn)
	h.focused(&host.Dismiss)
	h.router.Queue(input.SystemEvent{Event: key.Event{Name: key.NameTab, State: key.Press, Modifiers: key.ModShift}})
	h.frame()
	if host.Trigger != nil {
		t.Fatal("Shift-Tab did not dismiss the popover")
	}
	h.focused(anchor)

	h.press(key.NameReturn)
	h.focused(&host.Dismiss)
	h.click("Close", false)
	if host.Trigger != nil {
		t.Fatal("the close button failed to dismiss the popover")
	}
	h.focused(anchor)

	h.press(key.NameReturn)
	h.shell.trail = newNavigationTrail(overviewRoute)
	h.frame()
	if host.Trigger != nil || h.router.Source().Focused(anchor) {
		t.Fatal("removing the trigger left the popover or its focus active")
	}
}
