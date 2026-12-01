package hash

import "testing"

func TestOf(t *testing.T) {
	if Of("ab", "c") == Of("a", "bc") {
		t.Error("parts that join to the same text got the same hash")
	}
	if Of("a", "b") != Of("a", "b") {
		t.Error("the same parts got different hashes")
	}
}
