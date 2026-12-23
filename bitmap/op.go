package bitmap

import (
	"image"
	"math"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
)

// scissorOverflow narrows img to the op's recorded overflow box, as the GPU
// renderer does (replay.scissorOverflow). Text cannot shrink to fit a clip the
// way a rectangle can, so without this a line that straddles or sits beyond an
// overflow edge would be drawn in full. It reports false when the clip erases
// the op. Ops without a recorded clip keep img unchanged.
func scissorOverflow(img *image.NRGBA, op *layout.DisplayOp) (*image.NRGBA, bool) {
	cx, cy, cw, ch, ok := op.OverflowClip()
	if !ok {
		return img, true
	}
	r := image.Rect(
		int(math.Floor(cx*pxPerPt)),
		int(math.Floor(cy*pxPerPt)),
		int(math.Ceil((cx+cw)*pxPerPt)),
		int(math.Ceil((cy+ch)*pxPerPt)),
	).Intersect(img.Bounds())
	if r.Empty() {
		return img, false
	}
	if r.Eq(img.Bounds()) {
		return img, true
	}
	sub, ok := img.SubImage(r).(*image.NRGBA)
	if !ok {
		return img, true
	}
	return sub, true
}

func paintOp(img *image.NRGBA, op *layout.DisplayOp, faces *faceCache) error {
	img, visible := scissorOverflow(img, op)
	if !visible {
		return nil
	}
	switch op.Kind {
	case layout.DisplayOpFillRect, layout.DisplayOpStrokeRect, layout.DisplayOpLine:
		snapped := masking.SnapStroke(op, pxPerPt)
		paintShape(img, &snapped)
	case layout.DisplayOpPath:
		paintPath(img, op)
	case layout.DisplayOpGridRun:
		if op.Grid == nil {
			return nil
		}
		for i := range op.Grid.Segs {
			line := masking.GridLine(op, i)
			line = masking.SnapStroke(&line, pxPerPt)
			paintShape(img, &line)
		}
	case layout.DisplayOpImage:
		return paintImage(img, op)
	case layout.DisplayOpText, layout.DisplayOpBullet:
		if shape, ok := op.MarkerShape(); ok {
			paintShape(img, &shape)

			return nil
		}

		return paintTextOp(img, op, faces)
	}
	return nil
}
