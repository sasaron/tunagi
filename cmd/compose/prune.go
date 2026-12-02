package compose

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func pruneCommand() *cobra.Command {
	var volumes bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove projects whose working directory no longer exists (for example, deleted worktrees)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return runPrune(cmd, volumes) },
	}
	cmd.Flags().BoolVarP(&volumes, "volumes", "v", false, "remove the projects' volumes too")
	return cmd
}

func gone(dir string) bool {
	_, err := os.Stat(dir)
	return dir != "" && errors.Is(err, fs.ErrNotExist)
}

func runPrune(cmd *cobra.Command, volumes bool) error {
	list, err := projects(cmd.Context(), cmd)
	if err != nil {
		return err
	}
	s, err := loader.MachineSettings()
	if err != nil {
		return err
	}
	for _, p := range list {
		if !gone(p.workingDir) {
			continue
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Project %s: %s is gone\n", p.name, p.workingDir)
		if err := newService(cmd).Down(cmd.Context(), p.name, s.Settings, volumes); err != nil {
			return err
		}
	}
	return nil
}
