package validator

import (
	"maps"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"
)

func NotImplemented(p *types.Project) []Issue {
	c := &checker{}
	for _, name := range slices.Sorted(maps.Keys(p.Services)) {
		s := p.Services[name]
		pending := map[string]bool{
			"extra_hosts": len(s.ExtraHosts) > 0,
			"links":       len(s.Links) > 0,
		}
		for _, key := range slices.Sorted(maps.Keys(pending)) {
			if pending[key] {
				c.add(Warning, "service "+name, "%s is not implemented yet and is left out", key)
			}
		}
	}
	return c.issues
}
