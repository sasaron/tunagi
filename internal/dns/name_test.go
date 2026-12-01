package dns

import (
	"strings"
	"testing"
)

func TestLabel(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "shop", want: "shop"},
		{in: "my-app2", want: "my-app2"},
		{in: "my_app", want: "my_app"},
		{in: "db_main", want: "db_main"},
		{in: "My-App", want: "my-app"},
		{in: "feature/login", want: "feature-login"},
	}
	for _, tt := range tests {
		got := Label(tt.in)
		if got != tt.want {
			t.Errorf("Label(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLabelKeepsLongNamesApart(t *testing.T) {
	a, b := Label(strings.Repeat("a", 70)+"1"), Label(strings.Repeat("a", 70)+"2")
	if a == b {
		t.Fatalf("both got %q", a)
	}
}

func TestLabelFitsLength(t *testing.T) {
	got := Label(strings.Repeat("a", 100))
	if len(got) > 63 {
		t.Fatalf("len = %d, want <= %d", len(got), 63)
	}
}

func TestLabelNeverEmpty(t *testing.T) {
	a, b := Label("ログイン"), Label("ブランチ")
	if a == "" || b == "" || a == b {
		t.Fatalf("got %q and %q", a, b)
	}
}
