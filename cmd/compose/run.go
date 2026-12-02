package compose

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/pkg/api"
)

type runFlags struct {
	remove, noDeps, servicePorts bool
}

func runCommand(g *globalFlags) *cobra.Command {
	var r runFlags
	cmd := &cobra.Command{
		Use:   "run [flags] SERVICE [COMMAND] [ARGS...]",
		Short: "Run a one-off command on a service",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRun(cmd, g, args[0], args[1:], r)
		},
	}
	f := cmd.Flags()
	f.SetInterspersed(false)
	f.BoolVar(&r.remove, "rm", false, "remove the container when it exits")
	f.BoolVar(&r.noDeps, "no-deps", false, "don't start linked services")
	f.BoolVar(&r.servicePorts, "service-ports", false, "publish the service's ports")
	return cmd
}

func runRun(cmd *cobra.Command, g *globalFlags, service string, command []string, r runFlags) error {
	ctx := cmd.Context()
	p, s, err := loader.ResolveChecked(ctx, g.request(nil), cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	if err := requireDNS(ctx, s.Domain); err != nil {
		return err
	}
	code, err := newService(cmd).Run(ctx, p, s.Settings, service, api.RunOptions{
		Command:     command,
		ServicePort: r.servicePorts,
		Interactive: isTerminal(os.Stdin) && isTerminal(os.Stdout),
		Remove:      r.remove,
		NoDeps:      r.noDeps,
	}, streams(cmd))
	return codeOrError(code, err)
}
