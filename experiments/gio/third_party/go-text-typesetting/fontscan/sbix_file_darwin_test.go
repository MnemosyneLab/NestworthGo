// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package fontscan

import (
	"bytes"
	"log"
	"os"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
)

func TestSystemEmojiRetainsFileAndMatchesEager(t *testing.T) {
	const path = "/System/Library/Fonts/Apple Color Emoji.ttc"
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		t.Skip("macOS system emoji font unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var warnings bytes.Buffer
	lazy, err := loadFaceFile(file, Location{File: path}, log.New(&warnings, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Stat(); err != nil {
		t.Fatalf("system emoji face lost its source: %v (%s)", err, warnings.String())
	}
	loaders, err := ot.NewLoaders(file)
	if err != nil {
		t.Fatal(err)
	}
	eagerFont, err := font.NewFont(loaders[0])
	if err != nil {
		t.Fatal(err)
	}
	eager := font.NewFace(eagerFont)
	for _, ppem := range []uint16{16, 32, 64} {
		lazy.SetPpem(ppem, ppem)
		eager.SetPpem(ppem, ppem)
		gid, ok := lazy.NominalGlyph('💵')
		if !ok {
			t.Fatal("system emoji font has no dollar banknote glyph")
		}
		if eagerGID, ok := eager.NominalGlyph('💵'); !ok || eagerGID != gid {
			t.Fatalf("ppem %d: glyph ID differs", ppem)
		}
		a, aOK := lazy.GlyphDataBitmap(gid)
		b, bOK := eager.GlyphDataBitmap(gid)
		if !aOK || !bOK || a.Width != b.Width || a.Height != b.Height || a.Format != b.Format || !bytes.Equal(a.Data, b.Data) {
			t.Fatalf("ppem %d: bitmap differs (%v, %v), %s", ppem, aOK, bOK, warnings.String())
		}
		aExtents, aOK := lazy.GlyphExtents(gid)
		bExtents, bOK := eager.GlyphExtents(gid)
		if !aOK || !bOK || aExtents != bExtents || lazy.HorizontalAdvance(gid) != eager.HorizontalAdvance(gid) {
			t.Fatalf("ppem %d: glyph metrics differ", ppem)
		}
	}
	if warnings.Len() != 0 {
		t.Fatal(warnings.String())
	}
}
