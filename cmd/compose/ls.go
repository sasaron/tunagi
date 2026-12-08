package compose

import (
	"context"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/pkg/api"
)

type projectSummary struct {
	name       string
	workingDir string
	running    int
	total      int
}

func projects(ctx context.Context) ([]projectSummary, error) {
	containers, err := newClient().Containers(ctx)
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
			list, err := projects(cmd.Context())
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 3, ' ', 0)
			say(w, "NAME\tSTATUS\tWORKING DIR\n")
			for _, p := range list {
				say(w, "%s\trunning(%d/%d)\t%s\n", p.name, p.running, p.total, p.workingDir)
			}
			return w.Flush()
		},
	}
}
