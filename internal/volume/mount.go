package volume

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/naming"
	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/internal/units"
)

func MountArgs(p *types.Project, dataDir, replica string, shared map[string]bool, v types.ServiceVolumeConfig) ([]string, error) {
	switch v.Type {
	case types.VolumeTypeBind:
		return volumeFlag(v.Source, v), nil
	case types.VolumeTypeTmpfs:
		return tmpfsFlag(v), nil
	case types.VolumeTypeVolume:
		source, err := source(p, dataDir, replica, shared, v)
		if err != nil {
			return nil, err
		}
		return volumeFlag(source, v), nil
	}
	return nil, fmt.Errorf("replica %s: volume type %q is not supported", replica, v.Type)
}

func volumeFlag(source string, v types.ServiceVolumeConfig) []string {
	spec := source + ":" + v.Target
	if v.ReadOnly {
		spec += ":ro"
	}
	return []string{"-v", spec}
}

func tmpfsFlag(v types.ServiceVolumeConfig) []string {
	var opts []string
	if v.Tmpfs != nil && v.Tmpfs.Size > 0 {
		opts = append(opts, "size="+units.MiB(int64(v.Tmpfs.Size)))
	}
	if v.Tmpfs != nil && v.Tmpfs.Mode != 0 {
		opts = append(opts, "mode="+strconv.FormatUint(uint64(v.Tmpfs.Mode), 8))
	}
	if len(opts) == 0 {
		return []string{"--tmpfs", v.Target}
	}
	return []string{"--tmpfs", v.Target + ":" + strings.Join(opts, ",")}
}

func source(p *types.Project, dataDir, replica string, shared map[string]bool, v types.ServiceVolumeConfig) (string, error) {
	if v.Source == "" {
		return naming.AnonymousVolume(p.Name, replica, v.Target), nil
	}
	vol, ok := p.Volumes[v.Source]
	switch {
	case !ok:
		return "", fmt.Errorf("replica %s: volume %q is not defined", replica, v.Source)
	case IsBind(vol):
		return vol.DriverOpts["device"], nil
	case shared[v.Source]:
		return paths.SharedVolume(dataDir, vol.Name), nil
	}
	return vol.Name, nil
}
