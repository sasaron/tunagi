// Package compose implements [api.Service] by calling the container CLI of
// Apple container.
//
// The container CLI must be on PATH and started with `container system
// start`, and the DNS domain must be registered once with `tunagi system
// setup`. The service does not check either; `tunagi doctor` does.
package compose

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/compose"
	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/naming"
	"github.com/sasaron/tunagi/pkg/api"
)

// NewComposeService returns a Service that writes command output to out and
// progress and warnings to errOut.
func NewComposeService(out, errOut io.Writer) api.Service {
	return &service{impl: compose.Service{
		Client: container.Client{Runner: container.Exec{}},
		Out:    out,
		Err:    errOut,
	}}
}

type service struct {
	impl compose.Service
}

var _ api.Service = (*service)(nil)

func (s *service) Load(ctx context.Context, o api.ProjectOptions) (*types.Project, api.Settings, error) {
	p, st, err := loader.ResolveChecked(ctx, loader.Request{
		Files:       o.Files,
		ProjectName: o.ProjectName,
		Profiles:    o.Profiles,
		EnvFiles:    o.EnvFiles,
		ProjectDir:  o.ProjectDir,
		AuxFile:     o.TunagiFile,
		Worktree:    o.Worktree,
		Services:    o.Services,
	}, s.impl.Err)
	return p, st.Settings, err
}

func (s *service) Up(ctx context.Context, p *types.Project, st api.Settings, o api.UpOptions) ([]api.Container, error) {
	if err := check(st); err != nil {
		return nil, err
	}
	desired, err := s.impl.Up(ctx, p, st, o)
	out := make([]api.Container, 0, len(desired))
	for _, c := range desired {
		out = append(out, api.Container{Name: c.Name, Service: c.Service, Oneshot: c.Oneshot})
	}
	return out, err
}

func (s *service) PlanUp(ctx context.Context, p *types.Project, st api.Settings, o api.UpOptions) (api.Plan, error) {
	if err := check(st); err != nil {
		return api.Plan{}, err
	}
	plan, err := s.impl.PlanUp(ctx, p, st, o)
	return plan.API(), err
}

func (s *service) Down(ctx context.Context, projectName string, st api.Settings, volumes bool) error {
	if err := check(st); err != nil {
		return err
	}
	return s.impl.Down(ctx, projectName, st, volumes)
}

func (s *service) Start(ctx context.Context, projectName string, services []string) error {
	return s.impl.StartServices(ctx, projectName, services)
}

func (s *service) Stop(ctx context.Context, projectName string, services []string) error {
	return s.impl.StopServices(ctx, projectName, services)
}

func (s *service) Pull(ctx context.Context, p *types.Project, services []string) error {
	return s.impl.Pull(ctx, p, services)
}

func (s *service) Run(ctx context.Context, p *types.Project, st api.Settings, service string, o api.RunOptions, stdio api.Streams) (int, error) {
	if err := check(st); err != nil {
		return 1, err
	}
	if o.Name == "" {
		suffix := make([]byte, 3)
		if _, err := rand.Read(suffix); err != nil {
			return 1, err
		}
		o.Name = naming.Oneoff(p.Name, service, hex.EncodeToString(suffix))
	}
	return s.impl.RunOneoff(ctx, p, st, service, o, stdio)
}

func (s *service) Exec(ctx context.Context, projectName, service string, o api.ExecOptions, stdio api.Streams) (int, error) {
	if o.Index == 0 {
		o.Index = 1
	}
	return s.impl.Exec(ctx, projectName, service, o, stdio)
}

func (s *service) Ps(ctx context.Context, projectName string, all bool) error {
	return s.impl.Ps(ctx, projectName, all)
}

func (s *service) Logs(ctx context.Context, projectName string, services []string, o api.LogOptions) error {
	return s.impl.Logs(ctx, projectName, services, o)
}

func (s *service) FollowLogs(ctx context.Context, containers []string, o api.LogOptions) error {
	return s.impl.FollowLogs(ctx, containers, o)
}

// check rejects settings that would put files in the wrong place: without
// DataDir, Down would remove paths relative to the current directory.
func check(st api.Settings) error {
	var errs []error
	if st.DataDir == "" {
		errs = append(errs, errors.New("settings: DataDir is empty"))
	}
	if st.Domain == "" {
		errs = append(errs, errors.New("settings: Domain is empty"))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%w; use the settings Service.Load returns", errors.Join(errs...))
	}
	return nil
}
