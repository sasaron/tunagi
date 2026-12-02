package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
)

// Service runs compose projects on Apple container by calling the container
// CLI. Its methods follow the docker compose subcommands of the same name.
//
// Pass the project and settings that [Service.Load] returns. Load adds the
// labels tunagi relies on and rejects features Apple container can't
// reproduce; a project loaded another way lacks both.
type Service interface {
	// Load reads compose files, the helper file compose.tunagi.yaml and the
	// settings, and checks the project. Warnings go to the service's error
	// writer. It fails if the project uses a feature tunagi can't reproduce.
	Load(ctx context.Context, o ProjectOptions) (*types.Project, Settings, error)
	// Up creates and starts the project's containers, and returns them.
	Up(ctx context.Context, p *types.Project, s Settings, o UpOptions) ([]Container, error)
	// PlanUp returns what Up would change, without changing anything.
	PlanUp(ctx context.Context, p *types.Project, s Settings, o UpOptions) (Plan, error)
	// Down removes the project's containers and networks, and its volumes if
	// volumes is true.
	Down(ctx context.Context, projectName string, s Settings, volumes bool) error
	// Start starts stopped containers of the services, or of every service
	// when services is empty.
	Start(ctx context.Context, projectName string, services []string) error
	// Stop stops containers of the services, or of every service when
	// services is empty.
	Stop(ctx context.Context, projectName string, services []string) error
	// Pull pulls the images of the services, or of every service when
	// services is empty.
	Pull(ctx context.Context, p *types.Project, services []string) error
	// Run runs a one-off container of a service and returns its exit code.
	Run(ctx context.Context, p *types.Project, s Settings, service string, o RunOptions, stdio Streams) (int, error)
	// Exec runs a command in a running container and returns its exit code.
	Exec(ctx context.Context, projectName, service string, o ExecOptions, stdio Streams) (int, error)
	// Ps writes a table of the project's containers to the output writer.
	// Stopped containers are included if all is true.
	Ps(ctx context.Context, projectName string, all bool) error
	// Logs writes the logs of the services, or of every service when services
	// is empty, to the output writer.
	Logs(ctx context.Context, projectName string, services []string, o LogOptions) error
	// FollowLogs writes the logs of the named containers to the output writer.
	FollowLogs(ctx context.Context, containers []string, o LogOptions) error
}

// Container is a container that Up created or kept.
type Container struct {
	Name    string
	Service string
	// Oneshot is true for a container that runs to completion because another
	// service depends on it with service_completed_successfully.
	Oneshot bool
}

// Plan is the list of operations Up would perform, in order.
type Plan struct {
	Operations []Operation
	Warnings   []string
}

// Operation is one step of a [Plan].
type Operation struct {
	// Type is what the step does, such as "create network" or
	// "recreate container".
	Type string
	// Target is the image, network, volume or container the step acts on.
	Target string
	// Reason says why, such as why a container is recreated. May be empty.
	Reason string
}

// String formats the plan as `tunagi up --dry-run` prints it.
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
