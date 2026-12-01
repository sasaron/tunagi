package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"sync"

	"github.com/sasaron/tunagi/internal/api"
)

func (e Service) Logs(ctx context.Context, projectName string, services []string, o api.LogOptions) error {
	containers, err := e.projectContainers(ctx, projectName)
	if err != nil {
		return err
	}
	var names []string
	for _, c := range containers {
		if len(services) == 0 || slices.Contains(services, c.Labels[api.LabelService]) {
			names = append(names, c.ID)
		}
	}
	return e.FollowLogs(ctx, names, o)
}

func (e Service) FollowLogs(ctx context.Context, names []string, o api.LogOptions) error {
	var wg sync.WaitGroup
	errs := make([]error, len(names))
	for i, name := range names {
		cmd := Command{"container", "logs"}
		if o.Follow {
			cmd = append(cmd, "-f")
		}
		if o.Tail > 0 {
			cmd = append(cmd, "-n", strconv.Itoa(o.Tail))
		}
		cmd = append(cmd, name)
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, errOut := prefixWriter(e.Out, name), prefixWriter(e.Err, name)
			err := e.Client.Runner.Run(ctx, cmd, nil, out, errOut)
			flush(out, errOut)
			if err != nil && ctx.Err() == nil {
				errs[i] = fmt.Errorf("logs %s: %w", name, err)
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

var writeMu sync.Mutex

type linePrefixer struct {
	w      io.Writer
	prefix string
	buf    []byte
}

func prefixWriter(w io.Writer, name string) *linePrefixer {
	return &linePrefixer{w: w, prefix: name + "  | "}
}

func (l *linePrefixer) emit(line []byte) error {
	writeMu.Lock()
	defer writeMu.Unlock()
	_, err := fmt.Fprintf(l.w, "%s%s\n", l.prefix, line)
	return err
}

func (l *linePrefixer) Write(b []byte) (int, error) {
	l.buf = append(l.buf, b...)
	for {
		i := slices.Index(l.buf, '\n')
		if i < 0 {
			return len(b), nil
		}
		if err := l.emit(l.buf[:i]); err != nil {
			return 0, err
		}
		l.buf = l.buf[i+1:]
	}
}

func flush(writers ...*linePrefixer) {
	for _, l := range writers {
		if len(l.buf) > 0 {
			l.emit(l.buf)
			l.buf = nil
		}
	}
}
