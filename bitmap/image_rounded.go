package bitmap

import (
	"image"
	"image/draw"
	"math"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
	xdraw "golang.org/x/image/draw"
)

// paintRoundedImage scales src into a tight RGBA buffer clipped to the op's
// circular corner radii, then composites onto dst. Used when layout leaves
// corner clipping to the host (HostRoundedBackgrounds).
func paintRoundedImage(
	dst *image.NRGBA,
	dr image.Rectangle,
	src image.Image,
	sb image.Rectangle,
	op *layout.DisplayOp,
	radii [4]float64,
	opts *xdraw.Options,
) {
	w, h := dr.Dx(), dr.Dy()
	if w <= 0 || h <= 0 {
		return
	}

	tmp := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == sb.Dx() && h == sb.Dy() && opts == nil {
		draw.Draw(tmp, tmp.Bounds(), src, sb.Min, draw.Src)
	} else {
		imageScaler(op).Scale(tmp, tmp.Bounds(), src, sb, draw.Src, opts)
	}

	var rPx [4]float64
	halfW, halfH := float64(w)*0.5, float64(h)*0.5
	for i := range radii {
		rPx[i] = math.Min(radii[i]*pxPerPt, math.Min(halfW, halfH))
	}

	clipNRGBARoundedCorners(tmp, w, h, rPx)

	if mode := op.BlendModeName(); !masking.BlendNormal(mode) {
		paintBlendedImage(dst, dr, tmp, tmp.Bounds(), nil, mode)
		return
	}

	draw.Draw(dst, dr, tmp, image.Point{}, draw.Over)
}

func clipNRGBARoundedCorners(img *image.NRGBA, w, h int, r [4]float64) {
	halfW, halfH := float64(w)*0.5, float64(h)*0.5
	fh := float64(h)

	for y := range h {
		fy := float64(y) + 0.5
		if fy >= r[0] && fy >= r[1] && fy <= fh-r[2] && fy <= fh-r[3] {
			continue
		}

		row := y * img.Stride
		for x := range w {
			fx := float64(x) + 0.5
			px := fx - halfW
			py := fy - halfH

			var rad float64
			switch {
			case px < 0 && py < 0:
				rad = r[0]
			case px >= 0 && py < 0:
				rad = r[1]
			case px >= 0 && py >= 0:
				rad = r[2]
			default:
				rad = r[3]
			}
			if rad <= 0 {
				continue
			}

			qx := math.Abs(px) - halfW + rad
			qy := math.Abs(py) - halfH + rad
			d := math.Min(math.Max(qx, qy), 0) + math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) - rad
			if d <= -0.5 {
				continue
			}

			aIdx := row + x*4 + 3
			if d >= 0.5 {
				img.Pix[aIdx] = 0
				continue
			}

			// Smoothstep coverage matching rounded_image.kage.
			t := d + 0.5
			cov := 1.0 - t*t*(3.0-2.0*t)
			img.Pix[aIdx] = uint8(math.Round(float64(img.Pix[aIdx]) * cov))
		}
	}
}
