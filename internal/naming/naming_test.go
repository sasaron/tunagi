package naming

import (
	"strings"
	"testing"
)

func TestNamesFitAppleContainerLimits(t *testing.T) {
	long := strings.Repeat("p", 60)
	if got := Container(long, "web", 1); len(got) > maxLabel || !strings.HasPrefix(got, "ppp") {
		t.Errorf("Container = %q", got)
	}
	if got := Network(long + "_Backend"); len(got) > maxLabel || got != strings.ToLower(got) {
		t.Errorf("Network = %q", got)
	}
	if Container(long, "web", 1) == Container(long, "web", 2) {
		t.Error("replicas got the same name")
	}
}
