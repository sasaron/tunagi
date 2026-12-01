package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func psCommand(g *globalFlags) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "ps",
		Short: "List containers",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			return newService(cmd).Ps(cmd.Context(), p.Name, all)
		},
	}
	cmd.Flags().BoolVarP(&all, "all", "a", false, "show stopped containers too")
	return cmd
}
