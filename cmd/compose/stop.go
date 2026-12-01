package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func stopCommand(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "stop [SERVICE...]",
		Short: "Stop services",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			return newService(cmd).StopServices(cmd.Context(), p.Name, args)
		},
	}
}
