package compose

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/hash"
	"github.com/sasaron/tunagi/internal/naming"
	"github.com/sasaron/tunagi/pkg/api"
)

func networkDomains(p *types.Project, domain string, existing NetworkLabels) map[string]string {
	out := map[string]string{}
	for key := range p.Networks {
		n := p.Networks[key]
		projectName, networkKey := p.Name, key
		if bool(n.External) {
			labels := existing[n.Name]
			projectName, networkKey = labels[api.LabelProject], labels[api.LabelNetwork]
			if projectName == "" || networkKey == "" {
				out[key] = dns.HostDomain(n.Name, domain)
				continue
			}
		}
		out[key] = dns.NetworkDomain(networkKey, projectName, domain)
	}
	return out
}

func networkName(n types.NetworkConfig) string {
	if bool(n.External) {
		return n.Name
	}
	return naming.Network(n.Name)
}

func networkHash(n types.NetworkConfig) string {
	parts := []string{strconv.FormatBool(n.Internal)}
	for _, pool := range n.Ipam.Config {
		if pool != nil {
			parts = append(parts, pool.Subnet)
		}
	}
	return hash.Of(parts...)
}

func networkCreate(projectName, key string, n types.NetworkConfig) Command {
	cmd := Command{
		"container", "network", "create",
		"--label", api.LabelProject + "=" + projectName,
		"--label", api.LabelNetwork + "=" + key,
		"--label", api.LabelNetworkHash + "=" + networkHash(n),
	}
	for _, k := range slices.Sorted(maps.Keys(n.Labels)) {
		cmd = append(cmd, "--label", k+"="+n.Labels[k])
	}
	if n.Internal {
		cmd = append(cmd, "--internal")
	}
	for _, pool := range n.Ipam.Config {
		if pool != nil && pool.Subnet != "" {
			if strings.Contains(pool.Subnet, ":") {
				cmd = append(cmd, "--subnet-v6", pool.Subnet)
			} else {
				cmd = append(cmd, "--subnet", pool.Subnet)
			}
		}
	}
	return append(cmd, networkName(n))
}

func networkOrder(p *types.Project, svc types.ServiceConfig) []string {
	keys := slices.Sorted(maps.Keys(svc.Networks))
	priority := func(k string) int {
		if cfg := svc.Networks[k]; cfg != nil {
			return cfg.Priority
		}
		return 0
	}
	internal := func(k string) int {
		if p.Networks[k].Internal {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(keys, func(a, b string) int {
		if d := internal(a) - internal(b); d != 0 {
			return d
		}
		return priority(b) - priority(a)
	})
	return keys
}

func checkAliases(containers []Container) error {
	registry := dns.NewRegistry()
	for _, c := range containers {
		for _, network := range slices.Sorted(maps.Keys(c.Aliases)) {
			for _, name := range c.Aliases[network] {
				if err := registry.Add(network, name, c.Service); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
