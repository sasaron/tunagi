// Package volume decides where each volume lives, the volumes to create, the mount arguments,
// and the owners of shared directories.
package volume

import (
	"maps"
	"slices"
	"strconv"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/naming"
	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/pkg/api"
)

type Spec struct {
	Name     string
	External bool
	Create   []string
}

func Specs(p *types.Project, dataDir string) (named []Spec, dirs []string) {
	shared := Shared(p)
	for _, key := range slices.Sorted(maps.Keys(p.Volumes)) {
		v := p.Volumes[key]
		switch {
		case IsBind(v):
		case shared[key]:
			dirs = append(dirs, paths.SharedVolume(dataDir, v.Name))
		default:
			named = append(named, Spec{Name: v.Name, External: bool(v.External), Create: createCommand(p.Name, key, v)})
		}
	}
	return named, dirs
}

func Anonymous(p *types.Project) []Spec {
	var out []Spec
	for _, name := range slices.Sorted(maps.Keys(p.Services)) {
		svc := p.Services[name]
		for n := 1; n <= svc.GetScale(); n++ {
			for _, v := range svc.Volumes {
				if v.Type == types.VolumeTypeVolume && v.Source == "" {
					vol := naming.AnonymousVolume(p.Name, name+"-"+strconv.Itoa(n), v.Target)
					out = append(out, Spec{Name: vol, Create: []string{"container", "volume", "create", "--label", api.LabelProject + "=" + p.Name, vol}})
				}
			}
		}
	}
	return out
}

func createCommand(project, key string, v types.VolumeConfig) []string {
	cmd := []string{
		"container", "volume", "create",
		"--label", api.LabelProject + "=" + project,
		"--label", api.LabelVolume + "=" + key,
	}
	for _, k := range slices.Sorted(maps.Keys(v.Labels)) {
		cmd = append(cmd, "--label", k+"="+v.Labels[k])
	}
	for _, k := range slices.Sorted(maps.Keys(v.DriverOpts)) {
		cmd = append(cmd, "--opt", k+"="+v.DriverOpts[k])
	}
	return append(cmd, v.Name)
}
