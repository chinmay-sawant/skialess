package masking

import (
	"bytes"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
)

func TestDrawFontLeavesWholeSizesAndJunkAlone(t *testing.T) {
	for name, size := range map[string]float64{"whole": 12, "zero": 0} {
		if got := DrawSize(gomono.TTF, size); got != size {
			t.Errorf("%s: DrawSize = %v", name, got)
		}
	}

	junk := []byte("not a font at all")
	if DrawSize(junk, 9.5) != 9.5 || !bytes.Equal(DrawFont(junk, 9.5), junk) {
		t.Error("junk was rescaled")
	}

	before := append([]byte(nil), gomono.TTF...)
	if DrawSize(gomono.TTF, 9.5) != 10 || bytes.Equal(DrawFont(gomono.TTF, 9.5), before) {
		t.Error("9.5px was not rescaled")
	}

	if !bytes.Equal(gomono.TTF, before) {
		t.Error("input was written to")
	}
}
