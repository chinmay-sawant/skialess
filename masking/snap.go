package masking

import (
	"math"

	"github.com/chinmay-sawant/blinkless/layout"
)

// SnapStroke moves an upright line or stroked rectangle onto whole device
// pixels, as browsers paint borders, so a 1px stroke is not spread over two
// half-strength pixels. It rounds as the GPU painter does. A line comes back
// as the filled rectangle it covers. Strokes thinner than a pixel, slanted
// lines, side masks, projected paths and transformed operations are returned
// unchanged.
func SnapStroke(op *layout.DisplayOp, pxPerPt float64) layout.DisplayOp {
	out := *op
	if op.XformSet && op.Transform() != layout.IdentityMatrix() {
		return out
	}

	if _, projected := op.PathValue(); projected {
		return out
	}

	x, y, w, h, width := op.X, op.Y, op.W, op.H, op.Width
	line := op.Kind == layout.DisplayOpLine
	if line {
		x, y, w, h, width = op.PaintLineGeometry()
	}

	// The slack keeps a 1px width stored as 0.75pt from counting as thinner.
	const slack = 1e-6
	if width*pxPerPt < 1-slack || (line && (w == 0) == (h == 0)) ||
		(!line && (op.Kind != layout.DisplayOpStrokeRect || op.StrokeMask != 0)) {
		return out
	}

	stroke := math.Round(width * pxPerPt)
	half := stroke / 2
	left, top := math.Round(x*pxPerPt-half), math.Round(y*pxPerPt-half)
	right, bottom := math.Round((x+w)*pxPerPt+half), math.Round((y+h)*pxPerPt+half)

	if line {
		out.Kind, out.LineInset = layout.DisplayOpFillRect, 0
		out.X, out.Y = left/pxPerPt, top/pxPerPt
		out.W, out.H = (right-left)/pxPerPt, (bottom-top)/pxPerPt

		return out
	}

	out.Width = stroke / pxPerPt
	out.X, out.Y = (left+half)/pxPerPt, (top+half)/pxPerPt
	out.W, out.H = (right-left-stroke)/pxPerPt, (bottom-top-stroke)/pxPerPt

	return out
}
