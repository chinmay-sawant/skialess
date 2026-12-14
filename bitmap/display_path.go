package bitmap

import (
	"image"

	"github.com/chinmay-sawant/blinkless/layout"
)

// paintDisplayPath paints a fill or stroke rect whose corners blinkless moved
// through a perspective projection. The op keeps its rect fields as the
// bounding box of the result, so the polygon in DisplayPath is the only
// faithful shape. It reports false when the op carries no usable polygon, so
// the caller falls back to the plain rect.
func paintDisplayPath(img *image.NRGBA, op *layout.DisplayOp) bool {
	path, ok := op.PathValue()
	if !ok || len(path.Points) < pathStrokePoints {
		return false
	}

	points := make([]pathPoint, len(path.Points))
	for i, p := range path.Points {
		points[i] = pathPoint{x: p.X, y: p.Y}
	}

	stroke := op.Kind == layout.DisplayOpStrokeRect
	contours := []pathContour{{points: points, closed: path.Closed}}

	half := 0.0
	if stroke {
		half = max(op.Width, 1/pxPerPt) / halfDivisor
	}

	bounds := pathPaintBounds(op, contours, half).Intersect(img.Bounds())
	if bounds.Empty() {
		return true
	}

	segs := buildPathSegs(contours, stroke)
	if len(segs) == 0 {
		return true
	}

	half2 := half * half
	paintCoverage(img, op, bounds, func(x, y float64) bool {
		if stroke {
			return pathSegsStroked(segs, x, y, half, half2)
		}

		return pathSegsFilled(segs, x, y)
	})

	return true
}
