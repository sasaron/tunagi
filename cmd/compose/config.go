package compose

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/loader"
)

func configCommand(g *globalFlags) *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "config [SERVICE...]",
		Short: "Print the resolved compose model",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := loader.ResolveChecked(cmd.Context(), g.request(args), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			var out []byte
			switch format {
			case "yaml":
				out, err = p.MarshalYAML()
			case "json":
				out, err = p.MarshalJSON()
			default:
				return fmt.Errorf("unknown format %q", format)
			}
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(out)
			return err
		},
	}
	cmd.Flags().StringVar(&format, "format", "yaml", "output format: yaml or json")
	return cmd
}
