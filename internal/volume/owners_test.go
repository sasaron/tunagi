package volume

import (
	"os"
	"slices"
	"testing"

	"github.com/sasaron/tunagi/internal/paths"
)

func TestSharedDirIsRemovedByItsLastProject(t *testing.T) {
	data := t.TempDir()
	dir := paths.SharedVolume(data, "cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b"} {
		if err := AddOwner(dir, p); err != nil {
			t.Fatal(err)
		}
	}
	released, err := Release(data, "a")
	if err != nil || len(released) != 1 || !slices.Equal(released[0].KeptBy, []string{"b"}) {
		t.Fatalf("released %v err %v", released, err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("dir removed while b still uses it: %v", err)
	}
	if _, err := Release(data, "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("dir kept after its last project: %v", err)
	}
}
