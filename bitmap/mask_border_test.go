package bitmap_test

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

// maskBorderPage is a red box framed by a 3x3 source with a clear centre.
const maskBorderPage = `<body style="margin:0;background:#fff"><div style="width:100px;height:70px;` +
	`background:#c00;mask-border:url(data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAB4AAAAeCAYAAAA7MK6iAAAAMUlEQVR4nO3NsQkAMAwEsd9/aWeFEBzsQgdXK0lqaDAYDP4P3wYGg8F74O7BYDD47QNl0B0O5+jvdQAAAABJRU5ErkJggg==) 10 / 20px"></div></body>`

// TestMaskBorderKeepsFrameDropsCentre: layout hands the frame over as a mask
// layer on the group, so the box shows only its edges.
func TestMaskBorderKeepsFrameDropsCentre(t *testing.T) {
	t.Parallel()

	d, err := testDisplayListWithImages(context.Background(), maskBorderPage, 120, 90, func(string) ([]byte, error) {
		return base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAB4AAAAeCAYAAAA7MK6iAAAAMUlEQVR4nO3NsQkAMAwEsd9/aWeFEBzsQgdXK0lqaDAYDP4P3wYGg8F74O7BYDD47QNl0B0O5+jvdQAAAABJRU5ErkJggg==")
	})
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(d)
	if err != nil {
		t.Fatal(err)
	}

	if got := nrgbaAt(img, 5, 5); got.G > 40 {
		t.Errorf("frame pixel = %v, want the red box", got)
	}

	if got := nrgbaAt(img, 50, 35); got.G < 250 {
		t.Errorf("centre pixel = %v, want masked away", got)
	}
}
