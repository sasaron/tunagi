package hash

import "testing"

func TestOf(t *testing.T) {
	if Of("ab", "c") == Of("a", "bc") {
		t.Error("parts that join to the same text got the same hash")
	}
	if first, second := Of("a", "b"), Of("a", "b"); first != second {
		t.Error("the same parts got different hashes")
	}
}
