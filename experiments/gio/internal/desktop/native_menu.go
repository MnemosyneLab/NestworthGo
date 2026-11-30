package desktop

import (
	"strings"
	"sync/atomic"

	"gioui.org/app"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/preferences"
	"github.com/waltwang/nestworth-go/internal/version"
)

var nextNativeMenu atomic.Uint64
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
	token    uint64
	view     uintptr
	language i18n.Language
}

func newNativeMenu(_ *app.Window) *nativeMenu {
	menu := &nativeMenu{token: nextNativeMenu.Add(1)}
	menu.Language(i18n.Language(preferences.SystemLanguage()))
	return menu
}

func (m *nativeMenu) View(event app.ViewEvent) {
	view, ok := nativeMenuView(event)
	if !ok || view == m.view {
		return
	}
	m.view = view
	attachNativeMenu(m.token, view)
}

func (m *nativeMenu) Close() {
	// Do not remove the application termination guard here. The owning
	// goroutine still needs to join its workers and close the database.
	detachNativeMenu(m.token)
	m.view = 0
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
