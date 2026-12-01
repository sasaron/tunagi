package volume

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sasaron/tunagi/internal/paths"
)

type Released struct {
	Name   string
	KeptBy []string
}

func ownersFile(dir string) string { return dir + ".projects" }

func readOwners(dir string) ([]string, error) {
	b, err := os.ReadFile(ownersFile(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return strings.Fields(string(b)), err
}

func writeOwners(dir string, owners []string) error {
	if len(owners) == 0 {
		return os.Remove(ownersFile(dir))
	}
	return os.WriteFile(ownersFile(dir), []byte(strings.Join(owners, "\n")+"\n"), 0o644)
}

func AddOwner(dir, project string) error {
	owners, err := readOwners(dir)
	if err != nil || slices.Contains(owners, project) {
		return err
	}
	return writeOwners(dir, append(owners, project))
}

// Release removes a shared directory only when no other project still uses it.
func Release(dataDir, project string) ([]Released, error) {
	files, err := filepath.Glob(filepath.Join(paths.SharedVolumes(dataDir), "*.projects"))
	if err != nil {
		return nil, err
	}
	var out []Released
	for _, f := range files {
		r, err := release(strings.TrimSuffix(f, ".projects"), project)
		if err != nil {
			return out, err
		}
		if r != nil {
			out = append(out, *r)
		}
	}
	return out, nil
}

func release(dir, project string) (*Released, error) {
	owners, err := readOwners(dir)
	if err != nil || !slices.Contains(owners, project) {
		return nil, err
	}
	owners = slices.DeleteFunc(owners, func(o string) bool { return o == project })
	if err := writeOwners(dir, owners); err != nil {
		return nil, err
	}
	if len(owners) == 0 {
		if err := os.RemoveAll(dir); err != nil {
			return nil, err
		}
	}
	return &Released{Name: filepath.Base(dir), KeptBy: owners}, nil
}
