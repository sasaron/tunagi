package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func restartCommand(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "restart [SERVICE...]",
		Short: "Restart services",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			e := newService(cmd)
			if err := e.StopServices(cmd.Context(), p.Name, args); err != nil {
				return err
			}
			return e.StartServices(cmd.Context(), p.Name, args)
		},
	}
}
