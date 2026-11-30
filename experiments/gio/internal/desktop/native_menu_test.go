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
