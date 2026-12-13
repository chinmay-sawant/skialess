package bitmap

import (
	"image"
	"math"
	"slices"

	"github.com/chinmay-sawant/blinkless/layout"
)

// Viewport paints a scrolled, zoomed view without moving fixed operations.
// Copies carry translated matrices; the retained engine operations stay intact.
func Viewport(d *layout.Display, rect image.Rectangle, zoom float64) (image.Image, error) {
	if d == nil || zoom <= 0 || math.IsNaN(zoom) || math.IsInf(zoom, 0) {
		return nil, nil
	}
	view := translateDisplay(d, rect.Dx(), rect.Dy(), -float64(rect.Min.X), -float64(rect.Min.Y), zoom, false)
	return Paint(view)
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
