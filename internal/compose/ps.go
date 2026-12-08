package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/pkg/api"
)

func (e Service) Ps(ctx context.Context, projectName string, all bool) error {
	containers, err := e.projectContainers(ctx, projectName)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(e.Out, 0, 4, 3, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tSERVICE\tSTATE\tPORTS")
	for _, c := range containers {
		if !all && !c.Running() {
			continue
		}
		var ports []string
		for _, p := range c.Ports {
			ports = append(ports, fmt.Sprintf("%s:%d->%d/%s", p.HostAddress, p.HostPort, p.ContainerPort, p.Proto))
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", c.ID, c.Labels[api.LabelService], c.State, strings.Join(ports, ", "))
	}
	return w.Flush()
}

func (e Service) serviceContainers(ctx context.Context, projectName string, services []string) ([]container.Container, error) {
	containers, err := e.projectContainers(ctx, projectName)
	if err != nil {
		return nil, err
	}
	var out []container.Container
	for _, c := range containers {
		if c.Labels[api.LabelOneoff] == "True" {
			continue
		}
		if len(services) == 0 || slices.Contains(services, c.Labels[api.LabelService]) {
			out = append(out, c)
		}
	}
	return out, nil
}
