package dns

import (
	"slices"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
)

func TestServiceNamesOnlyFirstReplicaSharesNames(t *testing.T) {
	svc := types.ServiceConfig{Name: "api", Hostname: "h", ContainerName: "c", Networks: map[string]*types.ServiceNetworkConfig{"front": {Aliases: []string{"backend"}}}}
	if got := ServiceNames(svc, "front", 1); !slices.Equal(got, []string{"api", "h", "c", "backend", "api-1"}) {
		t.Errorf("replica 1: %v", got)
	}
	if got := ServiceNames(svc, "front", 2); !slices.Equal(got, []string{"api-2"}) {
		t.Errorf("replica 2: %v", got)
	}
}

func TestRegistryRejectsTwoServicesWithOneName(t *testing.T) {
	r := NewRegistry()
	if err := r.Add("net", "web-1.default.p.x", "web"); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("net", "web-1.default.p.x", "web"); err != nil {
		t.Fatalf("same service twice: %v", err)
	}
	if err := r.Add("net", "web-1.default.p.x", "web-1"); err == nil {
		t.Fatal("two services got the same name")
	}
	if err := r.Add("other", "web-1.default.p.x", "web-1"); err != nil {
		t.Fatalf("other network: %v", err)
	}
}
