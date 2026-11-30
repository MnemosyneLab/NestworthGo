// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"sync"
	"time"
)

const maskTrimDelay = 3 * time.Second

// The macOS Metal renderer serializes atlas retirement with encoding and device
// teardown. Retirement needs no drawable and does not request another frame.
type maskAtlasLifetime struct {
	mu     sync.Mutex
	timer  *time.Timer
	trimAt time.Time
}

// atlasAllocationSize keeps the existing 5% headroom, with positive dimensions
// even for a degenerate packed entry and no rounding beyond the device limit.
func atlasAllocationSize(required image.Point, limit int) image.Point {
	return image.Pt(
		min(limit, max(1, required.X+required.X/20)),
		min(limit, max(1, required.Y+required.Y/20)),
	)
}

func (f *FBO) release() {
	if f.tex != nil {
		f.tex.Release()
	}
	*f = FBO{}
}

func (s *fboSet) observeMaskDemand(sizes []image.Point, limit int, now time.Time) {
	for i := range s.fbos {
		f := &s.fbos[i]
		if f.tex == nil {
			continue
		}
		underused := i >= len(sizes)
		if !underused {
			target := atlasAllocationSize(sizes[i], limit)
			underused = 2*int64(target.X)*int64(target.Y) <= int64(f.size.X)*int64(f.size.Y)
		}
		switch {
		case !underused:
			f.trimAfter = time.Time{}
		case f.trimAfter.IsZero():
			f.trimAfter = now.Add(maskTrimDelay)
		}
	}
}

func (g *gpu) observeMaskDemand(now time.Time) {
	r := g.renderer
	stencil := r.pather.stenciler
	limit := g.ctx.Caps().MaxTextureSize
	stencil.fbos.observeMaskDemand(r.packer.sizes, limit, now)
	stencil.intersections.observeMaskDemand(r.intersections.sizes, limit, now)
	g.scheduleMaskTrim(g.nextMaskTrim())
}

func (g *gpu) nextMaskTrim() time.Time {
	stencil := g.renderer.pather.stenciler
	var next time.Time
	for _, set := range [...]*fboSet{&stencil.fbos, &stencil.intersections} {
		for i := range set.fbos {
			t := set.fbos[i].trimAfter
			if !t.IsZero() && (next.IsZero() || t.Before(next)) {
				next = t
			}
		}
	}
	return next
}

func (g *gpu) scheduleMaskTrim(at time.Time) {
	lifetime := g.maskAtlases
	if lifetime.trimAt.Equal(at) {
		return
	}
	if lifetime.timer != nil {
		lifetime.timer.Stop()
		lifetime.timer = nil
	}
	lifetime.trimAt = at
	if !at.IsZero() {
		lifetime.timer = time.AfterFunc(time.Until(at), g.trimMaskAtlases)
	}
}

func (g *gpu) trimMaskAtlases() {
	lifetime := g.maskAtlases
	lifetime.mu.Lock()
	defer lifetime.mu.Unlock()
	now := time.Now()
	if lifetime.trimAt.IsZero() || now.Before(lifetime.trimAt) {
		// Rendering or teardown may have replaced an already running timer.
		return
	}
	stencil := g.renderer.pather.stenciler
	for _, set := range [...]*fboSet{&stencil.fbos, &stencil.intersections} {
		set.trimMasks(now)
	}
	g.scheduleMaskTrim(g.nextMaskTrim())
}

func (s *fboSet) trimMasks(now time.Time) {
	for i := range s.fbos {
		f := &s.fbos[i]
		if !f.trimAfter.IsZero() && !now.Before(f.trimAfter) {
			// Metal command buffers retain the native resources they use until
			// completion. Release the renderer's owner; resize will allocate
			// from actual demand when another frame needs this entry.
			f.release()
		}
	}
}
