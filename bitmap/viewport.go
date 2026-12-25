package bitmap

import (
	"context"
	"image"
	"math"
	"slices"

	"github.com/chinmay-sawant/blinkless/layout"
)

// Viewport paints a scrolled, zoomed view without moving fixed operations.
// Copies carry translated matrices; the retained engine operations stay intact.
func Viewport(d *layout.Display, rect image.Rectangle, zoom float64) (image.Image, error) {
	return PaintRegion(d, rect, zoom)
}

// PaintRegion paints only the specified viewport/tile rectangle of d at scale,
// allocating a canvas sized to rect rather than the full document. Fixed
// operations stay pinned to the region origin. The retained display is not
// mutated.
func PaintRegion(d *layout.Display, rect image.Rectangle, scale float64) (image.Image, error) {
	return PaintRegionWithOptions(context.Background(), d, rect, scale, PaintOptions{})
}

// PaintRegionWithOptions paints only the specified viewport/tile rectangle of d
// at scale using opts and honoring context cancellation. Only the region-sized
// canvas is allocated and validated against MaxPixels, allowing tall documents
// (e.g. 1280x180000) to be rendered at any scroll offset without exceeding the
// pixel cap.
func PaintRegionWithOptions(
	ctx context.Context, d *layout.Display, rect image.Rectangle, scale float64, opts PaintOptions,
) (image.Image, error) {
	if d == nil || rect.Empty() || scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, nil
	}
	view := translateDisplay(d, rect.Dx(), rect.Dy(), -float64(rect.Min.X), -float64(rect.Min.Y), scale, false)
	return PaintWithOptions(ctx, view, opts)
}

func translateDisplay(
	d *layout.Display, width, height int, dxPx, dyPx, zoom float64, shiftFixed bool,
) *layout.Display {
	view := *d
	view.Width, view.Height = width, height
	view.Ops = slices.Clone(d.Ops)
	dxPt, dyPt := dxPx/pxPerPt, dyPx/pxPerPt
	for i := range view.Ops {
		op := &view.Ops[i]
		m := op.Transform()
		if !op.XformSet {
			m.A, m.B, m.C, m.D, m.E, m.F = 1, 0, 0, 1, 0, 0
		}
		m.A, m.B, m.C, m.D = m.A*zoom, m.B*zoom, m.C*zoom, m.D*zoom
		m.E, m.F = m.E*zoom, m.F*zoom
		if shiftFixed || !op.Fixed {
			m.E += dxPt
			m.F += dyPt
		}
		op.SetXform(m)
		if op.IsGroupBegin() {
			op.X, op.Y, op.W, op.H = op.X*zoom, op.Y*zoom, op.W*zoom, op.H*zoom
			if shiftFixed || !op.Fixed {
				op.X += dxPt
				op.Y += dyPt
			}
		}
		if cx, cy, cw, ch, ok := op.OverflowClip(); ok {
			cx, cy = cx*zoom, cy*zoom
			if shiftFixed || !op.Fixed {
				cx += dxPt
				cy += dyPt
			}
			op.SetOverflowClip(cx, cy, cw*zoom, ch*zoom)
		}
	}
	return &view
}
