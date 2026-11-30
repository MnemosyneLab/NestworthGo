package i18n

import (
	"strings"
	"testing"
)

func TestNativeMenuCatalogCoverage(t *testing.T) {
	const appName = "Nestworth Gio"
	english := NativeMenuLabels(English, appName)
	// This ordered contract is mirrored by the Darwin MenuLabel enum.
	if len(english) != 29 {
		t.Fatalf("menu labels = %d, want 29", len(english))
	}
	for _, language := range []Language{English, SimplifiedChinese, TraditionalChinese, Japanese} {
		labels := NativeMenuLabels(language, appName)
		if len(labels) != len(english) {
			t.Fatalf("%s labels = %d, want %d", language, len(labels), len(english))
		}
		for index, label := range labels {
			if strings.TrimSpace(label) == "" || strings.ContainsRune(label, '\n') {
				t.Errorf("%s menu label %d missing or invalid: %q", language, index, label)
			}
			if language != English && index != 0 && label == english[index] {
				t.Errorf("%s menu label %d left in English: %q", language, index, label)
			}
		}
		if labels[0] != appName || !strings.Contains(labels[1], appName) ||
			!strings.Contains(labels[3], appName) || !strings.Contains(labels[6], appName) {
			t.Errorf("%s loses fixed preview identity: %q", language, labels[:7])
		}
	}
}
