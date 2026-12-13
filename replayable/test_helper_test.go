package replayable_test

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

type testState struct {
	Focus string
}

func displayList(t *testing.T, source string, width, height int) *layout.Display {
	t.Helper()

	return displayListState(t, source, width, height, testState{})
}

func displayListState(t *testing.T, source string, width, height int, state testState) *layout.Display {
	t.Helper()
	ctx := context.Background()
	doc, err := html.Parse([]byte(source))
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styled, err := css.Apply(ctx, doc, css.Options{
		WidthPx:  width,
		HeightPx: height,
		Media:    "screen",
		Focus:    state.Focus,
	})
	if err != nil {
		t.Fatalf("css.Apply: %v", err)
	}
	display, err := layout.DisplayListOptions(ctx, styled, layout.Options{})
	if err != nil {
		t.Fatalf("layout.DisplayListOptions: %v", err)
	}

	return display
}
