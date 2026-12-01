package compose

import (
	"fmt"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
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

func (p Plan) only(types ...OperationType) Plan {
	var out Plan
	for _, op := range p.Operations {
		for _, t := range types {
			if op.Type == t {
				out.add(op)
			}
		}
	}
	return out
}

func (p Plan) String() string {
	var b strings.Builder
	for _, w := range p.Warnings {
		fmt.Fprintf(&b, "warning: %s\n", w)
	}
	for _, op := range p.Operations {
		fmt.Fprintf(&b, "%s %s", op.Type, op.Target)
		if op.Reason != "" {
			fmt.Fprintf(&b, " (%s)", op.Reason)
		}
		b.WriteString("\n")
	}
	return b.String()
}
