// Package settings reads config.toml and tunagi.toml.
package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/pkg/api"
)

const (
	FileName         = "tunagi.toml"
	DefaultDomain    = "tunagi.internal"
	DefaultProxyPort = 8080
)

// Settings are the public settings plus the ones only the CLI and the loader use.
type Settings struct {
	api.Settings
	ProxyPort int
	Worktree  bool
}

type defaults struct {
	Memory string `toml:"memory"`
	CPUs   int    `toml:"cpus"`
}

type userFile struct {
	Domain string `toml:"domain"`
	Proxy  struct {
		Port int `toml:"port"`
	} `toml:"proxy"`
	Defaults defaults `toml:"defaults"`
}

type repoFile struct {
	Defaults defaults `toml:"defaults"`
	Worktree struct {
		Enabled bool `toml:"enabled"`
	} `toml:"worktree"`
}

func Load(userPath, repoPath string) (Settings, error) {
	dataDir, err := paths.DataDir()
	if err != nil {
		return Settings{}, err
	}
	s := Settings{Domain: DefaultDomain, DataDir: dataDir, ProxyPort: DefaultProxyPort}

	var u userFile
	if err := decode(userPath, &u); err != nil {
		return Settings{}, err
	}
	if u.Domain != "" {
		s.Domain = u.Domain
	}
	if u.Proxy.Port != 0 {
		s.ProxyPort = u.Proxy.Port
	}
	apply(&s, u.Defaults)

	var r repoFile
	if err := decode(repoPath, &r); err != nil {
		return Settings{}, err
	}
	apply(&s, r.Defaults)
	s.Worktree = r.Worktree.Enabled
	return s, nil
}

func apply(s *Settings, d defaults) {
	if d.Memory != "" {
		s.Memory = d.Memory
	}
	if d.CPUs != 0 {
		s.CPUs = d.CPUs
	}
}

func decode(path string, v any) error {
	if path == "" {
		return nil
	}
	md, err := toml.DecodeFile(path, v)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return fmt.Errorf("%s: unknown or not allowed here: %s", path, strings.Join(keys, ", "))
	}
	return nil
}
