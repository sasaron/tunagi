package compose

import (
	"fmt"
	"maps"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/container"
)

type reconcileOptions struct {
	build         bool
	removeOrphans bool
	keepOthers    bool
	skipService   string
	waitFor       string
	noContainers  bool
}

type reconciler struct {
	project  *types.Project
	desired  Desired
	observed ObservedState
	options  reconcileOptions
	plan     Plan
	waited   map[string]bool
}

func reconcile(p *types.Project, desired Desired, observed ObservedState, o reconcileOptions) (Plan, error) {
	r := &reconciler{project: p, desired: desired, observed: observed, options: o, waited: map[string]bool{}}
	r.reconcileBuilds()
	if err := r.reconcileNetworks(); err != nil {
		return Plan{}, err
	}
	r.reconcileFiles()
	if err := r.reconcileVolumes(); err != nil {
		return Plan{}, err
	}
	if !o.noContainers {
		if !o.keepOthers {
			r.reconcileStale()
		}
		r.reconcileContainers()
	}
	if o.waitFor != "" {
		r.waitForDependencies(o.waitFor)
	}
	return r.plan, nil
}

func (r *reconciler) reconcileBuilds() {
	for _, b := range r.desired.Builds {
		switch {
		case r.options.build:
			r.plan.add(Operation{Type: BuildImage, Target: b.Image, Reason: "--build", Command: b.Run})
		case r.observed.Images[b.Image] == "":
			r.plan.add(Operation{Type: BuildImage, Target: b.Image, Reason: "image is missing", Command: b.Run})
		}
	}
}

func (r *reconciler) reconcileNetworks() error {
	for _, n := range r.desired.Networks {
		labels, exists := r.observed.Networks[n.Name]
		switch {
		case exists && !n.External && labels[api.LabelNetworkHash] != "" && labels[api.LabelNetworkHash] != n.Hash:
			return fmt.Errorf("network %s was created with different settings (internal or subnet); run down first to recreate it", n.Name)
		case exists:
		case n.External:
			return fmt.Errorf("network %s is declared as external but does not exist", n.Name)
		default:
			r.plan.add(Operation{Type: CreateNetwork, Target: n.Name, Command: n.Create})
		}
	}
	return nil
}

func (r *reconciler) reconcileFiles() {
	if len(r.desired.Dirs) > 0 || len(r.desired.Files) > 0 {
		r.plan.add(Operation{Type: PrepareFiles, Target: r.project.Name, Desired: r.desired})
	}
}

func (r *reconciler) reconcileVolumes() error {
	for _, v := range r.desired.Volumes {
		switch {
		case r.observed.Volumes[v.Name]:
		case v.External:
			return fmt.Errorf("volume %s is declared as external but does not exist", v.Name)
		default:
			r.plan.add(Operation{Type: CreateVolume, Target: v.Name, Command: v.Create})
			r.observed.Volumes[v.Name] = true
		}
	}
	return nil
}

func (r *reconciler) reconcileStale() {
	wanted := map[string]bool{}
	for _, c := range r.desired.Containers {
		wanted[c.Name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(r.observed.Containers)) {
		c := r.observed.Containers[name]
		service := c.Labels[api.LabelService]
		_, disabled := r.project.DisabledServices[service]
		_, defined := r.project.Services[service]
		switch {
		case wanted[name], c.Labels[api.LabelOneoff] == "True", disabled:
		case defined:
			r.plan.add(Operation{Type: RemoveContainer, Target: name, Reason: "no longer needed"})
		case r.options.removeOrphans:
			r.plan.add(Operation{Type: RemoveContainer, Target: name, Reason: "orphan"})
		default:
			r.plan.Warnings = append(r.plan.Warnings, fmt.Sprintf("found orphan container %s for service %s; run with --remove-orphans to remove it", name, service))
		}
	}
}

func (r *reconciler) reconcileContainers() {
	for _, c := range r.desired.Containers {
		if c.Service == r.options.skipService {
			continue
		}
		r.waitForDependencies(c.Service)
		r.plan.add(r.containerOperation(c))
	}
}

func (r *reconciler) containerOperation(c Container) Operation {
	current, exists := r.observed.Containers[c.Name]
	switch {
	case c.Oneshot:
		return Operation{Type: RunOnce, Target: c.Name, Container: c, Replace: exists}
	case !exists:
		return Operation{Type: CreateContainer, Target: c.Name, Container: c}
	case current.Labels[api.LabelConfigHash] != c.Hash:
		return Operation{Type: RecreateContainer, Target: c.Name, Reason: "configuration changed", Container: c}
	case imageChanged(current, r.observed.Images[c.Image]):
		return Operation{Type: RecreateContainer, Target: c.Name, Reason: "image changed", Container: c}
	case !current.Running():
		return Operation{Type: StartContainer, Target: c.Name}
	}
	return Operation{Type: KeepContainer, Target: c.Name}
}

func imageChanged(current container.Container, digest string) bool {
	return digest != "" && current.ImageDigest != "" && digest != current.ImageDigest
}

func (r *reconciler) waitForDependencies(service string) {
	deps := r.project.AllServices()[service].DependsOn
	for _, dep := range slices.Sorted(maps.Keys(deps)) {
		if deps[dep].Condition != types.ServiceConditionHealthy || r.waited[dep] {
			continue
		}
		for _, d := range r.desired.Containers {
			if d.Service == dep {
				r.plan.add(Operation{Type: WaitHealthy, Target: d.Name, HealthCheck: r.project.Services[dep].HealthCheck})
			}
		}
		r.waited[dep] = true
	}
}
