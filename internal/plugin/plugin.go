// Package plugin installs tunagi as a CLI plugin of Apple container, so that `container compose`
// runs tunagi.
//
// Apple container (1.6.0 to 1.7.1) looks for a CLI plugin named <name> in
// <installRoot>/libexec/container-plugins/<name>, a directory with a config.toml and the
// executable bin/<name>, and execs that executable with the arguments that follow <name>. The
// directory may be a symbolic link. tunagi keeps the directory in its data directory and links it
// into the plugin directory, so uninstalling removes only what tunagi made.
package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Name is the subcommand of container that runs tunagi.
const Name = "compose"

const config = `abstract = "Run compose files with compose networking (tunagi)"
author = "tunagi"
`

// Dir returns the plugin directory that container reads for the install root of its running
// system service. container resolves symbolic links in this path, so the result is resolved as
// far as it exists.
func Dir(installRoot string) (string, error) {
	libexec, err := filepath.EvalSymlinks(filepath.Join(installRoot, "libexec"))
	if err != nil {
		return "", fmt.Errorf("find container's libexec directory: %w", err)
	}
	dir := filepath.Join(libexec, "container-plugins")
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved, nil
	}
	return dir, nil
}

// Versioned reports whether dir belongs to one Homebrew version of container, which
// `brew upgrade` replaces.
func Versioned(dir string) bool {
	return strings.Contains(dir, "/Cellar/")
}

// Install writes the plugin into own and links it as Name in pluginsDir. exe is the tunagi
// executable the plugin runs.
func Install(pluginsDir, own, exe string) error {
	if err := os.MkdirAll(filepath.Join(own, "bin"), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(own, "config.toml"), []byte(config), 0o600); err != nil {
		return err
	}
	bin := filepath.Join(own, "bin", Name)
	if err := os.Remove(bin); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Symlink(exe, bin); err != nil {
		return err
	}

	link := filepath.Join(pluginsDir, Name)
	switch target, err := os.Readlink(link); {
	case err == nil && target == own:
		return nil
	case err == nil, !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s already exists and was not made by tunagi; remove it to install the plugin", link)
	}
	// Like the libexec directory it is in, the plugin directory is readable by every user of the Mac.
	if err := os.MkdirAll(pluginsDir, 0o755); err != nil { //nolint:gosec // G301: see the comment above
		return writeError(pluginsDir, err)
	}
	if err := os.Symlink(own, link); err != nil {
		return writeError(pluginsDir, err)
	}
	return nil
}

func writeError(dir string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w; make %s writable for your user, for example with `sudo mkdir -p %s && sudo chown $USER %s`", err, dir, dir, dir)
	}
	return err
}

// Uninstall removes the link in pluginsDir if it points to own, and then own. It reports whether
// a link was removed.
func Uninstall(pluginsDir, own string) (bool, error) {
	link := filepath.Join(pluginsDir, Name)
	removed := false
	if target, err := os.Readlink(link); err == nil && target == own {
		if err := os.Remove(link); err != nil {
			return false, err
		}
		removed = true
	}
	return removed, os.RemoveAll(own)
}

// CommandName returns how the user invoked tunagi: `container compose` when argv0 is a plugin
// executable, which container passes as <plugins>/<name>/bin/<name>, and `tunagi` otherwise.
func CommandName(argv0 string) string {
	bin := filepath.Dir(argv0)
	if filepath.Base(bin) == "bin" && filepath.Base(filepath.Dir(filepath.Dir(bin))) == "container-plugins" {
		return "container " + filepath.Base(argv0)
	}
	return "tunagi"
}
