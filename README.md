# skialess

Pure-Go CSS display-list rasterization engine and Ebiten Kage GPU replay backend for [blinkless](https://github.com/chinmay-sawant/blinkless).

`skialess` sits between layout and host applications:

1. **blinkless** parses HTML and CSS, resolves layout, and emits `*layout.Display` ops.
2. **skialess** owns CSS paint semantics, CPU rasterization (`image.Image` backed by `*image.NRGBA`), GPU capability gating, and Ebiten Kage shader replay.
3. **Host apps** consume the backend they need: [ownframe](https://github.com/chinmay-sawant/ownframe) imports both CPU and Ebiten GPU backends; [gowkhtmltopdf](https://github.com/chinmay-sawant/gowkhtmltopdf) imports only the pure-Go root module with zero Ebiten or GUI dependencies.

## Two-module layout

`skialess` splits into two Go modules inside one repository (Go `1.26.12`) so headless callers never pull `ebiten/v2` into their module graph:

| Module | Latest tag | Dependencies | Packages |
|---|---|---|---|
| `github.com/chinmay-sawant/skialess` (root) | `v0.2.0` | Pure Go (`blinkless v0.2.2`, `golang.org/x/image`, `golang.org/x/text`). Zero Ebiten or cgo. | `backdrop`, `masking`, `bitmap`, `layer`, `replayable` |
| `github.com/chinmay-sawant/skialess/ebiten` (`ebiten/`) | `ebiten/v0.2.0` | Adds `github.com/hajimehoshi/ebiten/v2` (requires `skialess v0.2.0`, `blinkless v0.2.2`). | `ebiten/replay` (GPU renderer + 4 Kage shaders) |

Install only the module you need:

```sh
# Headless pure-Go module (CPU rasterizer, masking, capability gate)
go get github.com/chinmay-sawant/skialess@v0.2.0

# Ebiten GPU replay submodule
go get github.com/chinmay-sawant/skialess/ebiten@v0.2.0
```

## Packages

- **`backdrop`**: Parses CSS `backdrop-filter` lists (`blur()`, `saturate()`, `refract()`) with shared caps and validation.
- **`masking`**: Shared CSS paint rules for CPU, GPU, and PDF consumers. Covers resolved RGBA colors, under-colors for gradient text/stroke (`TextUnderColor`, `TextStrokeUnderColor`), whole-pixel stroke snapping (`SnapStroke`), border radii (`FillRadii`, `RadiiXY`), blend modes (`BlendNormal`, `BlendSeparable`, `BlendSupported`, `BlendModeID`), mask geometry and auto-sized gradient mask layers, mask placement (`BoxRectForToken`, `ParseRepeatShorthand`, `ResolveTileAxis`, `GradientTileSize`, `PositionAnchor`, `CombineAlpha`), grid lines, image decode guards, text matrices, OpenType font-feature parsing (`ParseFontFeatures`), text shaping and autospace helpers (`WithLeadingAutospace`, `ShiftLeading`), and `ValidateDisplay`.
- **`bitmap`**: Pure-Go CPU rasterizer from `*layout.Display` to `image.Image` (`*image.NRGBA`), plus vector-host layer/filter helpers (`Layer`, `FilterInfo`, `ApplyFilter`). Handles ordered paint, element groups, CSS filter function lists, separable and non-separable blend modes on fills and images, CPU backdrop blur, rounded fills/borders and partial rounded borders, whole-pixel upright line/stroke snapping, corner-shape paths, vector list marker shapes, 3D perspective-projected rect polygons and projective images, cropped fixed-background tiles, `image-rendering` nearest-neighbor modes, upright vertical text, hollow outlines under transparent fills, under-color painting for gradient text/strokes, `'?'` fallback for missing non-Latin1 glyphs, OpenType `ShapedText()`, `font-kerning: none`, `letter-spacing`, `word-spacing`, and viewports.
- **`layer`**: Shared promoted-layer types (`LayerSpec`, `LayerSource`, `InvertLayerMatrix`) used by host compositors.
- **`replayable`**: Pure-Go capability gate (`Replayable(*layout.Display) bool`) that reports whether a display list can run on the GPU replay path or should fall back to `bitmap`.
- **`ebiten/replay`**: Ebiten GPU display-list renderer aligned with `blinkless v0.2.2`, supporting `int32` z-index ordering, upright vertical text, Hebrew/Arabic shaping, autospace gaps, hollow text outlines painted over fills, gradient text under-colors, vector list marker shapes, `'?'` fallback for missing glyphs, clipping across all op kinds, batched SDF rects, pre-shader uniform/vertex packing, chunk/corner/layer/text caches, and four embedded Kage shaders (`sdf_rect.kage`, `sdf_rect_corners.kage`, `group_blend.kage`, `backdrop_blur.kage`).

## Usage

### Headless CPU rasterization (zero Ebiten)

```go
package main

import (
	"context"
	"log"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

func main() {
	doc, err := html.Parse([]byte(`<div style="width:120px;height:40px;background:#0f172a;border-radius:8px"></div>`))
	if err != nil {
		log.Fatal(err)
	}
	styled, err := css.Apply(context.Background(), doc, css.Options{WidthPx: 200, HeightPx: 100})
	if err != nil {
		log.Fatal(err)
	}
	display, err := layout.DisplayList(context.Background(), styled)
	if err != nil {
		log.Fatal(err)
	}
	defer display.Release()

	img, err := bitmap.Paint(display)
	if err != nil {
		log.Fatal(err)
	}
	_ = img // image.Image (*image.NRGBA)
}
```

### Ebiten GPU replay

Import `github.com/chinmay-sawant/skialess/ebiten/replay` and `github.com/chinmay-sawant/skialess/replayable`. The zero value of `replay.Renderer` is ready to draw; call `Close` on the owning Ebiten loop when releasing retained GPU caches:

```go
var renderer replay.Renderer
defer renderer.Close()

if replayable.Replayable(display) {
	renderer.Draw(dst, display, 0, 0) // dx, dy scroll offset in pixels
}
```

## Testing

The root `Makefile` mirrors `.github/workflows/ci.yml` and caps Go test concurrency (`TEST_P=2 TEST_PARALLEL=2` by default):

```sh
# Full local gate: root module (zero-Ebiten check, go vet, race tests) + ebiten submodule
make test

# Root module only (useful on headless hosts without X11/OpenGL/ALSA headers)
make test-root

# Ebiten GPU replay submodule only (needs libgl1-mesa-dev, xorg-dev, libasound2-dev on Linux)
make test-ebiten

# go vet across both modules plus gofmt check
make lint

# Format the whole tree
make fmt
```

## License

[MIT](LICENSE)
