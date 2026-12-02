package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func downCommand(g *globalFlags) *cobra.Command {
	var volumes bool
	cmd := &cobra.Command{
		Use:   "down",
		Short: "Stop and remove containers and networks",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, s, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			return newService(cmd).Down(cmd.Context(), p.Name, s.Settings, volumes)
		},
	}
	cmd.Flags().BoolVarP(&volumes, "volumes", "v", false, "remove named volumes and anonymous volumes")
	return cmd
}
