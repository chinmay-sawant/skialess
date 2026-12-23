package replay

import (
	"context"
	"image"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The text color lies beneath a gradient text fill, at its own alpha, and
// shows where the gradient is transparent. Only the transparent left half of
// the gradient is read, so the order of color and opaque gradient is not
// pinned here.

func textUnderPixels(t *testing.T, textColor string) []byte {
	t.Helper()

	html := `<body style="margin:0;background:#fff"><p style="position:absolute;left:8px;top:8px;` +
		`margin:0;width:214px;font-size:22px;font-weight:700;line-height:30px;color:` + textColor + `;` +
		`fill-image:linear-gradient(90deg,transparent 50%,#2563eb 50%)">` + textFillSample + `</p></body>`

	d, err := testDisplayList(context.Background(), html, textFillPageW, 130)
	if err != nil {
		t.Fatal(err)
	}

	img := newParityImage(textFillPageW, 130)
	defer img.Deallocate()

	img.Fill(image.White)
	DrawZoomed(img, d, 1, 0, 0, 0, 0, 0)

	pixels := make([]byte, textFillPageW*130*4)
	img.ReadPixels(pixels)

	return pixels
}

// textUnderCheck wants the glyphs of the left half in red at alpha over white:
// red stays full, and green and blue drop no lower than 255*(1-alpha), which
// fully covered pixels reach.
func textUnderCheck(t *testing.T, pixels []byte, alpha float64) {
	t.Helper()

	const tol = 6

	floor := 255 * (1 - alpha)
	core, wrong := 0, 0

	for y := range 130 {
		for x := range 100 {
			i := (y*textFillPageW + x) * 4
			r, g, b := float64(pixels[i]), float64(pixels[i+1]), float64(pixels[i+2])

			if r < 255-tol || g < floor-tol || b < floor-tol {
				wrong++
			} else if g < floor+tol && b < floor+tol {
				core++
			}
		}
	}

	if core < 100 || wrong > 0 {
		t.Errorf("alpha %v: %d fully covered pixels in the text color, %d off-color pixels", alpha, core, wrong)
	}
}

func TestGPUTextFillUnderColor(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	check := func() {
		// Same text twice with only the color's alpha changed, so a cached
		// run for one must not serve the other.
		textUnderCheck(t, textUnderPixels(t, "rgba(255,0,0,0.5)"), 0.5)
		textUnderCheck(t, textUnderPixels(t, "#f00"), 1)
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}
