// Package compose implements the project operations: the desired state, the observed state,
// reconcile, the plan and its executor, and one file per operation.
package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/pkg/api"
)

type Service struct {
	Client container.Client
	Out    io.Writer
	Err    io.Writer
	Sleep  func(context.Context, time.Duration) error
	Now    func() time.Time
}

// status writes a progress line to e.Err. A failed write does not fail the operation.
func (e Service) status(format string, args ...any) {
	_, _ = fmt.Fprintf(e.Err, format, args...)
}

func (e Service) run(ctx context.Context, cmd Command) error {
	var stderr bytes.Buffer
	if err := e.Client.Runner.Run(ctx, cmd, nil, io.Discard, &stderr); err != nil {
		return fmt.Errorf("%s: %w\n%s", cmd, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (e Service) projectContainers(ctx context.Context, projectName string) ([]container.Container, error) {
	all, err := e.Client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	var out []container.Container
	for _, c := range all {
		if c.Labels[api.LabelProject] == projectName {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b container.Container) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (e Service) networkLabels(ctx context.Context) (NetworkLabels, error) {
	networks, err := e.Client.Networks(ctx)
	if err != nil {
		return nil, err
	}
	out := NetworkLabels{}
	for _, n := range networks {
		out[n.Name] = n.Labels
	}
	return out, nil
}

func exitStatus(err error) (int, error) {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}
