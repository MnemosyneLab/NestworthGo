package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/snapshot"
)

type roundRectStroke func(layout.Context, image.Rectangle, unit.Dp, unit.Dp, color.NRGBA)

// Keep the previous centerline path as the comparison oracle, independent of
// the production contour builder.
func historicalRoundRectStroke(gtx layout.Context, bounds image.Rectangle, radius, width unit.Dp, ink color.NRGBA) {
	w := max(1, gtx.Dp(width))
	if ink.A == 0 || bounds.Dx() <= w || bounds.Dy() <= w {
		return
	}
	h := float32(w) / 2
	r := max(0, float32(min(gtx.Dp(radius), bounds.Dx()/2, bounds.Dy()/2))-h)
	left, top := float32(bounds.Min.X)+h, float32(bounds.Min.Y)+h
	right, bottom := float32(bounds.Max.X)-h, float32(bounds.Max.Y)-h
	c := r * 0.5522847498
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(left+r, top))
	p.LineTo(f32.Pt(right-r, top))
	p.CubeTo(f32.Pt(right-r+c, top), f32.Pt(right, top+r-c), f32.Pt(right, top+r))
	p.LineTo(f32.Pt(right, bottom-r))
	p.CubeTo(f32.Pt(right, bottom-r+c), f32.Pt(right-r+c, bottom), f32.Pt(right-r, bottom))
	p.LineTo(f32.Pt(left+r, bottom))
	p.CubeTo(f32.Pt(left+r-c, bottom), f32.Pt(left, bottom-r+c), f32.Pt(left, bottom-r))
	p.LineTo(f32.Pt(left, top+r))
	p.CubeTo(f32.Pt(left, top+r-c), f32.Pt(left+r-c, top), f32.Pt(left+r, top))
	p.Close()
	paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: p.End(), Width: float32(w)}.Op())
}

