package compose

import (
	"context"
	"fmt"

	"github.com/sasaron/tunagi/internal/compose"
	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/settings"
)

func requireDNS(ctx context.Context, e compose.Service, s settings.Settings) error {
	if err := requireSupported(ctx, e); err != nil {
		return err
	}
	registered, err := dns.Registered(ctx, e.Client, s.Domain)
	if err != nil || registered {
		return err
	}
	return fmt.Errorf("the DNS domain %s is not registered; containers can't find each other by name until you run once:\n\n  tunagi system setup", s.Domain)
}

func requireSupported(ctx context.Context, e compose.Service) error {
	version, err := e.Client.Version(ctx)
	if err != nil {
		return fmt.Errorf("can't run container (is Apple container installed and started? try `container system start`): %w", err)
	}
	if !container.Supported(version) {
		return fmt.Errorf("container %s is too old; tunagi needs %s or later", version, container.MinimumVersion)
	}
	return nil
}

func (g *globalFlags) request(services []string) loader.Request {
	return loader.Request{
		Files:       g.files,
		ProjectName: g.name,
		Profiles:    g.profiles,
		EnvFiles:    g.envFiles,
		ProjectDir:  g.projectDir,
		AuxFile:     g.auxFile,
		Worktree:    g.worktree,
		Services:    services,
	}
}
