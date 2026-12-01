package compose

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/loader"
)

type execFlags struct {
	noTTY         bool
	index         int
	env           []string
	workdir, user string
}

func execCommand(g *globalFlags) *cobra.Command {
	var x execFlags
	cmd := &cobra.Command{
		Use:   "exec [flags] SERVICE COMMAND [ARGS...]",
		Short: "Run a command in a running container",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExec(cmd, g, args[0], args[1:], x)
		},
	}
	f := cmd.Flags()
	f.SetInterspersed(false)
	f.BoolVarP(&x.noTTY, "no-TTY", "T", false, "don't allocate a TTY")
	f.IntVar(&x.index, "index", 1, "index of the container if the service has several replicas")
	f.StringArrayVarP(&x.env, "env", "e", nil, "set environment variables")
	f.StringVarP(&x.workdir, "workdir", "w", "", "working directory inside the container")
	f.StringVarP(&x.user, "user", "u", "", "run the command as this user")
	return cmd
}

func runExec(cmd *cobra.Command, g *globalFlags, service string, command []string, x execFlags) error {
	p, _, err := loader.Resolve(cmd.Context(), g.request(nil))
	if err != nil {
		return err
	}
	code, err := newService(cmd).Exec(cmd.Context(), p.Name, service, api.ExecOptions{
		Index:   x.index,
		TTY:     !x.noTTY && isTerminal(os.Stdin) && isTerminal(os.Stdout),
		Env:     x.env,
		Workdir: x.workdir,
		User:    x.user,
		Command: command,
	}, streams(cmd))
	return codeOrError(code, err)
}
