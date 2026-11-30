package desktop

import (
	"errors"
	"path/filepath"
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
			if request.kind != dialogSave || request.file != "Synthetic.nestworth-backup" ||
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
