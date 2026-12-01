package compose

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/loader"
)

func doctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that this Mac is ready to run compose files",
		RunE:  func(cmd *cobra.Command, _ []string) error { return runDoctor(cmd) },
	}
}

type report struct {
	out    io.Writer
	failed bool
}

func (r *report) check(pass bool, format string, args ...any) {
	mark := "ok  "
	if !pass {
		mark, r.failed = "FAIL", true
	}
	fmt.Fprintf(r.out, "%s %s\n", mark, fmt.Sprintf(format, args...))
}

func runDoctor(cmd *cobra.Command) error {
	s, err := loader.MachineSettings()
	if err != nil {
		return err
	}
	ctx, client := cmd.Context(), newService(cmd).Client
	r := &report{out: cmd.OutOrStdout()}
	if version, err := client.Version(ctx); err != nil {
		r.check(false, "container is not reachable: %v", err)
	} else {
		r.check(container.Supported(version), "container %s (needs %s or later)", version, container.MinimumVersion)
	}
	registered, err := dns.Registered(ctx, client, s.Domain)
	r.check(err == nil && registered, "DNS domain %s is registered (run `tunagi system setup` if not)", s.Domain)
	if r.failed {
		return exitCode(1)
	}
	return nil
}
