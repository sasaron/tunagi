// Package validator reports the compose attributes that can't be reproduced or are not implemented.
package validator

import (
	"maps"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"
)

func Validate(p *types.Project) []Issue {
	c := &checker{}
	for _, name := range slices.Sorted(maps.Keys(p.Services)) {
		svc := p.Services[name]
		c.service("service "+name, svc)
		if onlyInternal(p, svc) {
			c.add(Warning, "service "+name, "is only on internal networks; Apple container gives internal networks no DNS, so this service can't look up other services by name")
		}
		c.healthyDependencies(p, name)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Networks)) {
		c.network("network "+name, p.Networks[name])
	}
	c.sharedVolumes(p)
	c.externalObjects(p)
	for _, name := range slices.Sorted(maps.Keys(p.Volumes)) {
		c.volume("volume "+name, p.Volumes[name])
	}
	return c.issues
}
