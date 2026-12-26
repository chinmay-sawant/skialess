package replay

import (
	"context"
	"testing"
)

// Layout measures a missing character as '?', so the GPU painter draws one.
func TestMissingGlyphDrawsAsQuestionMark(t *testing.T) {
	t.Parallel()

	d, err := testDisplayList(context.Background(), `<body><p>a&#x10000;</p></body>`, 120, 60)
	if err != nil {
		t.Fatal(err)
	}

	op := firstTextOp(d)
	if op == nil {
		t.Fatal("no text operation")
	}

	if got := textContent(op); got != "a?" {
		t.Fatalf("content = %q, want %q", got, "a?")
	}
}
