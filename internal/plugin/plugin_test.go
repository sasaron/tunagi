package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAndUninstall(t *testing.T) {
	root := t.TempDir()
	plugins := filepath.Join(root, "libexec", "container-plugins")
	own := filepath.Join(root, "data", "container-plugin", Name)
	exe := filepath.Join(root, "bin", "tunagi")

	for range 2 { // installing twice keeps the link
		if err := Install(plugins, own, exe); err != nil {
			t.Fatal(err)
		}
	}
	if target, err := os.Readlink(filepath.Join(plugins, Name)); err != nil || target != own {
		t.Fatalf("link = %q, %v; want %q", target, err, own)
	}
	if target, err := os.Readlink(filepath.Join(own, "bin", Name)); err != nil || target != exe {
		t.Fatalf("bin = %q, %v; want %q", target, err, exe)
	}
	if b, err := os.ReadFile(filepath.Join(own, "config.toml")); err != nil || !strings.Contains(string(b), "abstract = ") { //nolint:gosec // G304: own is under t.TempDir
		t.Fatalf("config.toml = %q, %v", b, err)
	}

	removed, err := Uninstall(plugins, own)
	if err != nil || !removed {
		t.Fatalf("Uninstall = %v, %v", removed, err)
	}
	for _, p := range []string{filepath.Join(plugins, Name), own} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", p, err)
		}
	}
}

func TestInstallKeepsAnotherPlugin(t *testing.T) {
	root := t.TempDir()
	plugins := filepath.Join(root, "plugins")
	other := filepath.Join(plugins, Name)
	if err := os.MkdirAll(other, 0o750); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(root, "own")
	if err := Install(plugins, own, "/bin/tunagi"); err == nil || !strings.Contains(err.Error(), "not made by tunagi") {
		t.Fatalf("err = %v", err)
	}
	if removed, err := Uninstall(plugins, own); err != nil || removed {
		t.Fatalf("Uninstall = %v, %v", removed, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("the other plugin was removed: %v", err)
	}
}

func TestDirResolvesLinks(t *testing.T) {
	root := t.TempDir()
	cellar := filepath.Join(root, "Cellar", "container", "1.7.1")
	if err := os.MkdirAll(filepath.Join(cellar, "libexec"), 0o750); err != nil {
		t.Fatal(err)
	}
	opt := filepath.Join(root, "opt")
	if err := os.Symlink(cellar, opt); err != nil {
		t.Fatal(err)
	}
	dir, err := Dir(opt)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(cellar, "libexec"))
	if dir != filepath.Join(want, "container-plugins") || !Versioned(dir) {
		t.Fatalf("Dir = %q, Versioned = %v", dir, Versioned(dir))
	}
}

func TestCommandName(t *testing.T) {
	tests := map[string]string{
		"/opt/homebrew/libexec/container-plugins/compose/bin/compose": "container compose",
		"/Users/u/go/bin/tunagi": "tunagi",
		"tunagi":                 "tunagi",
	}
	for argv0, want := range tests {
		if got := CommandName(argv0); got != want {
			t.Errorf("CommandName(%q) = %q, want %q", argv0, got, want)
		}
	}
}
