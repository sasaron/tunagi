package volume

import (
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
)

func MountCounts(p *types.Project) map[string]int {
	counts := map[string]int{}
	services := p.AllServices()
	for name := range services {
		s := services[name]
		for _, v := range s.Volumes {
			if v.Type == types.VolumeTypeVolume && v.Source != "" {
				counts[v.Source] += s.GetScale()
			}
		}
	}
	return counts
}

// Shared reports the volumes more than one container mounts. They are counted over every service,
// not just the selected ones, so the place never depends on the command line.
func Shared(p *types.Project) map[string]bool {
	out := map[string]bool{}
	for name, n := range MountCounts(p) {
		v := p.Volumes[name]
		if n > 1 && !bool(v.External) && !IsBind(v) {
			out[name] = true
		}
	}
	return out
}

func IsBind(v types.VolumeConfig) bool {
	opts := v.DriverOpts
	return opts["type"] == "none" && opts["device"] != "" && slices.Contains(strings.Split(opts["o"], ","), "bind")
}
