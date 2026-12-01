package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/loader"
)

func logsCommand(g *globalFlags) *cobra.Command {
	var o api.LogOptions
	cmd := &cobra.Command{
		Use:   "logs [SERVICE...]",
		Short: "View output from containers",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			return newService(cmd).Logs(cmd.Context(), p.Name, args, o)
		},
	}
	cmd.Flags().BoolVarP(&o.Follow, "follow", "f", false, "follow log output")
	cmd.Flags().IntVarP(&o.Tail, "tail", "n", 0, "number of lines to show from the end")
	return cmd
}