func TestStrokeRoundRectMetalPixels(t *testing.T) {
	dir := os.Getenv("NESTWORTH_GIO_SNAPSHOT_DIR")
	if dir == "" {
		t.Skip("set NESTWORTH_GIO_SNAPSHOT_DIR to run the offscreen Metal comparison")
	}
	if !filepath.IsAbs(dir) {
		t.Fatal("NESTWORTH_GIO_SNAPSHOT_DIR must be an absolute path")
	}
	themes := []struct {
		name    string
		bg, ink color.NRGBA
	}{
		{"light", color.NRGBA{R: 243, G: 240, B: 245, A: 255}, color.NRGBA{R: 32, G: 10, B: 202, A: 128}},
		{"dark", color.NRGBA{R: 26, G: 22, B: 32, A: 255}, color.NRGBA{R: 208, G: 132, B: 255, A: 128}},
	}
	tileSize := image.Pt(116, 88)
	cases := []struct {
		name          string
		size          image.Point
		extra         image.Point
		radius, width unit.Dp
		focus         bool
		hidden        bool
		fallback      bool
	}{
		{name: "hairline", size: image.Pt(42, 28), radius: RadiusLG, width: 1},
		{name: "odd physical bounds", size: image.Pt(42, 28), extra: image.Pt(1, 1), radius: RadiusLG, width: 2},
		{name: "odd physical width", size: image.Pt(38, 26), radius: RadiusLG, width: 1.5},
		{name: "pill", size: image.Pt(38, 26), extra: image.Pt(1, 1), radius: RadiusFull, width: 1},
		{name: "zero inner radius", size: image.Pt(28, 18), radius: 2, width: 2},
		{name: "focus with gap", size: image.Pt(34, 24), radius: RadiusLG, width: 2, focus: true},
		{name: "square centerline", size: image.Pt(24, 16), radius: 0, width: 2, fallback: true},
		{name: "one-pixel hole", size: image.Pt(3, 3), radius: 1, width: 1},
		{name: "empty inside", size: image.Pt(4, 3), radius: 1, width: 2, fallback: true},
		{name: "too narrow", size: image.Pt(2, 8), radius: 2, width: 2, hidden: true, fallback: true},
		{name: "transparent", size: image.Pt(28, 18), radius: RadiusLG, width: 1, hidden: true, fallback: true},
	}
	for _, theme := range themes {
		for _, scale := range []int{1, 2} {
			name := fmt.Sprintf("stroke-round-rect-%s-%dx", theme.name, scale)
			t.Run(name, func(t *testing.T) {
				const cols = 4
				frame := image.Pt(cols*tileSize.X, ((len(cases)+cols-1)/cols)*tileSize.Y)
				tileBounds := func(i int) image.Rectangle {
					at := image.Pt(i%cols*tileSize.X+12, i/cols*tileSize.Y+12)
					return image.Rectangle{Min: at, Max: at.Add(cases[i].size.Mul(scale)).Add(cases[i].extra)}
				}
				render := func(draw roundRectStroke, candidate, fallbackOnly bool) *image.RGBA {
					t.Helper()
					var ops op.Ops
					gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: float32(scale)}}
					paint.Fill(&ops, theme.bg)
					// The solid swatch supplies the backend's single source-over result.
					paint.FillShape(&ops, theme.ink, clip.Rect(image.Rect(1, 1, 5, 5)).Op())
					for i, tc := range cases {
						if fallbackOnly && !tc.fallback {
							continue
						}
						bounds := tileBounds(i)
						ink := theme.ink
						if tc.name == "transparent" {
							ink.A = 0
						}
						if !tc.focus {
							draw(gtx, bounds, tc.radius, tc.width, ink)
						} else if candidate {
							(&Palette{Accent: theme.ink}).FocusRing(gtx, bounds, tc.radius)
						} else {
							draw(gtx, bounds.Inset(-gtx.Dp(4)), tc.radius+4, tc.width, WithAlpha(theme.ink, 0.5))
						}
					}
					img, err := snapshot.Render(frame, &ops)
					if err != nil {
						t.Fatal(err)
					}
					return img
				}
				before := render(historicalRoundRectStroke, false, false)
				after := render(StrokeRoundRect, true, false)
				// Render the fallbacks in their own pair so both renders assign
				// them identical placements in the renderer's coverage atlas.
				// A zero-radius centerline still has round joins. A collapsed
				// inner contour can self-intersect. Keep the historical coverage
				// and single source-over for both cases.
				fallbackBefore := render(historicalRoundRectStroke, false, true)
				fallbackAfter := render(StrokeRoundRect, true, true)
				if !bytes.Equal(fallbackBefore.Pix, fallbackAfter.Pix) {
					t.Error("historical and candidate fallback images differ")
				}
				for suffix, img := range map[string]*image.RGBA{"before": before, "after": after} {
					if err := snapshot.WritePNG(filepath.Join(dir, name+"-"+suffix+".png"), img); err != nil {
						t.Fatal(err)
					}
				}
				gtx := layout.Context{Metric: unit.Metric{PxPerDp: float32(scale)}}
				blank, blended := after.RGBAAt(0, 0), after.RGBAAt(2, 2)
				for i, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						outer := tileBounds(i)
						if tc.fallback {
							if tc.hidden {
								for y := outer.Min.Y; y < outer.Max.Y; y++ {
									for x := outer.Min.X; x < outer.Max.X; x++ {
										if got := fallbackAfter.RGBAAt(x, y); got != blank {
											t.Fatalf("hidden border painted %v at %v", got, image.Pt(x, y))
										}
									}
								}
							}
							return
						}
						radius, w := tc.radius, gtx.Dp(tc.width)
						if tc.focus {
							outer = outer.Inset(-gtx.Dp(4))
							radius += 4
						}
						r := roundRadius(gtx, outer, radius)
						inner := outer.Inset(w)
						maxDifference := 0
						for y := outer.Min.Y - 1; y <= outer.Max.Y; y++ {
							for x := outer.Min.X - 1; x <= outer.Max.X; x++ {
								got, want := after.RGBAAt(x, y), before.RGBAAt(x, y)
								delta := strokePixelDelta(want, got)
								maxDifference = max(maxDifference, delta)
								if !image.Pt(x, y).In(outer) {
									if got != blank {
										t.Fatalf("ink outside visible border at %v: %v, want %v", image.Pt(x, y), got, blank)
									}
								}
								// The prior stroker flattens each offset into line segments.
								// Its corner AA may differ from a cubic outline. Larger color
								// differences must stay within one pixel of an analytic edge.
								if delta > 8 && absStrokeEdge(outer, r, x, y) > 1 &&
									(inner.Empty() || absStrokeEdge(inner, max(r-w, 0), x, y) > 1) {
									t.Fatalf("pixel %v color delta %d away from an edge", image.Pt(x, y), delta)
								}
							}
						}
						t.Logf("maximum channel delta from historical stroke: %d/255", maxDifference)
						if maxDifference > 40 {
							t.Fatalf("maximum channel delta %d exceeds the corner AA tolerance", maxDifference)
						}
						x := (outer.Min.X + outer.Max.X) / 2
						for y := outer.Min.Y; y < outer.Min.Y+w; y++ {
							if got := after.RGBAAt(x, y); strokePixelDelta(got, blended) > 2 {
								t.Fatalf("straight border pixel %v = %v, want one alpha blend %v", image.Pt(x, y), got, blended)
							}
						}
						for y := outer.Min.Y + w; y < outer.Max.Y-w; y++ {
							if got := after.RGBAAt(x, y); got != blank {
								t.Fatalf("inner pixel %v = %v, want untouched %v", image.Pt(x, y), got, blank)
							}
						}
					})
				}
			})
		}
	}
}

