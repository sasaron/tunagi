package compose

import (
	"context"
	"fmt"
	"slices"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/naming"
)

func (e Service) Exec(ctx context.Context, projectName, service string, o api.ExecOptions, stdio api.Streams) (int, error) {
	name := naming.Container(projectName, service, o.Index)
	containers, err := e.projectContainers(ctx, projectName)
	if err != nil {
		return 1, err
	}
	if !slices.ContainsFunc(containers, func(c container.Container) bool {
		return c.ID == name && c.Running() && c.Labels[api.LabelService] == service
	}) {
		return 1, fmt.Errorf("service %s is not running (container %s)", service, name)
	}
	return exitStatus(e.Client.Runner.Run(ctx, execCommand(name, o), stdio.In, stdio.Out, stdio.Err))
}

func execCommand(name string, o api.ExecOptions) Command {
	cmd := Command{"container", "exec", "-i"}
	if o.TTY {
		cmd = append(cmd, "-t")
	}
	for _, kv := range o.Env {
		cmd = append(cmd, "-e", kv)
	}
	if o.Workdir != "" {
		cmd = append(cmd, "-w", o.Workdir)
	}
	if o.User != "" {
		cmd = append(cmd, "-u", o.User)
	}
	return append(append(cmd, name), o.Command...)
}
