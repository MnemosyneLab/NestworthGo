package desktop

import (
	"strings"
	"sync"
	"sync/atomic"

	"gioui.org/app"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/preferences"
	"github.com/waltwang/nestworth-go/internal/version"
)

var nextNativeMenu atomic.Uint64
var nativeCloseOwners sync.Map  // token -> *nativeMenu, accessed from native callbacks
var nativeLanguage atomic.Value // i18n.Language, published by frame thread

func currentNativeLanguage() i18n.Language {
	if language := nativeLanguage.Load(); language != nil {
		return language.(i18n.Language)
	}
	return i18n.English
}

// PrepareNativeApplication installs the process-lifetime quit guard before
// Gio opens a window. Call from main before app.Main.
func PrepareNativeApplication() { prepareNativeApplication() }

type nativeMenu struct {
	token         uint64
	language      i18n.Language
	closed        chan struct{}
	closeObserved atomic.Bool
}

func newNativeMenu(_ *app.Window) *nativeMenu {
	menu := &nativeMenu{token: nextNativeMenu.Add(1)}
	if nativeWindowCloseNotification {
		menu.closed = make(chan struct{})
		nativeCloseOwners.Store(menu.token, menu)
	}
	menu.Language(i18n.Language(preferences.SystemLanguage()))
	return menu
}

func (m *nativeMenu) View(event app.ViewEvent) {
	view, ok := nativeMenuView(event)
	if ok {
		// A ViewEvent can reattach the same view to a different native
		// window. Let the AppKit owner check decide whether to rearm.
		attachNativeMenu(m.token, view)
	}
}

// Closed reports actual native window closure independently of Gio's
// view-deallocation-based DestroyEvent. It is nil on other platforms. The
// host still owns event draining and all storage shutdown.
func (m *nativeMenu) Closed() <-chan struct{} { return m.closed }

func reportNativeWindowClosed(token uint64) {
	value, ok := nativeCloseOwners.Load(token)
	if !ok {
		return
	}
	m := value.(*nativeMenu)
	if m.closeObserved.CompareAndSwap(false, true) {
		close(m.closed)
	}
}

func (m *nativeMenu) Close() {
	// Do not remove the application termination guard here. The owning
	// goroutine still needs to join its workers and close the database.
	nativeCloseOwners.Delete(m.token)
	detachNativeMenu(m.token)
}

func (m *nativeMenu) Language(language i18n.Language) {
	if language == m.language {
		return
	}
	m.language = language
	nativeLanguage.Store(language)
	labels := strings.Join(i18n.NativeMenuLabels(language, pilot.DisplayName), "\n")
	credits := language.Text(i18n.SettingsAboutDescription) + "\n\n" + language.Text(i18n.SettingsAboutLicense)
	publishNativeMenu(labels, pilot.DisplayName, version.Version, version.Build, credits)
}
