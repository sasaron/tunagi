// Package locker takes the build lock.
package locker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const retry = 200 * time.Millisecond

func Lock(ctx context.Context, path string) (unlock func(), err error) {
	// The lock sits in the data directory, which also holds directories mounted into containers.
	err = os.MkdirAll(filepath.Dir(path), 0o755) //nolint:gosec // G301: see the comment above
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644) //nolint:gosec // G304: opening the path the caller names is what Lock does
	if err != nil {
		return nil, err
	}
	if err := wait(ctx, f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func wait(ctx context.Context, f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retry):
		}
	}
}
