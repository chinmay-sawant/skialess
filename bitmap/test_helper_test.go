package bitmap_test

import (
	"context"
	"fmt"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

func testDisplayList(ctx context.Context, source string, width, height int) (*layout.Display, error) {
	return testDisplayListWithImages(ctx, source, width, height, nil)
}

func testDisplayListWithImages(
	ctx context.Context,
	source string,
	width, height int,
	images func(string) ([]byte, error),
) (*layout.Display, error) {
	doc, err := html.Parse([]byte(source))
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	styled, err := css.Apply(ctx, doc, css.Options{
		WidthPx:  width,
		HeightPx: height,
		Media:    "screen",
	})
	if err != nil {
		return nil, fmt.Errorf("css: %w", err)
	}
	display, err := layout.DisplayListOptions(ctx, styled, layout.Options{
		Images: images,
	})
	if err != nil {
		return nil, fmt.Errorf("display: %w", err)
	}
	return display, nil
}
