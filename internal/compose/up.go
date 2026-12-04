package compose

import (
	"context"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/pkg/api"
)

func (e Service) Up(ctx context.Context, p *types.Project, s api.Settings, o api.UpOptions) ([]Container, error) {
	desired, err := e.converge(ctx, p, s, reconcileOptions{build: o.Build, removeOrphans: o.RemoveOrphans})
	return desired.Containers, err
}

func (e Service) PlanUp(ctx context.Context, p *types.Project, s api.Settings, o api.UpOptions) (Plan, error) {
	desired, observed, err := e.desiredAndObserved(ctx, p, s)
	if err != nil {
		return Plan{}, err
	}
	return reconcile(p, desired, observed, reconcileOptions{build: o.Build, removeOrphans: o.RemoveOrphans})
}

func (e Service) desiredAndObserved(ctx context.Context, p *types.Project, s api.Settings) (Desired, ObservedState, error) {
	labels, err := e.networkLabels(ctx)
	if err != nil {
		return Desired{}, ObservedState{}, err
	}
	desired, err := DesiredState(p, s, labels)
	if err != nil {
		return Desired{}, ObservedState{}, err
	}
	observed, err := e.collectObservedState(ctx, p.Name, desired.images())
	return desired, observed, err
}

// Builds run before the rest is reconciled so containers are compared against the images they produce.
func (e Service) converge(ctx context.Context, p *types.Project, s api.Settings, opts reconcileOptions) (Desired, error) {
	ctx = withDockerSocket(ctx, p.Name, s)
	desired, observed, err := e.desiredAndObserved(ctx, p, s)
	if err != nil {
		return Desired{}, err
	}
	plan, err := reconcile(p, desired, observed, opts)
	if err != nil {
		return desired, err
	}
	if err := e.execute(ctx, plan.only(BuildImage), s.DataDir); err != nil {
		return desired, err
	}
	observed, err = e.collectObservedState(ctx, p.Name, desired.images())
	if err != nil {
		return desired, err
	}
	opts.build = false
	plan, err = reconcile(p, desired, observed, opts)
	if err != nil {
		return desired, err
	}
	return desired, e.execute(ctx, plan, s.DataDir)
}

// withDockerSocket points --ssh, which only services mounting docker.sock get, at the
// project's Docker API socket.
func withDockerSocket(ctx context.Context, project string, s api.Settings) context.Context {
	return container.WithEnv(ctx, "SSH_AUTH_SOCK="+paths.DockerSocket(s.DataDir, project))
}
