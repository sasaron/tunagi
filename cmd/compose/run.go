package compose

import (
	"crypto/rand"
	"encoding/hex"
	"os"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/naming"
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
	e := newService(cmd)
	if err := requireDNS(ctx, e, s); err != nil {
		return err
	}
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	code, err := e.RunOneoff(ctx, p, s, service, api.RunOptions{
		Name:        naming.Oneoff(p.Name, service, hex.EncodeToString(suffix)),
		Command:     command,
		ServicePort: r.servicePorts,
		Interactive: isTerminal(os.Stdin) && isTerminal(os.Stdout),
		Remove:      r.remove,
		NoDeps:      r.noDeps,
	}, streams(cmd))
	return codeOrError(code, err)
}
