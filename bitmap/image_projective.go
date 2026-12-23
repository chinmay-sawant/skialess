package bitmap

import (
	"image"
	"image/color"
	"math"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
)

// projectiveSamples is the sample grid per pixel side, which smooths the edges.
const projectiveSamples = 3

// homography is a row-major 3x3 map of the plane.
type homography [9]float64

func (h homography) mul(o homography) homography {
	var out homography
	for row := range 3 {
		for col := range 3 {
			for k := range 3 {
				out[row*3+col] += h[row*3+k] * o[k*3+col]
			}
		}
	}

	return out
}

// adjugate is the inverse up to a positive or negative scale, which a
// homography does not care about.
func (h homography) adjugate() (homography, float64) {
	out := homography{
		h[4]*h[8] - h[5]*h[7], h[2]*h[7] - h[1]*h[8], h[1]*h[5] - h[2]*h[4],
		h[5]*h[6] - h[3]*h[8], h[0]*h[8] - h[2]*h[6], h[2]*h[3] - h[0]*h[5],
		h[3]*h[7] - h[4]*h[6], h[1]*h[6] - h[0]*h[7], h[0]*h[4] - h[1]*h[3],
	}

	return out, h[0]*out[0] + h[1]*out[3] + h[2]*out[6]
}

func (h homography) apply(x, y float64) (float64, float64, float64) {
	return h[0]*x + h[1]*y + h[2], h[3]*x + h[4]*y + h[5], h[6]*x + h[7]*y + h[8]
}

// paintProjectedImage maps the source rectangle sr onto the op rectangle,
// through the perspective projection and then any 2D transform (a scrolled or
// zoomed view), sampling each device pixel through the inverse. Parts behind
// the viewer are not drawn.
func paintProjectedImage(
	dst *image.NRGBA, op *layout.DisplayOp, src image.Image, sr image.Rectangle, alpha float64,
	p layout.ProjectiveTransform,
) {
	if sr.Empty() || op.W <= 0 || op.H <= 0 {
		return
	}

	m := op.Transform()
	if !op.XformSet {
		m.A, m.B, m.C, m.D, m.E, m.F = 1, 0, 0, 1, 0, 0
	}

	// source pixel -> canvas points -> projected -> device pixels
	toCanvas := homography{op.W / float64(sr.Dx()), 0, op.X, 0, op.H / float64(sr.Dy()), op.Y, 0, 0, 1}
	view := homography{m.A * pxPerPt, m.C * pxPerPt, m.E * pxPerPt, m.B * pxPerPt, m.D * pxPerPt, m.F * pxPerPt, 0, 0, 1}
	forward := view.mul(homography{p.A, p.C, p.E, p.B, p.D, p.F, p.G, p.H, p.I}).mul(toCanvas)

	inverse, det := forward.adjugate()
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return
	}

	area := projectedArea(forward, sr, dst.Bounds())
	mode := op.BlendModeName()
	nearest := nearestImage(op)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			var sum [4]float64

			for sy := range projectiveSamples {
				for sx := range projectiveSamples {
					u, v, w := inverse.apply(
						float64(x)+(float64(sx)+0.5)/projectiveSamples,
						float64(y)+(float64(sy)+0.5)/projectiveSamples,
					)
					// w/det is one over the forward depth: negative is behind.
					if w/det <= 0 {
						continue
					}

					u, v = u/w, v/w
					if u < 0 || v < 0 || u >= float64(sr.Dx()) || v >= float64(sr.Dy()) {
						continue
					}

					sample(src, sr, u, v, nearest, &sum)
				}
			}

			coverage := sum[3] / (projectiveSamples * projectiveSamples)
			if coverage <= 0 {
				continue
			}

			// sum holds premultiplied 16-bit channels.
			pixel := color.NRGBA{
				R: uint8(math.Round(min(1, sum[0]/sum[3]) * channelMax)),
				G: uint8(math.Round(min(1, sum[1]/sum[3]) * channelMax)),
				B: uint8(math.Round(min(1, sum[2]/sum[3]) * channelMax)),
				A: uint8(math.Round(min(1, coverage/math.MaxUint16*alpha) * channelMax)),
			}
			if !masking.BlendNormal(mode) {
				dst.SetNRGBA(x, y, blendPixel(dst.NRGBAAt(x, y), pixel, mode))
				continue
			}

			overPixel(dst, x, y, pixel)
		}
	}
}

// projectedArea bounds the projected source in bounds. A corner behind the
// viewer has no finite image, so the whole canvas is scanned then.
func projectedArea(forward homography, sr image.Rectangle, bounds image.Rectangle) image.Rectangle {
	lo := [2]float64{math.Inf(1), math.Inf(1)}
	hi := [2]float64{math.Inf(-1), math.Inf(-1)}

	for _, c := range [4][2]int{{0, 0}, {sr.Dx(), 0}, {sr.Dx(), sr.Dy()}, {0, sr.Dy()}} {
		x, y, w := forward.apply(float64(c[0]), float64(c[1]))
		if w <= 0 {
			return bounds
		}

		lo[0], lo[1] = math.Min(lo[0], x/w), math.Min(lo[1], y/w)
		hi[0], hi[1] = math.Max(hi[0], x/w), math.Max(hi[1], y/w)
	}

	clamp := func(v float64) int { return int(math.Max(-1e7, math.Min(1e7, v))) }

	return image.Rect(
		clamp(math.Floor(lo[0])), clamp(math.Floor(lo[1])), clamp(math.Ceil(hi[0])), clamp(math.Ceil(hi[1])),
	).Intersect(bounds)
}

// sample adds the premultiplied source color at (u, v), relative to sr.
func sample(src image.Image, sr image.Rectangle, u, v float64, nearest bool, sum *[4]float64) {
	add := func(x, y int, weight float64) {
		x = min(max(x, 0), sr.Dx()-1)
		y = min(max(y, 0), sr.Dy()-1)
		r, g, b, a := src.At(sr.Min.X+x, sr.Min.Y+y).RGBA()
		sum[0] += float64(r) * weight
		sum[1] += float64(g) * weight
		sum[2] += float64(b) * weight
		sum[3] += float64(a) * weight
	}

	if nearest {
		add(int(u), int(v), 1)
		return
	}

	u, v = u-0.5, v-0.5
	x, y := int(math.Floor(u)), int(math.Floor(v))
	fx, fy := u-float64(x), v-float64(y)
	add(x, y, (1-fx)*(1-fy))
	add(x+1, y, fx*(1-fy))
	add(x, y+1, (1-fx)*fy)
	add(x+1, y+1, fx*fy)
}
