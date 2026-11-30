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

type nativeDialogCallback struct {
	result   desktopDialogResult
	err      error
	detached bool
}

func decodeNativeDialogCallback(status int, path string) nativeDialogCallback {
	switch status {
	case 1:
		return nativeDialogCallback{result: desktopDialogResult{accepted: true, path: path}}
	case 0:
		return nativeDialogCallback{}
	case -2:
		return nativeDialogCallback{err: errNativeDialogUnavailable, detached: true}
	default:
		return nativeDialogCallback{err: errNativeDialogUnavailable}
	}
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
	if kind == dialogSave && extension != "" {
		// AppKit supplies the selected filter's required extension. Giving
		// NSSavePanel a name that already carries it can append it twice,
		// especially for the dynamic Nestworth backup type. Keep the .nestworth
		// part of the JSON export name; strip only the allowed final extension.
		suffix := "." + extension
		if strings.HasSuffix(strings.ToLower(filename), strings.ToLower(suffix)) {
			filename = filename[:len(filename)-len(suffix)]
		}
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
