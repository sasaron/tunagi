package compose

import (
	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/pkg/api"
)

type OperationType int

const (
	BuildImage OperationType = iota
	CreateNetwork
	PrepareFiles
	CreateVolume
	RemoveContainer
	WaitHealthy
	KeepContainer
	StartContainer
	RecreateContainer
	CreateContainer
	RunOnce
)

func (t OperationType) String() string {
	return [...]string{
		BuildImage:        "build image",
		CreateNetwork:     "create network",
		PrepareFiles:      "write files",
		CreateVolume:      "create volume",
		RemoveContainer:   "remove container",
		WaitHealthy:       "wait until healthy",
		KeepContainer:     "keep container",
		StartContainer:    "start container",
		RecreateContainer: "recreate container",
		CreateContainer:   "create container",
		RunOnce:           "run to completion",
	}[t]
}

type Operation struct {
	Type        OperationType
	Target      string
	Reason      string
	Command     Command
	Container   Container
	Replace     bool
	HealthCheck *types.HealthCheckConfig
	Desired     Desired
}

type Plan struct {
	Operations []Operation
	Warnings   []string
}

func (p *Plan) add(op Operation) {
	p.Operations = append(p.Operations, op)
}

func (p Plan) only(keep ...OperationType) Plan {
	var out Plan
	for i := range p.Operations {
		for _, t := range keep {
			if p.Operations[i].Type == t {
				out.add(p.Operations[i])
			}
		}
	}
	return out
}

// API returns the plan as the public type.
func (p Plan) API() api.Plan {
	out := api.Plan{Warnings: p.Warnings}
	for i := range p.Operations {
		op := &p.Operations[i]
		out.Operations = append(out.Operations, api.Operation{Type: op.Type.String(), Target: op.Target, Reason: op.Reason})
	}
	return out
}

func (p Plan) String() string {
	return p.API().String()
}
