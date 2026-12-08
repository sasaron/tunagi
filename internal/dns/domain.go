package dns

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
)

type Lister interface {
	DNSDomains(ctx context.Context) ([]string, error)
}

type Sudo func(ctx context.Context, args ...string) error

func Registered(ctx context.Context, l Lister, domain string) (bool, error) {
	domains, err := l.DNSDomains(ctx)
	if err != nil {
		return false, err
	}
	return slices.Contains(domains, domain), nil
}

func Register(ctx context.Context, l Lister, domain string, sudo Sudo) (changed bool, err error) {
	return change(ctx, l, domain, sudo, false, "create")
}

func Unregister(ctx context.Context, l Lister, domain string, sudo Sudo) (changed bool, err error) {
	return change(ctx, l, domain, sudo, true, "delete")
}

func change(ctx context.Context, l Lister, domain string, sudo Sudo, want bool, action string) (bool, error) {
	registered, err := Registered(ctx, l, domain)
	if err != nil || registered != want {
		return false, err
	}
	return true, sudo(ctx, "container", "system", "dns", action, domain)
}

func Command(in io.Reader, out, errOut io.Writer) Sudo {
	return func(ctx context.Context, args ...string) error {
		_, _ = fmt.Fprintf(errOut, "Running: sudo %s\n", strings.Join(args, " "))
		c := exec.CommandContext(ctx, "sudo", args...) //nolint:gosec // G204: running its arguments under sudo is what Command returns a function for
		c.Stdin, c.Stdout, c.Stderr = in, out, errOut
		return c.Run()
	}
}
