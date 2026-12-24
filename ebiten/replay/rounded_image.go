package replay

import (
	_ "embed"
	"sync"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed rounded_image.kage
var roundedImageKageSrc []byte

//nolint:gochecknoglobals // reason: compiled shader singleton shared across Renderers like sdfRectShader.
var (
	roundedImageShaderOnce sync.Once
	roundedImageShader     *ebiten.Shader
	roundedImageShaderErr  error
)

func loadRoundedImageShader() (*ebiten.Shader, error) {
	roundedImageShaderOnce.Do(func() {
		roundedImageShader, roundedImageShaderErr = ebiten.NewShader(roundedImageKageSrc)
	})

	return roundedImageShader, roundedImageShaderErr
}

// drawRoundedImage draws src clipped to circular corner radii directly on the
// GPU, avoiding CPU JPEG decode, 4x upscaling, and PNG re-encoding.
func drawRoundedImage(
	dst, src *ebiten.Image,
	op *layout.DisplayOp,
	radii [4]float64,
	geo ebiten.GeoM,
	filter ebiten.Filter,
	alpha float64,
) bool {
	shader, err := loadRoundedImageShader()
	if err != nil || shader == nil {
		return false
	}

	bounds := src.Bounds()
	sw, sh := float64(bounds.Dx()), float64(bounds.Dy())
	if sw <= 0 || sh <= 0 {
		return true
	}

	destW := float32(op.W * pxPerPt)
	destH := float32(op.H * pxPerPt)
	if destW <= 0 || destH <= 0 {
		return true
	}

	x0, y0 := geo.Apply(0, 0)
	x1, y1 := geo.Apply(sw, 0)
	x2, y2 := geo.Apply(0, sh)
	x3, y3 := geo.Apply(sw, sh)

	sx0, sy0 := float32(bounds.Min.X), float32(bounds.Min.Y)
	sx1, sy1 := float32(bounds.Max.X), float32(bounds.Max.Y)

	verts := [quadVertices]ebiten.Vertex{
		{DstX: float32(x0), DstY: float32(y0), SrcX: sx0, SrcY: sy0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1, Custom0: 0, Custom1: 0},
		{DstX: float32(x1), DstY: float32(y1), SrcX: sx1, SrcY: sy0, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1, Custom0: destW, Custom1: 0},
		{DstX: float32(x2), DstY: float32(y2), SrcX: sx0, SrcY: sy1, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1, Custom0: 0, Custom1: destH},
		{DstX: float32(x3), DstY: float32(y3), SrcX: sx1, SrcY: sy1, ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1, Custom0: destW, Custom1: destH},
	}

	linear := float32(1)
	if filter == ebiten.FilterNearest {
		linear = 0
	}

	const half = 0.5
	opts := &ebiten.DrawTrianglesShaderOptions{
		Images: [4]*ebiten.Image{src},
		Uniforms: map[string]any{
			"HalfSize": []float32{destW * half, destH * half},
			"Radii": []float32{
				float32(radii[0] * pxPerPt),
				float32(radii[1] * pxPerPt),
				float32(radii[2] * pxPerPt),
				float32(radii[3] * pxPerPt),
			},
			"Alpha":  float32(alpha),
			"Linear": linear,
		},
	}

	dst.DrawTrianglesShader(verts[:], quadTriangles[:], shader, opts)

	return true
}
