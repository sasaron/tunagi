package validator

import (
	"maps"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/volume"
)

func (c *checker) network(where string, n types.NetworkConfig) {
	if n.Driver != "" && n.Driver != "bridge" {
		c.add(Error, where, "driver %q is not supported", n.Driver)
	}
	for _, pool := range n.Ipam.Config {
		if pool == nil {
			continue
		}
		if pool.Gateway != "" || pool.IPRange != "" || len(pool.AuxiliaryAddresses) > 0 {
			c.add(Error, where, "ipam: only subnet is supported")
		}
	}
}

func (c *checker) volume(where string, v types.VolumeConfig) {
	if v.Driver != "" && v.Driver != "local" {
		c.add(Error, where, "driver %q is not supported", v.Driver)
		return
	}
	if volume.IsBind(v) {
		return
	}
	for _, key := range slices.Sorted(maps.Keys(v.DriverOpts)) {
		switch key {
		case "size", "journal":
		case "type":
			c.add(Error, where, "driver_opts.type %q is not supported", v.DriverOpts[key])
		default:
			c.add(Error, where, "driver_opts.%s is not supported", key)
		}
	}
}

func (c *checker) sharedVolumes(p *types.Project) {
	counts := volume.MountCounts(p)
	shared := volume.Shared(p)
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		v := p.Volumes[name]
		switch {
		case volume.IsBind(v) || counts[name] < 2:
		case bool(v.External):
			c.add(Error, "volume "+name, "is external and mounted by %d containers; Apple container can attach a volume to only one running container", counts[name])
		case shared[name]:
			for _, svc := range slices.Sorted(maps.Keys(p.Services)) {
				if mountsVolume(p.Services[svc], name) && isDatabase(p.Services[svc].Image) {
					c.add(Warning, "volume "+name, "is shared through a host directory because several containers mount it; file locks don't work across containers there, so don't let two %s containers use it at once", svc)
				}
			}
		}
	}
}

func (c *checker) externalObjects(p *types.Project) {
	for _, name := range slices.Sorted(maps.Keys(p.Configs)) {
		if bool(p.Configs[name].External) {
			c.add(Error, "config "+name, "external configs are not supported")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Secrets)) {
		if bool(p.Secrets[name].External) {
			c.add(Error, "secret "+name, "external secrets are not supported")
		}
	}
}

func mountsVolume(s types.ServiceConfig, name string) bool {
	return slices.ContainsFunc(s.Volumes, func(v types.ServiceVolumeConfig) bool {
		return v.Type == types.VolumeTypeVolume && v.Source == name
	})
}

func isDatabase(image string) bool {
	repo := image
	if i := strings.LastIndex(repo, "/"); i >= 0 {
		repo = repo[i+1:]
	}
	repo, _, _ = strings.Cut(repo, ":")
	return slices.Contains([]string{"postgres", "mysql", "mariadb", "mongo"}, repo)
}
