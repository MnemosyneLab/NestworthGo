package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/wailsapi/native"
)

func TestNativeFileDialogRequestAndCancellation(t *testing.T) {
	for _, language := range []i18n.Language{i18n.English, i18n.SimplifiedChinese, i18n.TraditionalChinese, i18n.Japanese} {
		t.Run(string(language), func(t *testing.T) {
			var request desktopDialogRequest
			var calls int
			selection := filepath.Join(t.TempDir(), "Synthetic backup.nestworth-backup")
			dialogs := &nativeDialogs{
				language: func() i18n.Language { calls++; return language },
				prompt: func(r desktopDialogRequest) (desktopDialogResult, error) {
					request = r
					// Even a spurious path in a cancelled response cannot be
					// forwarded to the shared backup/recovery service.
					return desktopDialogResult{path: selection, accepted: false}, nil
				},
			}
			path, err := dialogs.SaveFile(native.BackupTitle, "Synthetic.nestworth-backup", native.BackupFilter, "*.nestworth-backup")
			if err != nil || path != "" {
				t.Fatalf("cancellation = %q, %v", path, err)
			}
			if request.kind != dialogSave || request.file != "Synthetic" ||
				request.ext != "nestworth-backup" || request.title == "" || request.accept == "" || request.cancel == "" || calls != 1 {
				t.Fatalf("request = %+v, language lookups = %d", request, calls)
			}
			dialogs.prompt = func(r desktopDialogRequest) (desktopDialogResult, error) {
				request = r
				return desktopDialogResult{path: selection, accepted: true}, nil
			}
			path, err = dialogs.OpenFile(native.RestoreTitle, native.BackupFilter, "*.nestworth-backup")
			if err != nil || path != selection || request.kind != dialogOpen || request.file != "" || calls != 2 {
				t.Fatalf("backup selection = %q, %v, request %+v, language lookups %d", path, err, request, calls)
			}
			approved, err := dialogs.ConfirmReplace("Synthetic.nestworth-backup")
			if err != nil || !approved || request.kind != dialogReplace || request.title == "" || request.message == "" || request.accept == request.cancel || calls != 3 {
				t.Fatalf("replace = %v, %v, request %+v, language lookups %d", approved, err, request, calls)
			}
		})
	}
}

func TestNativeSaveDialogPrefillUsesRequiredExtensionOnce(t *testing.T) {
	for _, test := range []struct {
		title, name, filter, pattern, stem, extension string
	}{
		{native.BackupTitle, "Nestworth Backup 2026-11-30 15-23.nestworth-backup", native.BackupFilter, "*.nestworth-backup", "Nestworth Backup 2026-11-30 15-23", "nestworth-backup"},
		{native.ExportTitle, "Nestworth.nestworth.json", native.ExportFilter, "*.json", "Nestworth.nestworth", "json"},
		{native.ExportTitle, "Synthetic.JSON", native.ExportFilter, "*.json", "Synthetic", "json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			selection := filepath.Join(t.TempDir(), test.stem+"."+test.extension)
			dialogs := &nativeDialogs{
				language: func() i18n.Language { return i18n.English },
				prompt: func(r desktopDialogRequest) (desktopDialogResult, error) {
					if r.kind != dialogSave || r.file != test.stem || r.ext != test.extension {
						t.Fatalf("save prefill or allowed type changed: %+v", r)
					}
					// Simulate the native panel applying its required type.
					return desktopDialogResult{path: selection, accepted: true}, nil
				},
			}
			got, err := dialogs.SaveFile(test.title, test.name, test.filter, test.pattern)
			if err != nil || got != selection {
				t.Fatalf("selected path must be preserved for shared normalization: %q, %v", got, err)
			}
		})
	}
}

func TestNativeDialogCompletionLostFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.nestworth-backup")
	detached := decodeNativeDialogCallback(-2, path)
	if !detached.detached || !errors.Is(detached.err, errNativeDialogUnavailable) || detached.result.accepted || detached.result.path != "" {
		t.Fatalf("detached completion became accepted: %+v", detached)
	}
	cancelled := decodeNativeDialogCallback(0, path)
	if cancelled.err != nil || cancelled.detached || cancelled.result.accepted || cancelled.result.path != "" {
		t.Fatalf("cancellation changed: %+v", cancelled)
	}
	approved := decodeNativeDialogCallback(1, path)
	if approved.err != nil || approved.detached || !approved.result.accepted || approved.result.path != path {
		t.Fatalf("original approval changed: %+v", approved)
	}
}

func TestNativeDialogFallbackOnlyForOwnedDetachedSheet(t *testing.T) {
	raw, err := os.ReadFile("native_menu_darwin.m")
	if err != nil {
		t.Fatal(err)
	}
	_, guard, ok := strings.Cut(string(raw), "static void watchDialogEnd(")
	if !ok {
		t.Fatal("missing native sheet-end fallback")
	}
	guard, _, ok = strings.Cut(guard, "static void cancelAttachedChildren(")
	token := strings.Index(guard, "if (activeDialogToken != token) return;")
	live := strings.Index(guard, "if (sheet && (owner.attachedSheet == sheet || sheet.isVisible)) return;")
	fail := strings.Index(guard, "finishDialog(token, -2, nil);")
	if !ok || !strings.Contains(guard, "NSWindowDidEndSheetNotification object:parent") || token < 0 || live <= token || fail <= live {
		t.Fatal("detached picker fallback must wait for original owner's sheet end, then check token and actual detachment before failing")
	}
}

func TestNativeDialogFailureIsNotCancellation(t *testing.T) {
	dialogs := &nativeDialogs{
		language: func() i18n.Language { return i18n.English },
		prompt: func(desktopDialogRequest) (desktopDialogResult, error) {
			return desktopDialogResult{}, errNativeDialogUnavailable
		},
	}
	if path, err := dialogs.OpenFile(native.RestoreTitle, native.BackupFilter, "*.nestworth-backup"); path != "" || !errors.Is(err, errNativeDialogUnavailable) {
		t.Fatalf("backend failure = %q, %v", path, err)
	}
	if approved, err := dialogs.ConfirmReplace("Synthetic.json"); approved || !errors.Is(err, errNativeDialogUnavailable) {
		t.Fatalf("replace failure = %v, %v", approved, err)
	}
	dialogs.prompt = func(desktopDialogRequest) (desktopDialogResult, error) {
		t.Fatal("unsupported multi-pattern filter must be rejected before prompting")
		return desktopDialogResult{}, nil
	}
	if _, err := dialogs.OpenFile(native.RestoreTitle, native.BackupFilter, "*.zip;*.nestworth-backup"); !errors.Is(err, errNativeDialogUnavailable) {
		t.Fatalf("filter failure = %v", err)
	}
	dialogs.prompt = func(desktopDialogRequest) (desktopDialogResult, error) {
		return desktopDialogResult{accepted: true, path: "relative-path"}, nil
	}
	if path, err := dialogs.SaveFile(native.BackupTitle, "Synthetic.json", native.ExportFilter, "*.json"); path != "" || !errors.Is(err, errNativeDialogUnavailable) {
		t.Fatalf("relative selected path accepted: %q, %v", path, err)
	}
}
