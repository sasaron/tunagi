package compose

import (
	"context"
	"fmt"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/loader"
)

func requireDNS(ctx context.Context, domain string) error {
	if err := requireSupported(ctx); err != nil {
		return err
	}
	registered, err := dns.Registered(ctx, newClient(), domain)
	if err != nil || registered {
		return err
	}
	return fmt.Errorf("the DNS domain %s is not registered; containers can't find each other by name until you run once:\n\n  tunagi system setup", domain)
}

func requireSupported(ctx context.Context) error {
	version, err := newClient().Version(ctx)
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
