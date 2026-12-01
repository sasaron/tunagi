package compose

import (
	"context"
	"fmt"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/settings"
)

func (e Service) RunOneoff(ctx context.Context, p *types.Project, s settings.Settings, service string, o api.RunOptions, stdio api.Streams) (int, error) {
	if _, ok := p.Services[service]; !ok {
		return 1, fmt.Errorf("no such service: %s", service)
	}
	target, err := p.WithSelectedServices([]string{service})
	if err != nil {
		return 1, err
	}
	opts := reconcileOptions{keepOthers: true, skipService: service, waitFor: service, noContainers: o.NoDeps}
	if o.NoDeps {
		opts.waitFor = ""
	}
	if _, err := e.converge(ctx, target, s, opts); err != nil {
		return 1, err
	}
	labels, err := e.networkLabels(ctx)
	if err != nil {
		return 1, err
	}
	c, err := convertOneoff(p, s, service, labels, o)
	if err != nil {
		return 1, err
	}
	return exitStatus(e.Client.Runner.Run(ctx, c.Run, stdio.In, stdio.Out, stdio.Err))
}
