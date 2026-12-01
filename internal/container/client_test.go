package container

import "testing"

func TestSupported(t *testing.T) {
	tests := map[string]bool{
		"1.6.0":  true,
		"1.7.1":  true,
		"2.0.0":  true,
		"1.5.9":  false,
		"0.12.3": false,
		"1.6":    true,
		"abc":    false,
	}
	for v, want := range tests {
		if got := Supported(v); got != want {
			t.Errorf("Supported(%q) = %v, want %v", v, got, want)
		}
	}
}
