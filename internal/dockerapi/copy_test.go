package dockerapi

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func archive(t *testing.T, headers ...*tar.Header) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range headers {
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := w.Write(bytes.Repeat([]byte("x"), int(h.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestUntarWritesFiles(t *testing.T) {
	dir := t.TempDir()
	b := archive(t,
		&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755},
		&tar.Header{Name: "./var/rapid/init", Typeflag: tar.TypeReg, Mode: 0o755, Size: 1},
	)
	if _, err := untar(b, dir, "/"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "var", "rapid", "init")); err != nil {
		t.Fatal(err)
	}
}

func TestUntarRefusesLinks(t *testing.T) {
	b := archive(t, &tar.Header{Name: "evil", Typeflag: tar.TypeSymlink, Linkname: "/etc"})
	if _, err := untar(b, t.TempDir(), "/"); err == nil {
		t.Fatal("untar() accepted a symlink")
	}
}

func TestUntarKeepsTraversalInside(t *testing.T) {
	dir := t.TempDir()
	b := archive(t, &tar.Header{Name: "../../escape", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	if _, err := untar(b, dir, "/"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); err != nil {
		t.Fatalf("entry was not kept under dir: %v", err)
	}
}

func TestUntarPutsUnderDest(t *testing.T) {
	dir := t.TempDir()
	b := archive(t, &tar.Header{Name: "../handler.py", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	if _, err := untar(b, dir, "/var/task"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "var", "task", "handler.py")); err != nil {
		t.Fatal(err)
	}
}
