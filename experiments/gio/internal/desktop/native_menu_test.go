package desktop

import (
	"os"
	"strings"
	"testing"
)

// This is a source contract check, not a substitute for native macOS QA.
// The Gio/AppKit callback cannot be exercised by the cloud Linux harness.
func TestNativeProgrammaticCloseQueuesOwnedWindow(t *testing.T) {
	raw, err := os.ReadFile("native_menu_darwin.m")
	if err != nil {
		t.Fatal(err)
	}
	_, request, ok := strings.Cut(string(raw), "void nestworthRequestNativeClose(")
	if !ok {
		t.Fatal("missing queued native close")
	}
	request, _, ok = strings.Cut(request, "void nestworthDetachNativeMenu(")
	async := strings.Index(request, "dispatch_async(dispatch_get_main_queue()")
	owner := strings.Index(request, "if (mainViewToken != token || !mainView) return;")
	quit := strings.Index(request, "quitRequested = YES;")
	closeWindow := strings.Index(request, "closeOwningWindow();")
	if !ok || async < 0 || owner <= async || quit <= owner || closeWindow <= quit ||
		strings.Contains(request, "performClose:") || strings.Contains(request, "[NSApp terminate:") {
		t.Fatal("programmatic close must asynchronously verify its owner and reuse the ordinary sheet-aware window close")
	}
	_, closePath, ok := strings.Cut(string(raw), "static void closeOwningWindow(void)")
	if !ok {
		t.Fatal("missing shared native close")
	}
	closePath, _, ok = strings.Cut(closePath, "@interface NestworthApplicationDelegate")
	if !ok || !strings.Contains(closePath, "if (ownerToken != mainViewToken || window != mainView.window) return;") ||
		!strings.Contains(closePath, "if (ownerToken == mainViewToken && owner && owner == mainView.window && !owner.attachedSheet)") ||
		!strings.Contains(closePath, "performClose:nil") {
		t.Fatal("queued and sheet-deferred closes must preserve the owning window and normal window delegate")
	}
}

// Native callbacks may arrive after the Go owner has left or while another
// window has been created. Only the registered matching owner can terminate.
func TestNativeWindowCloseSignalCorrelatesOwner(t *testing.T) {
	first := &nativeMenu{token: nextNativeMenu.Add(1), closed: make(chan struct{})}
	second := &nativeMenu{token: nextNativeMenu.Add(1), closed: make(chan struct{})}
	nativeCloseOwners.Store(first.token, first)
	nativeCloseOwners.Store(second.token, second)
	t.Cleanup(func() {
		nativeCloseOwners.Delete(first.token)
		nativeCloseOwners.Delete(second.token)
	})
	isClosed := func(m *nativeMenu) bool {
		select {
		case <-m.Closed():
			return true
		default:
			return false
		}
	}
	reportNativeWindowClosed(0)
	if isClosed(first) || isClosed(second) {
		t.Fatal("unregistered callback signaled an owning window")
	}
	reportNativeWindowClosed(first.token)
	reportNativeWindowClosed(first.token)
	if !isClosed(first) || isClosed(second) {
		t.Fatal("matching callback must signal once, without affecting the other owner")
	}
	nativeCloseOwners.Delete(second.token)
	reportNativeWindowClosed(second.token)
	if isClosed(second) {
		t.Fatal("late callback affected the retired owner")
	}
	if (&nativeMenu{}).Closed() != nil {
		t.Fatal("unsupported platform must have no synthetic close channel")
	}
}

func TestNativeWindowCloseObservesOnlyActualOwningWindow(t *testing.T) {
	raw, err := os.ReadFile("native_menu_darwin.m")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	_, observer, ok := strings.Cut(source, "static void observeCloseOwner(")
	if !ok {
		t.Fatal("missing owning-window close observer")
	}
	observer, _, ok = strings.Cut(observer, "static void closeOwningWindow(")
	notified := strings.Index(observer, "addObserverForName:NSWindowWillCloseNotification object:nil")
	verified := strings.Index(observer, "note.object != owner || observedCloseWindow != owner")
	latched := strings.Index(observer, "ownerCloseObserved = YES;")
	deferred := strings.Index(observer, "dispatch_async(dispatch_get_main_queue()")
	generation := strings.Index(observer, "if (token == mainViewToken && generation == ownerCloseGeneration && ownerCloseObserved)")
	callback := strings.Index(observer, "nestworthNativeWindowClosed(token);")
	if !ok || !strings.Contains(observer, "__weak NSWindow *expectedWindow = window;") ||
		notified < 0 || verified <= notified || latched <= verified || deferred <= latched || generation <= deferred || callback <= generation {
		t.Fatal("only actual owner notification may latch the async, generation-scoped close signal")
	}
	_, attachment, ok := strings.Cut(source, "void nestworthAttachNativeMenu(")
	attachment, _, end := strings.Cut(attachment, "void nestworthRequestNativeClose(")
	if !ok || !end || !strings.Contains(attachment, "if (token != mainViewToken) retireCloseOwner();") ||
		!strings.Contains(attachment, "if (view) observeCloseOwner(view.window);") {
		t.Fatal("view detachment must preserve the latched close; new owners must be tracked")
	}
	_, detach, ok := strings.Cut(source, "void nestworthDetachNativeMenu(")
	detach, _, end = strings.Cut(detach, "void nestworthPromptNativeDialog(")
	if !ok || !end || !strings.Contains(detach, "if (mainViewToken != token) return;") ||
		!strings.Contains(detach, "retireCloseOwner();") {
		t.Fatal("owner detach must retire its own notification observer")
	}
}
