package dns

import (
	"fmt"
	"strconv"

	"github.com/compose-spec/compose-go/v2/types"
)

const MaxAliasesPerNetwork = 32

func ServiceNames(svc types.ServiceConfig, network string, replica int) []string {
	var names []string
	if replica == 1 {
		names = append(names, svc.Name)
		if svc.Hostname != "" {
			names = append(names, svc.Hostname)
		}
		if svc.ContainerName != "" {
			names = append(names, svc.ContainerName)
		}
		if cfg := svc.Networks[network]; cfg != nil {
			names = append(names, cfg.Aliases...)
		}
	}
	return append(names, svc.Name+"-"+strconv.Itoa(replica))
}

type Registry struct {
	owner map[string]string
}

func NewRegistry() *Registry {
	return &Registry{owner: map[string]string{}}
}

func (r *Registry) Add(network, name, service string) error {
	key := network + " " + name
	if other, ok := r.owner[key]; ok && other != service {
		return fmt.Errorf("services %s and %s both answer to %s on network %s; service names, hostnames, aliases and container names must differ once lowercased", other, service, name, network)
	}
	r.owner[key] = service
	return nil
}
