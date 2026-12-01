package compose

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/loader"
)

func systemCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "system", Short: "Manage the changes tunagi makes to this Mac"}
	cmd.AddCommand(&cobra.Command{
		Use:   "setup",
		Short: "Register the DNS domain containers use to find each other (asks for sudo once)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return setupDNS(cmd) },
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "teardown",
		Short: "Remove the DNS domain registered by setup (asks for sudo)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return teardown(cmd) },
	})
	return cmd
}

func setupDNS(cmd *cobra.Command) error {
	e := newService(cmd)
	if err := requireSupported(cmd.Context(), e); err != nil {
		return err
	}
	s, err := loader.MachineSettings()
	if err != nil {
		return err
	}
	changed, err := dns.Register(cmd.Context(), e.Client, s.Domain, sudo(cmd))
	if err == nil && !changed {
		fmt.Fprintf(cmd.OutOrStdout(), "The DNS domain %s is already registered.\n", s.Domain)
	}
	return err
}

func teardown(cmd *cobra.Command) error {
	if err := uninstallProxy(cmd); err != nil {
		return err
	}
	s, err := loader.MachineSettings()
	if err != nil {
		return err
	}
	changed, err := dns.Unregister(cmd.Context(), newService(cmd).Client, s.Domain, sudo(cmd))
	if err == nil && !changed {
		fmt.Fprintf(cmd.OutOrStdout(), "The DNS domain %s is not registered.\n", s.Domain)
	}
	return err
}

func sudo(cmd *cobra.Command) dns.Sudo {
	return dns.Command(os.Stdin, cmd.OutOrStdout(), cmd.ErrOrStderr())
}
