package compose

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/sasaron/tunagi/internal/locker"
	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/internal/volume"
)

func (e Service) execute(ctx context.Context, plan Plan, dataDir string) error {
	for _, w := range plan.Warnings {
		e.status("warning: %s\n", w)
	}
	for i := range plan.Operations {
		if err := e.apply(ctx, plan.Operations[i], dataDir); err != nil {
			return err
		}
	}
	return nil
}

func (e Service) apply(ctx context.Context, op Operation, dataDir string) error {
	switch op.Type {
	case BuildImage:
		return e.buildImage(ctx, op, dataDir)
	case CreateNetwork:
		return e.announce(ctx, "Network", op.Target, "Creating", op.Command)
	case PrepareFiles:
		return writeFiles(op.Desired, op.Target)
	case CreateVolume:
		return e.announce(ctx, "Volume", op.Target, "Creating", op.Command)
	case RemoveContainer:
		return e.announce(ctx, "Container", op.Target, "Removing", deleteContainer(op.Target))
	case WaitHealthy:
		return e.waitHealthy(ctx, op.Target, op.HealthCheck)
	case KeepContainer:
		e.status("Container %s Running\n", op.Target)
		return nil
	case StartContainer:
		return e.announce(ctx, "Container", op.Target, "Starting", Command{"container", "start", op.Target})
	case RecreateContainer:
		if err := e.announce(ctx, "Container", op.Target, "Recreating", deleteContainer(op.Target)); err != nil {
			return err
		}
		return e.create(ctx, op.Container)
	case CreateContainer:
		e.status("Container %s Creating\n", op.Target)
		return e.create(ctx, op.Container)
	case RunOnce:
		return e.runOnce(ctx, op)
	}
	return fmt.Errorf("unknown operation %s", op.Type)
}

func deleteContainer(name string) Command {
	return Command{"container", "delete", "--force", name}
}

func (e Service) announce(ctx context.Context, kind, name, action string, cmd Command) error {
	e.status("%s %s %s\n", kind, name, action)
	return e.run(ctx, cmd)
}

func (e Service) buildImage(ctx context.Context, op Operation, dataDir string) error {
	unlock, err := locker.Lock(ctx, paths.BuildLock(dataDir))
	if err != nil {
		return err
	}
	defer unlock()
	e.status("Building %s\n", op.Target)
	if err := e.Client.Runner.Run(ctx, op.Command, nil, e.Err, e.Err); err != nil {
		return fmt.Errorf("build %s: %w", op.Target, err)
	}
	return nil
}

func writeFiles(d Desired, projectName string) error {
	for _, dir := range d.Dirs {
		// The directory is mounted into containers, whose processes run as users of their own.
		if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: see the comment above
			return err
		}
		if err := volume.AddOwner(dir, projectName); err != nil {
			return err
		}
	}
	for _, f := range d.Files {
		if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(f.Path, []byte(f.Content), os.FileMode(f.Mode)); err != nil {
			return err
		}
	}
	return nil
}

func (e Service) create(ctx context.Context, c Container) error {
	if c.LoopbackPort == "" {
		return e.run(ctx, c.Run)
	}
	port, err := freeLoopbackPort(ctx)
	if err != nil {
		return err
	}
	return e.run(ctx, c.PublishOnLoopback(port))
}

func (e Service) runOnce(ctx context.Context, op Operation) error {
	if op.Replace {
		if err := e.announce(ctx, "Container", op.Target, "Recreating", deleteContainer(op.Target)); err != nil {
			return err
		}
	} else {
		e.status("Container %s Creating\n", op.Target)
	}
	out, errOut := prefixWriter(e.Out, op.Target), prefixWriter(e.Err, op.Target)
	err := e.Client.Runner.Run(ctx, op.Container.Run, nil, out, errOut)
	flush(out, errOut)
	if err != nil {
		return fmt.Errorf("service %s did not complete successfully: %w", op.Container.Service, err)
	}
	e.status("Container %s Exited\n", op.Target)
	return nil
}

func freeLoopbackPort(ctx context.Context) (int, error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("listener address %s is not TCP", l.Addr())
	}
	return addr.Port, nil
}
