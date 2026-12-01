package compose

import (
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/container"
)

func observedContainer(state, hash, digest string, labels map[string]string) container.Container {
	l := map[string]string{api.LabelConfigHash: hash}
	for k, v := range labels {
		l[k] = v
	}
	return container.Container{State: state, Labels: l, ImageDigest: digest}
}

func TestReconcileChoosesOneOperationPerContainer(t *testing.T) {
	p := &types.Project{Name: "p", Services: types.Services{"a": {Name: "a"}, "b": {Name: "b"}, "c": {Name: "c"}, "d": {Name: "d"}, "e": {Name: "e"}}}
	desired := Desired{Containers: []Container{
		{Service: "a", Name: "p-a-1", Hash: "h", Image: "img"},
		{Service: "b", Name: "p-b-1", Hash: "h", Image: "img"},
		{Service: "c", Name: "p-c-1", Hash: "new", Image: "img"},
		{Service: "d", Name: "p-d-1", Hash: "h", Image: "img"},
		{Service: "e", Name: "p-e-1", Hash: "h", Image: "other"},
	}}
	observed := ObservedState{
		Containers: map[string]container.Container{
			"p-a-1": observedContainer("running", "h", "sha:1", nil),
			"p-b-1": observedContainer("stopped", "h", "sha:1", nil),
			"p-c-1": observedContainer("running", "old", "sha:1", nil),
			"p-e-1": observedContainer("running", "h", "sha:old", nil),
		},
		Images: map[string]string{"img": "sha:1", "other": "sha:new"},
	}
	plan, err := reconcile(p, desired, observed, reconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := `keep container p-a-1
start container p-b-1
recreate container p-c-1 (configuration changed)
create container p-d-1
recreate container p-e-1 (image changed)
`
	if got := plan.String(); got != want {
		t.Fatalf("got:\n%swant:\n%s", got, want)
	}
}

func TestReconcileRemovesStaleAndWarnsAboutOrphans(t *testing.T) {
	p := &types.Project{Name: "p", Services: types.Services{"a": {Name: "a"}}}
	observed := ObservedState{Containers: map[string]container.Container{
		"p-a-2":    observedContainer("running", "h", "", map[string]string{api.LabelService: "a"}),
		"p-gone-1": observedContainer("running", "h", "", map[string]string{api.LabelService: "gone"}),
	}}
	plan, err := reconcile(p, Desired{}, observed, reconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.String(); !strings.Contains(got, "remove container p-a-2 (no longer needed)") || !strings.Contains(got, "warning: found orphan container p-gone-1") {
		t.Fatalf("plan:\n%s", got)
	}
	plan, _ = reconcile(p, Desired{}, observed, reconcileOptions{removeOrphans: true})
	if !strings.Contains(plan.String(), "remove container p-gone-1 (orphan)") {
		t.Fatalf("plan with --remove-orphans:\n%s", plan)
	}
}

func TestReconcileWaitsBeforeDependents(t *testing.T) {
	hc := &types.HealthCheckConfig{Test: types.HealthCheckTest{"CMD", "true"}}
	p := &types.Project{Name: "p", Services: types.Services{
		"db":  {Name: "db", HealthCheck: hc},
		"app": {Name: "app", DependsOn: types.DependsOnConfig{"db": {Condition: types.ServiceConditionHealthy}}},
	}}
	desired := Desired{Containers: []Container{{Service: "db", Name: "p-db-1"}, {Service: "app", Name: "p-app-1"}}}
	plan, err := reconcile(p, desired, ObservedState{Containers: map[string]container.Container{}}, reconcileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := "create container p-db-1\nwait until healthy p-db-1\ncreate container p-app-1\n"
	if got := plan.String(); got != want {
		t.Fatalf("got:\n%swant:\n%s", got, want)
	}
}
