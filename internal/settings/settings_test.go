package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sasaron/tunagi/pkg/api"
)

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefaultsWithoutFiles(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "none.toml"), "")
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{Settings: api.Settings{Domain: DefaultDomain, DataDir: got.DataDir}, ProxyPort: DefaultProxyPort}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadRepoOverridesUserDefaults(t *testing.T) {
	user := write(t, "domain = \"box.internal\"\n[proxy]\nport = 9000\n[defaults]\nmemory = \"2g\"\ncpus = 2\n")
	repo := write(t, "[defaults]\nmemory = \"4g\"\n[worktree]\nenabled = true\n")
	got, err := Load(user, repo)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{Settings: api.Settings{Domain: "box.internal", Memory: "4g", CPUs: 2, DataDir: got.DataDir}, ProxyPort: 9000, Worktree: true}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadRejectsMachineSettingsInRepo(t *testing.T) {
	repo := write(t, "domain = \"other.internal\"\n")
	_, err := Load("", repo)
	if err == nil || !strings.Contains(err.Error(), "domain") {
		t.Fatalf("err = %v, want an error naming domain", err)
	}
}
