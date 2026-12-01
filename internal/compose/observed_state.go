package compose

import (
	"context"

	"github.com/sasaron/tunagi/internal/container"
)

type ObservedState struct {
	Networks   NetworkLabels
	Volumes    map[string]bool
	Containers map[string]container.Container
	Images     map[string]string
}

func (e Service) collectObservedState(ctx context.Context, projectName string, images []string) (ObservedState, error) {
	networks, err := e.networkLabels(ctx)
	if err != nil {
		return ObservedState{}, err
	}
	volumes, err := e.volumeNames(ctx)
	if err != nil {
		return ObservedState{}, err
	}
	containers, err := e.projectContainers(ctx, projectName)
	if err != nil {
		return ObservedState{}, err
	}
	state := ObservedState{Networks: networks, Volumes: volumes, Containers: map[string]container.Container{}, Images: map[string]string{}}
	for _, c := range containers {
		state.Containers[c.ID] = c
	}
	for _, image := range images {
		state.Images[image], _ = e.Client.ImageDigest(ctx, image)
	}
	return state, nil
}

func (e Service) volumeNames(ctx context.Context) (map[string]bool, error) {
	list, err := e.Client.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, v := range list {
		out[v.Name] = true
	}
	return out, nil
}
