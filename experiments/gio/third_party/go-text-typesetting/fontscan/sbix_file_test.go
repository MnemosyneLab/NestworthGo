package fontscan

import (
	"errors"
	"io"
	"log"
	"os"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func TestOrdinaryFaceClosesFile(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "font")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(goregular.TTF); err != nil {
		file.Close()
		t.Fatal(err)
	}
	face, err := loadFaceFile(file, Location{File: file.Name()}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("ordinary font descriptor remains open: %v", err)
	}
	if gid, ok := face.NominalGlyph('A'); !ok || face.HorizontalAdvance(gid) == 0 {
		t.Fatal("ordinary face was unusable after closing")
	}
}