func strokePixelDelta(a, b color.RGBA) int {
	abs := func(x int) int { return max(-x, x) }
	return max(abs(int(a.R)-int(b.R)), abs(int(a.G)-int(b.G)), abs(int(a.B)-int(b.B)), abs(int(a.A)-int(b.A)))
}

// absStrokeEdge is the absolute distance from a pixel center to the ideal
// rounded-rectangle perimeter, including its axis-aligned sections.
func absStrokeEdge(b image.Rectangle, r, x, y int) float64 {
	hw, hh, rf := float64(b.Dx())/2, float64(b.Dy())/2, float64(r)
	dx := math.Abs(float64(x-b.Min.X)+0.5-hw) - hw + rf
	dy := math.Abs(float64(y-b.Min.Y)+0.5-hh) - hh + rf
	return math.Abs(math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - rf)
}

func BenchmarkStrokeRoundRectHeadless(b *testing.B) {
	cases := []struct {
		name string
		draw roundRectStroke
	}{{"historical", historicalRoundRectStroke}, {"outline", StrokeRoundRect}}
	const cols, rows = 12, 8
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			const cell = 76
			window, err := headless.NewWindow(cell*cols, cell*rows)
			if err != nil {
				b.Fatal(err)
			}
			defer window.Release()
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2}}
			ink := color.NRGBA{R: 208, G: 132, B: 255, A: 128}
			frame := func(i int) {
				ops.Reset() // Repopulate the Ops with new path keys for a real layout frame.
				paint.Fill(&ops, color.NRGBA{R: 26, G: 22, B: 32, A: 255})
				for y := range rows {
					for x := range cols {
						at := image.Pt(x*cell+(i+x)%7+2, y*cell+(i+y)%5+2)
						end := at.Add(image.Pt(60+(i+y)%5, 40+(i+x)%3))
						tc.draw(gtx, image.Rectangle{Min: at, Max: end}, RadiusLG, 1+unit.Dp((x+y)%2), ink)
					}
				}
				if err := window.Frame(&ops); err != nil {
					b.Fatal(err)
				}
			}
			for i := range 8 {
				frame(i)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				frame(i + 8)
			}
			b.ReportMetric(cols*rows, "borders/frame")
		})
	}
}
