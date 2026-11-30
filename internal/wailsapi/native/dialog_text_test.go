package native

import (
	"fmt"
	"strings"
	"testing"

	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestSharedDialogLabelsCoverEffectiveLanguages(t *testing.T) {
	keys := []string{BackupTitle, ExportTitle, RestoreTitle, BackupFilter, ExportFilter, DialogSave, DialogOpen, DialogReplaceTitle, DialogReplaceMessage, DialogReplace, DialogCancel}
	for _, language := range []settings.Language{settings.LanguageEnglish, settings.LanguageZhCN, settings.LanguageZhTW, settings.LanguageJa} {
		for _, key := range keys {
			if text := DialogText(key, language); text == key || strings.TrimSpace(text) == "" {
				t.Errorf("%s dialog label %q missing", language, key)
			}
		}
		message := fmt.Sprintf(DialogText(DialogReplaceMessage, language), "Synthetic.json")
		if !strings.Contains(message, "Synthetic.json") || strings.Contains(message, "%!") {
			t.Errorf("%s replace message = %q", language, message)
		}
	}
}
