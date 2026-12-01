package compose

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/compose"
	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/settings"
	"github.com/sasaron/tunagi/internal/validator"
)

type upFlags struct {
	dryRun, detach bool
	api.UpOptions
}

func upCommand(g *globalFlags) *cobra.Command {
	var u upFlags
	cmd := &cobra.Command{
		Use:   "up [SERVICE...]",
		Short: "Create and start containers",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUp(cmd, g, args, u)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&u.dryRun, "dry-run", false, "print the container commands instead of running them")
	f.BoolVarP(&u.detach, "detach", "d", false, "run containers in the background")
	f.BoolVar(&u.Build, "build", false, "build images before starting containers")
	f.BoolVar(&u.RemoveOrphans, "remove-orphans", false, "remove containers for services not defined in the compose file")
	return cmd
}

func runUp(cmd *cobra.Command, g *globalFlags, services []string, u upFlags) error {
	ctx := cmd.Context()
	p, s, err := loader.ResolveChecked(ctx, g.request(services), cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	for _, i := range validator.NotImplemented(p) {
		fmt.Fprintln(cmd.ErrOrStderr(), i)
	}
	e := newService(cmd)
	if u.dryRun {
		return printPlan(cmd, e, p, s, u.UpOptions)
	}
	if err := requireDNS(ctx, e, s); err != nil {
		return err
	}
	containers, err := e.Up(ctx, p, s, u.UpOptions)
	if err == nil && s.NoPublish {
		printUnpublished(cmd, p, s.Domain, s.ProxyPort)
	}
	if u.detach {
		return err
	}
	return attach(ctx, e, p, containers, err)
}

func printPlan(cmd *cobra.Command, e compose.Service, p *types.Project, s settings.Settings, o api.UpOptions) error {
	if err := requireSupported(cmd.Context(), e); err != nil {
		return err
	}
	plan, err := e.PlanUp(cmd.Context(), p, s, o)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(cmd.OutOrStdout(), plan)
	return err
}

func attach(ctx context.Context, e compose.Service, p *types.Project, containers []compose.Container, upErr error) error {
	stop := func() error {
		return e.StopServices(context.WithoutCancel(ctx), p.Name, slices.Collect(maps.Keys(p.Services)))
	}
	if upErr != nil {
		if ctx.Err() != nil {
			return errors.Join(errors.New("interrupted"), stop())
		}
		return upErr
	}
	var names []string
	for _, c := range containers {
		if !c.Oneshot {
			names = append(names, c.Name)
		}
	}
	logErr := e.FollowLogs(ctx, names, api.LogOptions{Follow: true})
	if ctx.Err() != nil {
		return stop()
	}
	return errors.Join(logErr, stop())
}

func printUnpublished(cmd *cobra.Command, p *types.Project, domain string, proxyPort int) {
	for _, name := range slices.Sorted(maps.Keys(p.Services)) {
		svc := p.Services[name]
		if len(svc.Ports) == 0 {
			continue
		}
		var targets []string
		for _, port := range svc.Ports {
			targets = append(targets, fmt.Sprint(port.Target))
		}
		var nets []string
		for net := range svc.Networks {
			nets = append(nets, dns.FQDN(name, dns.NetworkDomain(net, p.Name, domain))+":"+targets[0])
		}
		slices.Sort(nets)
		fmt.Fprintf(cmd.ErrOrStderr(), "%s: ports %s are not published in worktree mode; use %s or %s\n",
			name, strings.Join(targets, ", "), dns.ServiceURL(name, p.Name, proxyPort), strings.Join(nets, ", "))
	}
}
