package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func pullCommand(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "pull [SERVICE...]",
		Short: "Pull service images",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			return newService(cmd).Pull(cmd.Context(), p, args)
		},
	}
}
