package bitmap

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

func clearWhite(img *image.NRGBA) {
	pix := img.Pix
	const seedSize = 32
	filled := min(len(pix), seedSize)
	for i := range pix[:filled] {
		pix[i] = channelMax
	}
	for filled < len(pix) {
		filled += copy(pix[filled:], pix[:filled])
	}
}

func paintImage(dst *image.NRGBA, op *layout.DisplayOp) error {
	src, alpha, skip, err := masking.DecodeImage(op)
	if skip {
		return nil
	}
	if err != nil {
		return err
	}
	if masking.SkipImageSize(op) {
		return nil
	}
	b := fixedTemplateSourceBounds(op, src.Bounds())
	if b.Empty() {
		return nil
	}
	maskAlpha := masking.Channel(alpha)
	var opts *xdraw.Options
	if maskAlpha < channelMax {
		opts = &xdraw.Options{SrcMask: image.NewUniform(color.Alpha{A: maskAlpha})}
	}

	if projection, ok := op.ProjectiveTransformValue(); ok {
		paintProjectedImage(dst, op, src, b, float64(maskAlpha)/channelMax, projection)
		return nil
	}

	m := op.Transform()
	if !op.XformSet {
		m.A, m.B, m.C, m.D, m.E, m.F = 1, 0, 0, 1, 0, 0
	}

	// Axis-aligned (unrotated, unskewed) images use Scale/Draw directly instead
	// of general affine Transform, keeping identical geometry across both
	// XformSet=false and Viewport-translated XformSet=true paths.
	if m.B == 0 && m.C == 0 && m.A > 0 && m.D > 0 {
		x0, y0 := (m.A*op.X+m.E)*pxPerPt, (m.D*op.Y+m.F)*pxPerPt
		x1, y1 := (m.A*(op.X+op.W)+m.E)*pxPerPt, (m.D*(op.Y+op.H)+m.F)*pxPerPt
		dr := image.Rect(
			int(math.Round(x0)),
			int(math.Round(y0)),
			int(math.Round(x1)),
			int(math.Round(y1)),
		)
		if dr.Intersect(dst.Bounds()).Empty() {
			return nil
		}
		if radii, ok := masking.FillRadii(op); ok && radii != ([4]float64{}) {
			paintRoundedImage(dst, dr, src, b, op, radii, opts)
			return nil
		}
		if mode := op.BlendModeName(); !masking.BlendNormal(mode) {
			paintBlendedImage(dst, dr, src, b, opts, mode)
			return nil
		}
		if dr.Dx() == b.Dx() && dr.Dy() == b.Dy() && opts == nil {
			draw.Draw(dst, dr, src, b.Min, draw.Over)
			return nil
		}
		imageScaler(op).Scale(dst, dr, src, b, draw.Over, opts)
		return nil
	}

	sx, sy := op.W*pxPerPt/float64(b.Dx()), op.H*pxPerPt/float64(b.Dy())
	x, y := transform(op, op.X, op.Y)
	matrix := f64.Aff3{m.A * sx, m.C * sy, x * pxPerPt, m.B * sx, m.D * sy, y * pxPerPt}
	imageTransformer(op).Transform(dst, matrix, src, b, draw.Over, opts)
	return nil
}

// fixedTemplateSourceBounds narrows a fixed-background template op's source
// image to the part its clipped template rect actually shows. Layout renders
// the full page-anchored tile image and clips the template geometry to the
// element box, so painting the whole image into that smaller rect would squeeze
// the tile instead of cropping it. Sliver templates that miss the tile return
// an empty rectangle and paint nothing.
func fixedTemplateSourceBounds(op *layout.DisplayOp, bounds image.Rectangle) image.Rectangle {
	info := op.BgFixedValue()
	if info == nil || info.TileW <= 0 || info.TileH <= 0 || info.PageH <= 0 {
		return bounds
	}

	pageTop := math.Floor(op.Y/info.PageH) * info.PageH
	tileX, tileY := info.AnchorX, pageTop+info.AnchorY
	u0 := (op.X - tileX) / info.TileW
	v0 := (op.Y - tileY) / info.TileH
	u1 := u0 + op.W/info.TileW
	v1 := v0 + op.H/info.TileH

	if u1 <= 0 || u0 >= 1 || v1 <= 0 || v0 >= 1 {
		return image.Rectangle{}
	}

	u0 = math.Max(0, math.Min(1, u0))
	v0 = math.Max(0, math.Min(1, v0))
	u1 = math.Max(0, math.Min(1, u1))
	v1 = math.Max(0, math.Min(1, v1))

	w, h := bounds.Dx(), bounds.Dy()
	px0 := int(math.Round(u0 * float64(w)))
	py0 := int(math.Round(v0 * float64(h)))
	px1 := int(math.Round(u1 * float64(w)))
	py1 := int(math.Round(v1 * float64(h)))

	if px1 <= px0 {
		if px0 >= w {
			px0 = w - 1
		}
		px1 = min(px0+1, w)
	}

	if py1 <= py0 {
		if py0 >= h {
			py0 = h - 1
		}
		py1 = min(py0+1, h)
	}

	return image.Rect(bounds.Min.X+px0, bounds.Min.Y+py0, bounds.Min.X+px1, bounds.Min.Y+py1)
}

// paintBlendedImage draws an axis-aligned image whose op carries a CSS blend
// mode (background-blend-mode on a background layer). The image is scaled into
// a scratch buffer covering only the visible part, then each covered pixel is
// blended with what is already on the canvas.
func paintBlendedImage(dst *image.NRGBA, dr image.Rectangle, src image.Image, sr image.Rectangle,
	opts *xdraw.Options, mode string,
) {
	clip := dr.Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}

	scratch := image.NewNRGBA(clip)
	xdraw.BiLinear.Scale(scratch, dr, src, sr, draw.Src, opts)

	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			s := scratch.NRGBAAt(x, y)
			if s.A == 0 {
				continue
			}

			dst.SetNRGBA(x, y, blendPixel(dst.NRGBAAt(x, y), s, mode))
		}
	}
}

// nearestImage reports an op whose image-rendering asks for hard pixels.
func nearestImage(op *layout.DisplayOp) bool {
	switch strings.ToLower(strings.TrimSpace(op.ImageRendering())) {
	case "pixelated", "crisp-edges", "optimizespeed":
		return true
	}

	return false
}

func imageScaler(op *layout.DisplayOp) xdraw.Scaler {
	if nearestImage(op) {
		return xdraw.NearestNeighbor
	}

	return xdraw.BiLinear
}

func imageTransformer(op *layout.DisplayOp) xdraw.Transformer {
	if nearestImage(op) {
		return xdraw.NearestNeighbor
	}

	return xdraw.BiLinear
}
