package bitmap

import "testing"

func TestReorderPreBase(t *testing.T) {
	for in, want := range map[string]string{
		"गिनती":  "िगनती",
		"निकल":   "िनकल",
		"स्थिति": "िस्थित",
		"फ़िर":   "िफ़र",
		"hello":  "hello",
	} {
		if got := reorderPreBase(in); got != want {
			t.Errorf("reorderPreBase(%q) = %q, want %q", in, got, want)
		}
	}
}
