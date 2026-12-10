// Package compose holds the tunagi commands, one file per subcommand. New and Main can be
// imported, but the supported API for other modules is under pkg/.
package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/plugin"
	"github.com/sasaron/tunagi/pkg/api"
	composeapi "github.com/sasaron/tunagi/pkg/compose"
)

type globalFlags struct {
	files      []string
	name       string
	profiles   []string
	envFiles   []string
	projectDir string
	auxFile    string
	worktree   bool
}

func New() *cobra.Command {
	g := &globalFlags{}
	root := &cobra.Command{
		Use:              "tunagi",
		Annotations:      map[string]string{cobra.CommandDisplayNameAnnotation: plugin.CommandName(os.Args[0])},
		Short:            "Run compose files on Apple container",
		SilenceUsage:     true,
		SilenceErrors:    true,
		TraverseChildren: true,
	}
	f := root.Flags()
	f.StringArrayVarP(&g.files, "file", "f", nil, "compose configuration files")
	f.StringVarP(&g.name, "project-name", "p", "", "project name")
	f.StringArrayVar(&g.profiles, "profile", nil, "profiles to enable")
	f.StringArrayVar(&g.envFiles, "env-file", nil, "alternate environment files")
	f.StringVar(&g.projectDir, "project-directory", "", "alternate working directory")
	f.StringVar(&g.auxFile, "tunagi-file", "", "tunagi override file to add when --file is given")
	f.BoolVar(&g.worktree, "worktree", false, "give each git worktree its own project and don't publish ports outside the main worktree")

	root.AddCommand(configCommand(g), upCommand(g), downCommand(g), psCommand(g), logsCommand(g), runCommand(g), systemCommand(), doctorCommand(), proxyCommand(), pluginCommand(), lsCommand(), pruneCommand(), dockerAPICommand(g),
		execCommand(g), stopCommand(g), startCommand(g), restartCommand(g), pullCommand(g))
	return root
}

func newService(cmd *cobra.Command) api.Service {
	return composeapi.NewComposeService(cmd.OutOrStdout(), cmd.ErrOrStderr())
}

func newClient() container.Client {
	return container.Client{Runner: container.Exec{}}
}

func streams(cmd *cobra.Command) api.Streams {
	return api.Streams{In: cmd.InOrStdin(), Out: cmd.OutOrStdout(), Err: cmd.ErrOrStderr()}
}

// say writes a line of output. A failed write does not fail the command.
func say(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func codeOrError(code int, err error) error {
	if err != nil {
		return err
	}
	if code != 0 {
		return exitCode(code)
	}
	return nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

func Main() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := New().ExecuteContext(ctx)
	var code exitCode
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	default:
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
}
