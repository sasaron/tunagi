package compose

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/internal/volume"
	"github.com/sasaron/tunagi/pkg/api"
)

func (e Service) Down(ctx context.Context, projectName string, s api.Settings, volumes bool) error {
	if err := e.removeContainers(ctx, projectName); err != nil {
		return err
	}
	if err := e.removeNetworks(ctx, projectName); err != nil {
		return err
	}
	if err := os.RemoveAll(paths.Project(s.DataDir, projectName)); err != nil {
		return err
	}
	if !volumes {
		return nil
	}
	if err := e.releaseSharedDirs(s.DataDir, projectName); err != nil {
		return err
	}
	return e.removeVolumes(ctx, projectName)
}

func (e Service) removeContainers(ctx context.Context, projectName string) error {
	containers, err := e.projectContainers(ctx, projectName)
	if err != nil {
		return err
	}
	// Containers a service started through the Docker API hold the project's networks.
	started, err := e.dockerAPIContainers(ctx, projectName)
	if err != nil {
		return err
	}
	containers = append(started, containers...)
	for _, c := range containers {
		fmt.Fprintf(e.Err, "Container %s Removing\n", c.ID)
		if err := e.run(ctx, Command{"container", "delete", "--force", c.ID}); err != nil && !errors.Is(err, api.ErrNotFound) {
			return err
		}
	}
	return nil
}

func (e Service) removeNetworks(ctx context.Context, projectName string) error {
	networks, err := e.Client.Networks(ctx)
	if err != nil {
		return err
	}
	for _, n := range networks {
		if n.Labels[api.LabelProject] != projectName {
			continue
		}
		fmt.Fprintf(e.Err, "Network %s Removing\n", n.Name)
		if err := e.run(ctx, Command{"container", "network", "delete", n.Name}); err != nil {
			return err
		}
	}
	return nil
}

func (e Service) removeVolumes(ctx context.Context, projectName string) error {
	volumes, err := e.Client.Volumes(ctx)
	if err != nil {
		return err
	}
	for _, v := range volumes {
		if v.Labels[api.LabelProject] != projectName {
			continue
		}
		fmt.Fprintf(e.Err, "Volume %s Removing\n", v.Name)
		if err := e.run(ctx, Command{"container", "volume", "delete", v.Name}); err != nil {
			return err
		}
	}
	return nil
}

func (e Service) releaseSharedDirs(dataDir, projectName string) error {
	released, err := volume.Release(dataDir, projectName)
	for _, r := range released {
		if len(r.KeptBy) > 0 {
			fmt.Fprintf(e.Err, "Volume %s Kept (used by %s)\n", r.Name, strings.Join(r.KeptBy, ", "))
		} else {
			fmt.Fprintf(e.Err, "Volume %s Removing\n", r.Name)
		}
	}
	return err
}

func (e Service) dockerAPIContainers(ctx context.Context, projectName string) ([]container.Container, error) {
	all, err := e.Client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	var out []container.Container
	for _, c := range all {
		if c.Labels[api.LabelDockerAPIProject] == projectName {
			out = append(out, c)
		}
	}
	return out, nil
}
