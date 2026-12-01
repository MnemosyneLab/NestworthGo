package font

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/go-text/typesetting/font/opentype/tables"
)

func syntheticSbix(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	img.Set(0, 0, color.NRGBA{R: 255, B: 100, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	const strike, index = 12, 20
	size := strike + index + 8 + encoded.Len() + 10
	b := make([]byte, size)
	be := binary.BigEndian
	be.PutUint16(b, 1)
	be.PutUint32(b[4:], 1)
	be.PutUint32(b[8:], strike)
	be.PutUint16(b[strike:], 32)
	be.PutUint32(b[strike+4:], index)
	be.PutUint32(b[strike+8:], uint32(index+8+encoded.Len()))
	be.PutUint32(b[strike+12:], uint32(size-strike))
	be.PutUint32(b[strike+16:], uint32(size-strike))
	copy(b[strike+index+4:], "png ")
	copy(b[strike+index+8:], encoded.Bytes())
	copy(b[size-6:], "dupe")
	return b
}

func openSbix(reader io.ReaderAt, size int, report func(error)) *sbixSource {
	return &sbixSource{SectionReader: io.NewSectionReader(reader, 0, int64(size)), reportReadError: report}
}

func TestLazySbixMatchesEager(t *testing.T) {
	b := syntheticSbix(t)
	indexed, err := loadSbixIndex(openSbix(bytes.NewReader(b), len(b), nil), 3)
	if err != nil {
		t.Fatal(err)
	}
	eagerTable, _, err := tables.ParseSbix(b, 3)
	if err != nil {
		t.Fatal(err)
	}
	eager := newSbix(eagerTable)
	for _, gid := range []gID{0, 1, 2, 40} {
		want, wantErr := eager.glyphData(gid, 22, 22)
		got, gotErr := indexed.glyphData(gid, 22, 22)
		if (gotErr == nil) != (wantErr == nil) || got.Width != want.Width ||
			got.Height != want.Height || got.Format != want.Format || !bytes.Equal(got.Data, want.Data) {
			t.Fatalf("glyph %d mismatched, indexed %v, eager %v", gid, gotErr, wantErr)
		}
		if gid == 1 && (gotErr != nil || got.Width != 2 || got.Height != 3) {
			t.Fatalf("duplicate did not resolve to the bitmap: %v", gotErr)
		}
	}
}

func TestLazySbixRejectsBadIndex(t *testing.T) {
	for name, change := range map[string]func([]byte) []byte{
		"truncated header": func(b []byte) []byte { return b[:7] },
		"out of bounds strike": func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[8:], 1<<31)
			return b
		},
		"oversize count": func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[4:], 257)
			return b
		},
		"descending glyph": func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[24:], 20)
			return b
		},
		"short glyph": func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[20:], 21)
			return b
		},
		"glyph outside table": func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[28:], uint32(len(b)))
			return b
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := change(syntheticSbix(t))
			if _, err := loadSbixIndex(openSbix(bytes.NewReader(b), len(b), nil), 3); err == nil {
				t.Fatal("accepted a bad index")
			}
		})
	}
}

func TestLazySbixConcurrentReadAndTruncation(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "sbix")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b := syntheticSbix(t)
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
	var reports atomic.Int32
	source := openSbix(f, len(b), func(err error) {
		if !errors.Is(err, io.EOF) {
			t.Errorf("report did not preserve read error: %v", err)
		}
		reports.Add(1)
	})
	index, err := loadSbixIndex(source, 3)
	if err != nil {
		t.Fatal(err)
	}
	check := func(truncated bool) {
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := index.glyphData(1, 32, 32)
				if (!truncated && err != nil) || (truncated && !errors.Is(err, io.EOF)) {
					t.Errorf("truncated=%t, got %v", truncated, err)
				}
			}()
		}
		wg.Wait()
	}
	check(false)
	if err := f.Truncate(int64(len(b) - 1)); err != nil {
		t.Fatal(err)
	}
	check(true)
	if n := reports.Load(); n != 1 {
		t.Fatalf("reported read error %d times", n)
	}
}
