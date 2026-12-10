package compose

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfigMatchesDockerCompose(t *testing.T) {
	if os.Getenv("TUNAGI_PARITY") == "" {
		t.Skip("set TUNAGI_PARITY=1 to compare with docker compose")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not installed")
	}
	for _, key := range []string{"COMPOSE_FILE", "COMPOSE_PROJECT_NAME", "COMPOSE_PROFILES"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dirs, err := filepath.Glob("../../internal/compose/testdata/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal("no fixtures found")
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			docker := exec.CommandContext(t.Context(), "docker", "compose", "--project-directory", dir, "config", "--format", "json") //nolint:gosec // G204: dir comes from the testdata glob above
			if _, err := os.Stat(filepath.Join(dir, "compose.tunagi.yaml")); err == nil {
				docker.Args = append(docker.Args[:2], "--project-directory", dir,
					"-f", filepath.Join(dir, "compose.yaml"), "-f", filepath.Join(dir, "compose.tunagi.yaml"),
					"config", "--format", "json")
				docker.Env = append(os.Environ(),
					"TUNAGI_DOMAIN=shop.tunagi.internal",
					"TUNAGI_PUBLIC_HOST=shop.localhost:8080")
			}
			want, err := docker.Output()
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			cmd := New()
			cmd.SetOut(&got)
			cmd.SetArgs([]string{"--project-directory", dir, "config", "--format", "json"})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			var a, b any
			if err := json.Unmarshal(want, &a); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(got.Bytes(), &b); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(a, b) {
				t.Errorf("docker compose:\n%s\ntunagi:\n%s", want, got.Bytes())
			}
		})
	}
}
