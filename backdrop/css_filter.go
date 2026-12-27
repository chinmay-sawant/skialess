package backdrop

import (
	"math"
	"strconv"
	"strings"
)

// FilterOp is one replayable CSS filter() function in a group's filter list.
// Supported functions are blur, brightness, contrast, saturate, grayscale,
// sepia, invert, hue-rotate, and opacity.
type FilterOp struct {
	Name   string
	Amount float64 // blur radius in px, angle in radians, or unitless amount
}

const (
	cssFilterPtToPx    = 4.0 / 3.0
	cssFilterDegToRad  = math.Pi / 180.0
	cssFilterGradToRad = math.Pi / 200.0
	cssFilterTurnToRad = 2.0 * math.Pi
)

// ParseCSSFilter parses a CSS filter property list into replayable operations.
// Returns (nil, false) for empty/"none", drop-shadow, or any unknown/invalid
// function so unsupported filters fall back to the bitmap painter.
func ParseCSSFilter(value string) ([]FilterOp, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "none") {
		return nil, false
	}

	calls := splitFilterCalls(value)
	if len(calls) == 0 {
		return nil, false
	}

	ops := make([]FilterOp, 0, len(calls))
	for _, call := range calls {
		name, args, ok := strings.Cut(call, "(")
		if !ok || !strings.HasSuffix(args, ")") {
			return nil, false
		}

		op, ok := parseCSSFilterOp(
			strings.ToLower(strings.TrimSpace(name)),
			strings.TrimSpace(strings.TrimSuffix(args, ")")),
		)
		if !ok {
			return nil, false
		}

		ops = append(ops, op)
	}

	return ops, len(ops) > 0
}

// FilterBlurPx returns the total blur radius in CSS pixels across ops, capped
// at maxBlurPx.
func FilterBlurPx(ops []FilterOp) float64 {
	var total float64
	for _, op := range ops {
		if op.Name == "blur" && op.Amount > 0 {
			total += op.Amount
		}
	}

	return math.Min(total, maxBlurPx)
}

// FilterColorMatrix returns the 3x4 RGB color matrix (channels in 0..1) for a
// color-matrix filter operation. Returns false for blur and opacity.
func FilterColorMatrix(op FilterOp) ([3][4]float32, bool) {
	a := op.Amount

	switch op.Name {
	case "brightness":
		f := float32(a)
		return [3][4]float32{{f, 0, 0, 0}, {0, f, 0, 0}, {0, 0, f, 0}}, true
	case "contrast":
		f := float32(a)
		off := float32(0.5 - 0.5*a)
		return [3][4]float32{{f, 0, 0, off}, {0, f, 0, off}, {0, 0, f, off}}, true
	case "invert":
		s := float32(1 - 2*a)
		off := float32(a)
		return [3][4]float32{{s, 0, 0, off}, {0, s, 0, off}, {0, 0, s, off}}, true
	case "saturate":
		return [3][4]float32{
			{float32(0.213 + 0.787*a), float32(0.715 - 0.715*a), float32(0.072 - 0.072*a), 0},
			{float32(0.213 - 0.213*a), float32(0.715 + 0.285*a), float32(0.072 - 0.072*a), 0},
			{float32(0.213 - 0.213*a), float32(0.715 - 0.715*a), float32(0.072 + 0.928*a), 0},
		}, true
	case "grayscale":
		g := 1 - a
		return [3][4]float32{
			{float32(0.2126 + 0.7874*g), float32(0.7152 - 0.7152*g), float32(0.0722 - 0.0722*g), 0},
			{float32(0.2126 - 0.2126*g), float32(0.7152 + 0.2848*g), float32(0.0722 - 0.0722*g), 0},
			{float32(0.2126 - 0.2126*g), float32(0.7152 - 0.7152*g), float32(0.0722 + 0.9278*g), 0},
		}, true
	case "sepia":
		s := 1 - a
		return [3][4]float32{
			{float32(0.393 + 0.607*s), float32(0.769 - 0.769*s), float32(0.189 - 0.189*s), 0},
			{float32(0.349 - 0.349*s), float32(0.686 + 0.314*s), float32(0.168 - 0.168*s), 0},
			{float32(0.272 - 0.272*s), float32(0.534 - 0.534*s), float32(0.131 + 0.869*s), 0},
		}, true
	case "hue-rotate":
		c, s := math.Cos(a), math.Sin(a)
		return [3][4]float32{
			{float32(0.213 + 0.787*c - 0.213*s), float32(0.715 - 0.715*c - 0.715*s), float32(0.072 - 0.072*c + 0.928*s), 0},
			{float32(0.213 - 0.213*c + 0.143*s), float32(0.715 + 0.285*c + 0.140*s), float32(0.072 - 0.072*c - 0.283*s), 0},
			{float32(0.213 - 0.213*c - 0.787*s), float32(0.715 - 0.715*c + 0.715*s), float32(0.072 + 0.928*c + 0.072*s), 0},
		}, true
	default:
		return [3][4]float32{}, false
	}
}

