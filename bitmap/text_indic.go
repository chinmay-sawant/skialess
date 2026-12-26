package bitmap

import "slices"

// This painter draws one glyph per rune in string order. Indic vowel signs
// that are written left of their consonant are stored after it, so move them
// in front of the cluster. Conjunct ligatures are not formed.

func isPreBaseVowel(r rune) bool {
	switch r {
	case 0x093F, 0x09BF, 0x09C7, 0x09C8, 0x0A3F, 0x0ABF, 0x0B47,
		0x0BC6, 0x0BC7, 0x0BC8, 0x0D46, 0x0D47, 0x0D48, 0x0DD9, 0x0DDA, 0x0DDB:
		return true
	}

	return false
}

// Each Indic block is 128 code points laid out alike: nukta at 0x3C and
// virama at 0x4D, except Sinhala's virama.
func isIndicBlock(r rune) bool { return r >= 0x0900 && r <= 0x0DFF }
func isNukta(r rune) bool      { return isIndicBlock(r) && r&0x7F == 0x3C }
func isVirama(r rune) bool     { return isIndicBlock(r) && r&0x7F == 0x4D || r == 0x0DCA }

func reorderPreBase(s string) string {
	if !slices.ContainsFunc([]rune(s), isPreBaseVowel) {
		return s
	}

	out := []rune(s)
	for i, r := range out {
		if !isPreBaseVowel(r) || i == 0 {
			continue
		}

		start := i - 1
		if start > 0 && isNukta(out[start]) {
			start--
		}

		// Walk back over the consonants a virama joins into one cluster.
		for start >= 2 && isVirama(out[start-1]) {
			start -= 2
			if start > 0 && isNukta(out[start]) {
				start--
			}
		}

		copy(out[start+1:i+1], out[start:i])
		out[start] = r
	}

	return string(out)
}
