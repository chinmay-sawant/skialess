package replay

import (
	"context"
	"encoding/base64"
	"image"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestGPUMaskBorder: the replay painter applies the mask-border frame too.
func TestGPUMaskBorder(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	const page = `<body style="margin:0;background:#fff"><div style="width:100px;height:70px;` +
		`background:#c00;mask-border:url(data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAB4AAAAeCAYAAAA7MK6iAAAAMUlEQVR4nO3NsQkAMAwEsd9/aWeFEBzsQgdXK0lqaDAYDP4P3wYGg8F74O7BYDD47QNl0B0O5+jvdQAAAABJRU5ErkJggg==) 10 / 20px"></div></body>`

	check := func() {
		d, err := testDisplayListState(context.Background(), page, 120, 90, testState{
			Images: func(string) ([]byte, error) {
				return base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAB4AAAAeCAYAAAA7MK6iAAAAMUlEQVR4nO3NsQkAMAwEsd9/aWeFEBzsQgdXK0lqaDAYDP4P3wYGg8F74O7BYDD47QNl0B0O5+jvdQAAAABJRU5ErkJggg==")
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		img := newParityImage(120, 90)
		defer img.Deallocate()

		img.Fill(image.White)
		DrawZoomed(img, d, 1, 0, 0, 0, 0, 0)

		pixels := make([]byte, 120*90*4)
		img.ReadPixels(pixels)

		if g := pixels[(5*120+5)*4+1]; g > 40 {
			t.Errorf("frame green = %d, want the red box", g)
		}

		if g := pixels[(35*120+50)*4+1]; g < 250 {
			t.Errorf("centre green = %d, want masked away", g)
		}
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}
