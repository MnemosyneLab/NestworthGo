// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"testing"
	"time"

	"gioui.org/gpu/internal/driver"
)

type testMaskTexture struct {
	driver.Texture
	releases int
	done     chan struct{}
}

func (t *testMaskTexture) Release() {
	t.releases++
	if t.done != nil {
		close(t.done)
	}
}

type testMaskDevice struct {
	driver.Device
	size    image.Point
	created int
}

func (d *testMaskDevice) Caps() driver.Caps {
	return driver.Caps{MaxTextureSize: 8192}
}

func (d *testMaskDevice) NewTexture(_ driver.TextureFormat, width, height int, _, _ driver.TextureFilter, _ driver.BufferBinding) (driver.Texture, error) {
	d.size = image.Pt(width, height)
	d.created++
	return new(testMaskTexture), nil
}

func TestMaskAtlasKeepsHeadroomWithinLimits(t *testing.T) {
	for _, test := range []struct{ requested, want image.Point }{
		{image.Pt(0, 1), image.Pt(1, 1)},
		{image.Pt(20, 40), image.Pt(21, 42)},
		{image.Pt(8192, 8191), image.Pt(8192, 8192)},
	} {
		if got := atlasAllocationSize(test.requested, 8192); got != test.want {
			t.Errorf("%v: got %v, want %v", test.requested, got, test.want)
		}
	}
}

func TestMaskAtlasReusesRapidDemandAndRecreatesAfterRetirement(t *testing.T) {
	large, small := []image.Point{image.Pt(2048, 4096)}, []image.Point{image.Pt(800, 1000)}
	var set fboSet
	var dev testMaskDevice
	start := time.Unix(1, 0)

	set.resize(&dev, driver.TextureFormatFloat, large)
	original := set.fbos[0].tex.(*testMaskTexture)
	set.observeMaskDemand(small, 8192, start)
	set.trimMasks(start.Add(maskTrimDelay - time.Millisecond))
	set.resize(&dev, driver.TextureFormatFloat, large)
	set.observeMaskDemand(large, 8192, start.Add(time.Second))
	set.trimMasks(start.Add(maskTrimDelay))
	if original.releases != 0 || dev.created != 1 {
		t.Fatal("rapid regrowth replaced a usable texture")
	}

	start = start.Add(time.Minute)
	set.observeMaskDemand(nil, 8192, start)
	set.observeMaskDemand(small, 8192, start.Add(time.Second))
	set.trimMasks(start.Add(maskTrimDelay))
	if original.releases != 1 || set.fbos[0].tex != nil {
		t.Fatal("persistent low demand did not retire the large texture")
	}

	set.resize(&dev, driver.TextureFormatFloat, small)
	if dev.created != 2 || dev.size != image.Pt(840, 1050) {
		t.Fatalf("first resumed frame used wrong size: %v after %d allocations", dev.size, dev.created)
	}
	set.observeMaskDemand(small, 8192, start.Add(time.Minute))
	set.trimMasks(start.Add(2 * time.Minute))
	resumed := set.fbos[0].tex.(*testMaskTexture)
	if resumed.releases != 0 {
		t.Fatal("matching demand caused repeated retirement")
	}
	set.delete(&dev, 0)
	if original.releases != 1 || resumed.releases != 1 {
		t.Fatal("teardown should release each texture exactly once")
	}
}

func TestMaskAtlasRetiresWithoutSubmittingAnotherFrame(t *testing.T) {
	at := time.Now()
	texture := &testMaskTexture{done: make(chan struct{})}
	stencil := &stenciler{intersections: fboSet{fbos: []FBO{{tex: texture, trimAfter: at}}}}
	g := &gpu{
		renderer:    &renderer{pather: &pather{stenciler: stencil}},
		maskAtlases: new(maskAtlasLifetime),
	}
	g.maskAtlases.mu.Lock()
	g.scheduleMaskTrim(at)
	g.maskAtlases.mu.Unlock()
	select {
	case <-texture.done:
	case <-time.After(5 * time.Second):
		t.Fatal("timer did not retire the unused texture")
	}
	g.maskAtlases.mu.Lock()
	defer g.maskAtlases.mu.Unlock()
	if !g.maskAtlases.trimAt.IsZero() || g.maskAtlases.timer != nil || stencil.intersections.fbos[0].tex != nil {
		t.Fatal("retirement left a live texture or timer")
	}
}
