package compose

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/dockerapi"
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
	if err := removeProjectDir(s.DataDir, projectName); err != nil {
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
	if err := e.deleteContainers(ctx, containers); err != nil {
		return err
	}
	// Containers a service started through the Docker API hold the project's networks.
	// Listed after the services are gone, so none can start another meanwhile.
	started, err := e.dockerAPIContainers(ctx, projectName)
	if err != nil {
		return err
	}
	return e.deleteContainers(ctx, started)
}

func (e Service) deleteContainers(ctx context.Context, containers []container.Container) error {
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

// removeProjectDir keeps the Docker API's socket and staging while the API runs,
// so the next up reaches the same API.
func removeProjectDir(dataDir, project string) error {
	dir := paths.Project(dataDir, project)
	if !dockerapi.Serving(paths.DockerSocket(dataDir, project)) {
		return os.RemoveAll(dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	keep := []string{paths.DockerSocket(dataDir, project), paths.DockerStaging(dataDir, project)}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if slices.Contains(keep, p) {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}
