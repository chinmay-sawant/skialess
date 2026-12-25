package masking

import (
	"encoding/binary"
	"math"
)

// maxUnitsPerEm is the largest em the OpenType head table may declare.
const maxUnitsPerEm = 16384

// DrawSize is the size to ask of a face that draws data at size, and
// DrawFont the data that face must be built from. Use both or neither.
//
// go-text shapes at the size rounded up to a whole pixel while outlines are
// scaled by the size itself, so 9.5px text is laid out with the advances of
// 10px. A font whose em is larger in the ratio 10/9.5, drawn at 10px, has the
// outlines of 9.5px and the advances to match.
//
// A whole size, or data that is not a single sfnt font, stays as it is.
func DrawSize(data []byte, size float64) float64 {
	if _, _, ok := scaledEm(data, size); !ok {
		return size
	}

	return math.Ceil(size)
}

// DrawFont returns data rescaled for DrawSize. The input is never written to.
func DrawFont(data []byte, size float64) []byte {
	at, em, ok := scaledEm(data, size)
	if !ok {
		return data
	}

	scaled := append([]byte(nil), data...)
	binary.BigEndian.PutUint16(scaled[at:], em)

	return scaled
}

// scaledEm is where unitsPerEm sits and what a fractional size turns it into.
func scaledEm(data []byte, size float64) (at int, em uint16, ok bool) {
	whole := math.Ceil(size)
	if size <= 0 || whole == size {
		return 0, 0, false
	}

	at = unitsPerEmOffset(data)
	if at < 0 {
		return 0, 0, false
	}

	scaled := math.Round(float64(binary.BigEndian.Uint16(data[at:])) * whole / size)
	if scaled > maxUnitsPerEm {
		return 0, 0, false
	}

	return at, uint16(scaled), true
}

// unitsPerEmOffset finds head.unitsPerEm through the sfnt table directory,
// or returns -1.
func unitsPerEmOffset(data []byte) int {
	const header, record, field = 12, 16, 18

	if len(data) < header || string(data[:4]) == "ttcf" {
		return -1
	}

	tables := int(binary.BigEndian.Uint16(data[4:]))
	for i := range tables {
		at := header + i*record
		if at+record > len(data) {
			return -1
		}

		if string(data[at:at+4]) != "head" {
			continue
		}

		offset := int(binary.BigEndian.Uint32(data[at+8:]))
		if offset < 0 || offset+field+2 > len(data) {
			return -1
		}

		return offset + field
	}

	return -1
}
