package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/wailsapi/native"
)

// All data/restore validation and file writes belong to the shared service.
// At this edge, a declined or cancelled panel is exactly an empty selection.
type desktopDialogKind int

const (
	dialogSave desktopDialogKind = iota
	dialogOpen
	dialogReplace
)

type desktopDialogRequest struct {
	kind                      desktopDialogKind
	title, message, file, ext string
	accept, cancel            string
}

type desktopDialogResult struct {
	path     string
	accepted bool
}

type nativeDialogs struct {
	language func() i18n.Language
	prompt   func(desktopDialogRequest) (desktopDialogResult, error)
}

var errNativeDialogUnavailable = native.ErrDialogUnavailable
var _ native.Dialogs = (*nativeDialogs)(nil)

// newNativeDialogs is safe to use from a background UI worker. On macOS the
// prompt is queued on the AppKit thread and returns after sheet completion.
func newNativeDialogs(language func() i18n.Language) native.Dialogs {
	return &nativeDialogs{language: language, prompt: promptNativeDialog}
}

func (d *nativeDialogs) texts() func(string) string {
	language := currentNativeLanguage()
	if d.language != nil {
		language = d.language()
	}
	return func(key string) string { return native.DialogText(key, settings.Language(language)) }
}

func (d *nativeDialogs) SaveFile(title, filename, _ string, pattern string) (string, error) {
	return d.fileDialog(dialogSave, title, filename, pattern, native.DialogSave)
}

func (d *nativeDialogs) OpenFile(title, _ string, pattern string) (string, error) {
	return d.fileDialog(dialogOpen, title, "", pattern, native.DialogOpen)
}

func (d *nativeDialogs) fileDialog(kind desktopDialogKind, title, filename, pattern, accept string) (string, error) {
	// The shared data/recovery adapters ask for one literal extension:
	// *.nestworth-backup or *.json. Do not quietly ignore a new filter.
	extension := strings.TrimPrefix(pattern, "*.")
	if pattern != "" && (extension == pattern || extension == "" || strings.ContainsAny(extension, "/\\*?;[]")) {
		return "", errNativeDialogUnavailable
	}
	text := d.texts()
	result, err := d.prompt(desktopDialogRequest{
		kind: kind, title: text(title), message: text(title), file: filename,
		ext: extension, accept: text(accept), cancel: text(native.DialogCancel),
	})
	if err != nil || !result.accepted {
		return "", err
	}
	if !filepath.IsAbs(result.path) {
		return "", errNativeDialogUnavailable
	}
	return result.path, nil
}

func (d *nativeDialogs) ConfirmReplace(fileName string) (bool, error) {
	text := d.texts()
	result, err := d.prompt(desktopDialogRequest{kind: dialogReplace,
		title: text(native.DialogReplaceTitle), message: fmt.Sprintf(text(native.DialogReplaceMessage), fileName),
		accept: text(native.DialogReplace), cancel: text(native.DialogCancel),
	})
	return result.accepted && err == nil, err
}
