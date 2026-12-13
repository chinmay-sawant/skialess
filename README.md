# skialess

Pure-Go CSS display-list rasterization engine and Ebiten Kage GPU replay backend for [blinkless](https://github.com/chinmay-sawant/blinkless).

`skialess` sits between layout and host applications:

1. **blinkless** parses HTML and CSS, resolves layout, and emits `*layout.Display` ops.
2. **skialess** owns CSS paint semantics, CPU rasterization (`*image.RGBA`), GPU capability gating, and Ebiten Kage shader replay.
3. **Host apps** consume the backend they need: [ownframe](https://github.com/chinmay-sawant/ownframe) imports both CPU and Ebiten GPU backends; [gowkhtmltopdf](https://github.com/chinmay-sawant/gowkhtmltopdf) imports only the pure-Go root module with zero Ebiten or GUI dependencies.

## Two-module layout

`skialess` splits into two Go modules inside one repository so headless callers never pull `ebiten/v2` into their module graph:

| Module | Dependencies | Packages |
|---|---|---|
| `github.com/chinmay-sawant/skialess` (root) | Pure Go (`blinkless`, `golang.org/x/image`, `golang.org/x/text`). Zero Ebiten or cgo. | `backdrop`, `masking`, `bitmap`, `layer`, `replayable` |
| `github.com/chinmay-sawant/skialess/ebiten` (`ebiten/`) | Adds `github.com/hajimehoshi/ebiten/v2`. | `ebiten/replay` (GPU renderer + 4 Kage shaders) |

## Packages

- **`backdrop`**: Parses CSS `backdrop-filter` lists (`blur()`, `saturate()`, `refract()`) with shared caps and validation.
- **`masking`**: Shared CSS paint rules for CPU, GPU, and PDF consumers. Covers resolved RGBA colors, border radii (`FillRadii`, `RadiiXY`), blend modes (`BlendNormal`, `BlendSeparable`, `BlendSupported`, `BlendModeID`), mask geometry, mask placement (`BoxRectForToken`, `ParseRepeatShorthand`, `ResolveTileAxis`, `GradientTileSize`, `PositionAnchor`, `CombineAlpha`), grid lines, image decode guards, text matrices, text shaping helpers, and `ValidateDisplay`.
- **`bitmap`**: Pure-Go CPU rasterizer from `*layout.Display` to `*image.RGBA`. Handles ordered paint, element groups, separable and non-separable blend modes, CPU backdrop blur, rounded fills/borders, corner-shape paths, text fill/stroke/transform/spacing, images, and viewports.
- **`layer`**: Shared promoted-layer types (`LayerSpec`, `LayerSource`, `InvertLayerMatrix`) used by host compositors.
- **`replayable`**: Pure-Go capability gate (`Replayable(*layout.Display) bool`) that reports whether a display list can run on the GPU replay path or should fall back to `bitmap`.
- **`ebiten/replay`**: Ebiten GPU display-list renderer with batched SDF rects, pre-shader uniform/vertex packing, chunk/corner/layer/text caches, and four embedded Kage shaders (`sdf_rect.kage`, `sdf_rect_corners.kage`, `group_blend.kage`, `backdrop_blur.kage`).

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
	_ = img // *image.RGBA
}
```

### Ebiten GPU replay

Import `github.com/chinmay-sawant/skialess/ebiten/replay` and `github.com/chinmay-sawant/skialess/replayable`:

```go
if replayable.Replayable(display) {
	renderer := replay.NewRenderer()
	renderer.Draw(dst, display)
}
```

## Testing

```sh
# Pure-Go root module
GOWORK=off go test ./...

# Verify root module has zero Ebiten dependencies
GOWORK=off go list -m all | grep -i ebiten

# Ebiten GPU replay module
cd ebiten && go test ./...
```

## License

[MIT](LICENSE)
