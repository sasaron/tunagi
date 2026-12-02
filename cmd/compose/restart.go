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
			if err := e.Stop(cmd.Context(), p.Name, args); err != nil {
				return err
			}
			return e.Start(cmd.Context(), p.Name, args)
		},
	}
}
