package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/api"
)

type projectSummary struct {
	name       string
	workingDir string
	running    int
	total      int
}

func projects(ctx context.Context, cmd *cobra.Command) ([]projectSummary, error) {
	containers, err := newService(cmd).Client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	byName := map[string]*projectSummary{}
	for _, c := range containers {
		name := c.Labels[api.LabelProject]
		if name == "" {
			continue
		}
		s, ok := byName[name]
		if !ok {
			s = &projectSummary{name: name, workingDir: c.Labels[api.LabelWorkingDir]}
			byName[name] = s
		}
		s.total++
		if c.Running() {
			s.running++
		}
	}
	var out []projectSummary
	for _, s := range byName {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b projectSummary) int { return strings.Compare(a.name, b.name) })
	return out, nil
}

func lsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List projects that have containers",
		RunE: func(cmd *cobra.Command, _ []string) error {
			list, err := projects(cmd.Context(), cmd)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 3, ' ', 0)
			fmt.Fprintln(w, "NAME\tSTATUS\tWORKING DIR")
			for _, p := range list {
				fmt.Fprintf(w, "%s\trunning(%d/%d)\t%s\n", p.name, p.running, p.total, p.workingDir)
			}
			return w.Flush()
		},
	}
}
