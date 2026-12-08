package compose

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/settings"
	"github.com/sasaron/tunagi/pkg/api"
)

var (
	update      = flag.Bool("update", false, "rewrite golden files")
	hashPattern = regexp.MustCompile(`config-hash=[0-9a-f]{64}`)
)

func TestUpGolden(t *testing.T) {
	for _, key := range []string{"COMPOSE_FILE", "COMPOSE_PROJECT_NAME", "COMPOSE_PROFILES"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	cases, err := filepath.Glob("testdata/*/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		dir, err := filepath.Abs(filepath.Dir(c))
		if err != nil {
			t.Fatal(err)
		}
		t.Run(filepath.Base(dir), func(t *testing.T) {
			s := api.Settings{Domain: settings.DefaultDomain}
			p, err := loader.Load(context.Background(), loader.Options{WorkingDir: dir, Domain: s.Domain, ProxyPort: settings.DefaultProxyPort})
			if err != nil {
				t.Fatal(err)
			}
			pl, err := DesiredState(p, s, nil)
			if err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			for _, cmd := range pl.Commands() {
				b.WriteString(cmd.String())
				b.WriteString("\n")
			}
			got := hashPattern.ReplaceAllString(strings.ReplaceAll(b.String(), dir, "$DIR"), "config-hash=<hash>")
			golden := filepath.Join(dir, "want.txt")
			if *update {
				err = os.WriteFile(golden, []byte(got), 0o644) //nolint:gosec // G306: a golden file is checked in, and git records it as 0644
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden) //nolint:gosec // G304: the path comes from the testdata glob above
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestQuote(t *testing.T) {
	cmd := Command{"container", "run", "-e", "A=b c", "-e", "B=it's", "x"}
	want := `container run -e 'A=b c' -e 'B=it'\''s' x`
	if got := cmd.String(); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestHashIgnoresHowFilesWereGiven(t *testing.T) {
	s := api.Settings{Domain: "t.internal", DataDir: t.TempDir()}
	hash := func(configFiles, content string) string {
		p := &types.Project{
			Name:     "p",
			Services: types.Services{"a": {Name: "a", Image: "x", Configs: []types.ServiceConfigObjConfig{{Source: "c"}}, CustomLabels: map[string]string{api.LabelConfigFiles: configFiles}}},
			Configs:  types.Configs{"c": {Content: content}},
		}
		pl, err := DesiredState(p, s, nil)
		if err != nil {
			t.Fatal(err)
		}
		return pl.Containers[0].Hash
	}
	if hash("compose.yaml", "v1") != hash("compose.yaml,alt.yaml", "v1") {
		t.Error("the files given on the command line changed the hash")
	}
	if hash("compose.yaml", "v1") == hash("compose.yaml", "v2") {
		t.Error("a changed config content did not change the hash")
	}
}

func TestUpRejectsNamesThatCollide(t *testing.T) {
	s := api.Settings{Domain: "t.internal"}
	net := map[string]*types.ServiceNetworkConfig{"default": nil}
	p := &types.Project{
		Name:     "p",
		Networks: types.Networks{"default": {Name: "p_default"}},
		Services: types.Services{
			"web":   {Name: "web", Image: "x", Networks: net},
			"web-1": {Name: "web-1", Image: "x", Networks: net},
		},
	}
	if _, err := DesiredState(p, s, nil); err == nil || !strings.Contains(err.Error(), "web-1.default.p.t.internal") {
		t.Fatalf("err = %v", err)
	}
}

func TestContainerNameIsUsedAndResolvable(t *testing.T) {
	s := api.Settings{Domain: "t.internal"}
	p := &types.Project{
		Name:     "p",
		Networks: types.Networks{"default": {Name: "p_default"}},
		Services: types.Services{"cache": {Name: "cache", Image: "x", ContainerName: "mycache", Networks: map[string]*types.ServiceNetworkConfig{"default": nil}}},
	}
	pl, err := DesiredState(p, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := pl.Containers[0]
	if c.Name != "mycache" || !slices.Contains(c.Aliases["p_default"], "mycache.default.p.t.internal") {
		t.Fatalf("name %q aliases %v", c.Name, c.Aliases)
	}
}
