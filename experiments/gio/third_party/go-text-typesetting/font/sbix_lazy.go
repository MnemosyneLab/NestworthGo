// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"encoding/binary"
	"fmt"
	"io"
	"sync"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// The offset index and encoded glyphs have distinct lifetimes. Reading a glyph
// gives the caller owned bytes without pinning the rest of the font file.
type sbixStrike struct {
	tables.Strike
	source  *sbixSource
	base    int64
	offsets []uint32
}

type sbixSource struct {
	*io.SectionReader
	reportReadError func(error)
	reportOnce      sync.Once
}

func (s *sbixSource) readGlyph(dst []byte, offset int64) error {
	if _, err := s.ReadAt(dst, offset); err != nil {
		err = fmt.Errorf("reading sbix glyph at offset %d: %w", offset, err)
		if s.reportReadError != nil {
			s.reportOnce.Do(func() { s.reportReadError(err) })
		}
		return err
	}
	return nil
}

const maxSbixGlyphBytes = 16 << 20

func loadSbixIndex(source *sbixSource, numGlyphs int) (sbix, error) {
	var header [8]byte
	if _, err := source.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	count := int64(binary.BigEndian.Uint32(header[4:]))
	if count == 0 || count > 256 || 8+count*4 > source.Size() {
		return nil, fmt.Errorf("invalid sbix strike count %d", count)
	}
	// maxp stores a uint16 glyph count. Bound both the per-strike index
	// and the combined index before allocating anything based on counts.
	if numGlyphs < 0 || numGlyphs > 65535 || int64(numGlyphs+1)*4*count > 16<<20 {
		return nil, fmt.Errorf("invalid sbix glyph count %d for %d strikes", numGlyphs, count)
	}
	directory := make([]byte, count*4)
	if _, err := source.ReadAt(directory, 8); err != nil {
		return nil, err
	}
	strikes := make(sbix, count)
	index := make([]byte, 4+(numGlyphs+1)*4)
	haveStrike := false
	for i := range strikes {
		offset := int64(binary.BigEndian.Uint32(directory[i*4:]))
		if offset == 0 {
			continue
		}
		end := source.Size()
		for j := range strikes {
			next := int64(binary.BigEndian.Uint32(directory[j*4:]))
			if next > offset && next < end {
				end = next
			}
		}
		if offset < 8+count*4 || end-offset < int64(len(index)) {
			return nil, fmt.Errorf("invalid sbix strike offset %d", offset)
		}
		if _, err := source.ReadAt(index, offset); err != nil {
			return nil, err
		}
		s := &strikes[i]
		s.Ppem = binary.BigEndian.Uint16(index)
		s.Ppi = binary.BigEndian.Uint16(index[2:])
		s.source, s.base = source, offset
		s.offsets = make([]uint32, numGlyphs+1)
		for j := range s.offsets {
			off := binary.BigEndian.Uint32(index[4+j*4:])
			if int64(off) < int64(len(index)) || int64(off) > end-offset {
				return nil, fmt.Errorf("invalid sbix glyph offset %d", off)
			}
			if j != 0 {
				prev := s.offsets[j-1]
				if off < prev || (off != prev && (off-prev < 8 || off-prev > maxSbixGlyphBytes)) {
					return nil, fmt.Errorf("invalid sbix glyph interval [%d,%d)", prev, off)
				}
			}
			s.offsets[j] = off
		}
		haveStrike = true
	}
	if !haveStrike {
		return nil, fmt.Errorf("empty sbix strike directory")
	}
	return strikes, nil
}

func (s *sbixStrike) glyph(g gID) (tables.BitmapGlyphData, error) {
	if s.source == nil {
		if int(g) >= len(s.GlyphDatas) {
			return tables.BitmapGlyphData{}, nil
		}
		return s.GlyphDatas[g], nil
	}
	i := int(g)
	if i+1 >= len(s.offsets) {
		return tables.BitmapGlyphData{}, nil
	}
	start, end := s.offsets[i], s.offsets[i+1]
	size := end - start
	if size == 0 {
		return tables.BitmapGlyphData{}, nil
	}
	var header [8]byte
	if err := s.source.readGlyph(header[:], s.base+int64(start)); err != nil {
		return tables.BitmapGlyphData{}, err
	}
	kind := ot.Tag(binary.BigEndian.Uint32(header[4:]))
	payloadLength := size - 8
	if kind == dupe {
		if payloadLength < 2 {
			return tables.BitmapGlyphData{}, nil
		}
		payloadLength = 2
	}
	data := make([]byte, payloadLength)
	if err := s.source.readGlyph(data, s.base+int64(start)+8); err != nil {
		return tables.BitmapGlyphData{}, err
	}
	return tables.BitmapGlyphData{
		OriginOffsetX: int16(binary.BigEndian.Uint16(header[:])),
		OriginOffsetY: int16(binary.BigEndian.Uint16(header[2:])),
		GraphicType:   kind,
		Data:          data,
	}, nil
}
