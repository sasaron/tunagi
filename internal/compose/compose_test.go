package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/settings"
)

type fakeRunner struct {
	containers []map[string]any
	networks   []map[string]any
	fail       map[string]error
	ran        []string
}

func (f *fakeRunner) Run(_ context.Context, args []string, _ io.Reader, _, _ io.Writer) error {
	line := strings.Join(args, " ")
	f.ran = append(f.ran, line)
	for prefix, err := range f.fail {
		if strings.HasPrefix(line, prefix) {
			return err
		}
	}
	return nil
}

func (f *fakeRunner) Output(_ context.Context, args []string) ([]byte, error) {
	switch strings.Join(args, " ") {
	case "container list --all --format json":
		return json.Marshal(f.containers)
	case "container network list --format json":
		return json.Marshal(f.networks)
	case "container volume list --format json":
		return []byte("[]"), nil
	}
	return nil, errors.New("unexpected " + strings.Join(args, " "))
}

func containerJSON(id, state string, labels map[string]string) map[string]any {
	return map[string]any{
		"id":            id,
		"configuration": map[string]any{"labels": labels},
		"status":        map[string]any{"state": state},
	}
}

func load(t *testing.T, yaml string) *types.Project {
	t.Helper()
	p, err := loader.LoadWithContext(context.Background(), types.ConfigDetails{
		WorkingDir:  t.TempDir(),
		ConfigFiles: []types.ConfigFile{{Filename: "compose.yaml", Content: []byte(yaml)}},
		Environment: types.Mapping{},
	}, func(o *loader.Options) { o.SetProjectName("p", true) })
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range p.Services {
		s.CustomLabels = map[string]string{api.LabelProject: "p", api.LabelService: name}
		p.Services[name] = s
	}
	return p
}

var testSettings = settings.Settings{Domain: "t.internal"}

func hashOf(t *testing.T, p *types.Project, name string) string {
	t.Helper()
	pl, err := DesiredState(p, testSettings, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pl.Containers {
		if c.Name == name {
			return c.Hash
		}
	}
	t.Fatalf("no container %s", name)
	return ""
}

func ranWith(ran []string, prefix string) []string {
	var out []string
	for _, r := range ran {
		if strings.HasPrefix(r, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func TestUpKeepsUnchangedAndRecreatesChanged(t *testing.T) {
	p := load(t, "services:\n  a:\n    image: x\n  b:\n    image: y\n")
	f := &fakeRunner{
		containers: []map[string]any{
			containerJSON("p-a-1", "running", map[string]string{api.LabelProject: "p", api.LabelService: "a", api.LabelConfigHash: hashOf(t, p, "p-a-1")}),
			containerJSON("p-b-1", "running", map[string]string{api.LabelProject: "p", api.LabelService: "b", api.LabelConfigHash: "old"}),
		},
		networks: []map[string]any{{"id": "p_default", "configuration": map[string]any{"labels": map[string]string{}}}},
	}
	e := Service{Client: container.Client{Runner: f}, Out: io.Discard, Err: io.Discard}
	if _, err := e.Up(context.Background(), p, testSettings, api.UpOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := ranWith(f.ran, "container run"); len(got) != 1 || !strings.Contains(got[0], "--name p-b-1") {
		t.Fatalf("runs = %v, want only p-b-1", got)
	}
	if got := ranWith(f.ran, "container delete"); len(got) != 1 || got[0] != "container delete --force p-b-1" {
		t.Fatalf("deletes = %v", got)
	}
}

func TestUpStopsWhenOneshotFails(t *testing.T) {
	p := load(t, `services:
  migrate:
    image: x
  app:
    image: y
    depends_on:
      migrate:
        condition: service_completed_successfully
`)
	f := &fakeRunner{fail: map[string]error{"container run --progress none --name p-migrate-1": errors.New("exit status 1")}}
	e := Service{Client: container.Client{Runner: f}, Out: io.Discard, Err: io.Discard}
	_, err := e.Up(context.Background(), p, testSettings, api.UpOptions{})
	if err == nil || !strings.Contains(err.Error(), "migrate did not complete") {
		t.Fatalf("err = %v", err)
	}
	if got := ranWith(f.ran, "container run --progress none -d --name p-app-1"); len(got) != 0 {
		t.Fatalf("app started after failed migrate: %v", got)
	}
}

func TestDownIgnoresContainersAlreadyGone(t *testing.T) {
	f := &fakeRunner{
		containers: []map[string]any{
			containerJSON("p-a-1", "running", map[string]string{api.LabelProject: "p"}),
			containerJSON("p-a-run-1", "running", map[string]string{api.LabelProject: "p"}),
			containerJSON("p-b-1", "running", map[string]string{api.LabelProject: "p"}),
			containerJSON("q-a-1", "running", map[string]string{api.LabelProject: "q"}),
		},
		fail: map[string]error{"container delete --force p-a-run-1": fmt.Errorf("%w: exit status 1", api.ErrNotFound)},
	}
	e := Service{Client: container.Client{Runner: f}, Out: io.Discard, Err: io.Discard}
	if err := e.Down(context.Background(), "p", settings.Settings{DataDir: t.TempDir()}, false); err != nil {
		t.Fatal(err)
	}
	got := ranWith(f.ran, "container delete")
	want := []string{"container delete --force p-a-1", "container delete --force p-a-run-1", "container delete --force p-b-1"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("deletes = %v", got)
	}
}