func splitFilterCalls(value string) []string {
	var parts []string
	depth, start := 0, 0
	add := func(end int) {
		if part := strings.TrimSpace(value[start:end]); part != "" {
			parts = append(parts, part)
		}
	}

	for i := range len(value) {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ', '\t', '\n', '\r', '\f':
			if depth == 0 {
				add(i)
				start = i + 1
			}
		}
	}

	add(len(value))
	return parts
}

func parseCSSFilterOp(name, args string) (FilterOp, bool) {
	op := FilterOp{Name: name}
	var ok bool

	switch name {
	case "blur":
		op.Amount, ok = parseCSSFilterLength(args)
		ok = ok && op.Amount >= 0
		op.Amount = math.Min(op.Amount, maxBlurPx)
	case "hue-rotate":
		op.Amount, ok = parseCSSFilterAngle(args)
	case "brightness", "contrast", "saturate", "grayscale", "sepia", "invert", "opacity":
		op.Amount, ok = parseCSSFilterAmount(args)
		if name == "grayscale" || name == "sepia" || name == "invert" || name == "opacity" {
			op.Amount = math.Min(op.Amount, 1)
		}
	default:
		return op, false
	}

	return op, ok
}

func parseCSSFilterAmount(args string) (float64, bool) {
	if args == "" {
		return 1, true
	}

	scale := 1.0
	if strings.HasSuffix(args, "%") {
		args, scale = strings.TrimSuffix(args, "%"), 0.01
	}

	v, err := strconv.ParseFloat(args, 64)
	return v * scale, err == nil && v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func parseCSSFilterLength(value string) (float64, bool) {
	if value == "" {
		return 0, true
	}

	low := strings.ToLower(value)
	scale := 1.0
	switch {
	case strings.HasSuffix(low, "px"):
		low = strings.TrimSuffix(low, "px")
	case strings.HasSuffix(low, "pt"):
		low, scale = strings.TrimSuffix(low, "pt"), cssFilterPtToPx
	case low == "0":
		return 0, true
	default:
		return 0, false
	}

	v, err := strconv.ParseFloat(strings.TrimSpace(low), 64)
	return v * scale, err == nil && v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func parseCSSFilterAngle(value string) (float64, bool) {
	if value == "" {
		return 0, true
	}

	low := strings.ToLower(value)
	scale := 1.0
	switch {
	case strings.HasSuffix(low, "deg"):
		low, scale = strings.TrimSuffix(low, "deg"), cssFilterDegToRad
	case strings.HasSuffix(low, "rad"):
		low = strings.TrimSuffix(low, "rad")
	case strings.HasSuffix(low, "grad"):
		low, scale = strings.TrimSuffix(low, "grad"), cssFilterGradToRad
	case strings.HasSuffix(low, "turn"):
		low, scale = strings.TrimSuffix(low, "turn"), cssFilterTurnToRad
	case low == "0":
		return 0, true
	default:
		return 0, false
	}

	v, err := strconv.ParseFloat(strings.TrimSpace(low), 64)
	return v * scale, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}
