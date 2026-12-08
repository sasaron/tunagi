package loader

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/internal/settings"
	"github.com/sasaron/tunagi/internal/validator"
	"github.com/sasaron/tunagi/internal/worktree"
)

type Request struct {
	Files       []string
	ProjectName string
	Profiles    []string
	EnvFiles    []string
	ProjectDir  string
	AuxFile     string
	Worktree    bool
	Services    []string
}

func (r Request) composeDir() string {
	switch {
	case r.ProjectDir != "":
		return r.ProjectDir
	case len(r.Files) > 0:
		return filepath.Dir(r.Files[0])
	}
	return "."
}

func MachineSettings() (settings.Settings, error) {
	userPath, err := paths.UserConfig()
	if err != nil {
		return settings.Settings{}, err
	}
	return settings.Load(userPath, "")
}

func repoSettingsPath(ctx context.Context, dir string) string {
	if root, ok := worktree.Root(ctx, dir); ok {
		return filepath.Join(root, settings.FileName)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	return filepath.Join(abs, settings.FileName)
}

func loadSettings(ctx context.Context, r Request) (s settings.Settings, suffix string, err error) {
	userPath, err := paths.UserConfig()
	if err != nil {
		return settings.Settings{}, "", err
	}
	s, err = settings.Load(userPath, repoSettingsPath(ctx, r.composeDir()))
	if err != nil {
		return settings.Settings{}, "", err
	}
	if r.Worktree || s.Worktree {
		suffix = worktree.Name(ctx, r.composeDir())
		s.NoPublish = suffix != ""
	}
	return s, suffix, nil
}

func Resolve(ctx context.Context, r Request) (*types.Project, settings.Settings, error) {
	s, suffix, err := loadSettings(ctx, r)
	if err != nil {
		return nil, settings.Settings{}, err
	}
	p, err := Load(ctx, Options{
		WorkingDir:  r.ProjectDir,
		ConfigPaths: r.Files,
		ProjectName: r.ProjectName,
		Profiles:    r.Profiles,
		EnvFiles:    r.EnvFiles,
		Services:    r.Services,
		AuxFile:     r.AuxFile,
		Domain:      s.Domain,
		ProxyPort:   s.ProxyPort,
		NameSuffix:  suffix,
	})
	return p, s, err
}

func ResolveChecked(ctx context.Context, r Request, report io.Writer) (*types.Project, settings.Settings, error) {
	p, s, err := Resolve(ctx, r)
	if err != nil {
		return nil, settings.Settings{}, err
	}
	issues := validator.Validate(p)
	for _, i := range issues {
		_, _ = fmt.Fprintln(report, i)
	}
	if validator.HasError(issues) {
		return nil, settings.Settings{}, errors.New("the compose file uses features tunagi can't reproduce")
	}
	return p, s, nil
}
