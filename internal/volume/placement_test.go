package volume

import (
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
)

func TestSharedVolumesCountsDisabledServices(t *testing.T) {
	mount := []types.ServiceVolumeConfig{{Type: types.VolumeTypeVolume, Source: "data", Target: "/d"}}
	p := &types.Project{
		Services:         types.Services{"a": {Name: "a", Volumes: mount}},
		DisabledServices: types.Services{"b": {Name: "b", Volumes: mount}},
		Volumes:          types.Volumes{"data": {Name: "p_data"}},
	}
	if !Shared(p)["data"] {
		t.Fatal("a volume shared with a service outside the selection must stay in the shared place")
	}
}
