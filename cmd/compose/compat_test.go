package compose

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
	"time"
)

func tunagi(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	cmd := New()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("tunagi %v: %v\n%s", args, err, out.String())
	}
	return out.String()
}

func inContainer(t *testing.T, name, script string) bool {
	t.Helper()
	return exec.CommandContext(t.Context(), "container", "exec", name, "sh", "-c", script).Run() == nil //nolint:gosec // G204: the tests below pass fixed names and scripts
}

func TestCompatNetworks(t *testing.T) {
	if os.Getenv("TUNAGI_COMPAT") == "" {
		t.Skip("set TUNAGI_COMPAT=1 to run against Apple container")
	}
	dir := "../../testdata/compat/networks"
	for _, project := range []string{"compat1", "compat2"} {
		tunagi(t, "--project-directory", dir, "-p", project, "up", "-d")
		t.Cleanup(func() { tunagi(t, "--project-directory", dir, "-p", project, "down", "-v") })
	}

	tests := []struct {
		name      string
		container string
		script    string
		want      bool
	}{
		{"same network by service name", "compat1-proxy-1", "ping -c1 -W2 api", true},
		{"same network by alias", "compat1-proxy-1", "ping -c1 -W2 backend", true},
		{"other network name does not resolve", "compat1-proxy-1", "nslookup db", false},
		{"service on two networks reaches both", "compat1-api-1", "ping -c1 -W2 db", true},
		{"service on internal and normal networks gets out", "compat1-api-1", "for i in 1 2 3; do wget -q -T5 -O- http://example.com && exit 0; done; exit 1", true},
		{"internal-only service does not get out", "compat1-db-1", "wget -q -T5 -O- http://1.1.1.1", false},
		{"default network is separate", "compat1-worker-1", "ping -c1 -W2 api", false},
		{"network_mode none has only the loopback interface", "compat1-offline-1", `test "$(ip -o addr | grep -vc ' lo ')" = 0`, true},
		{"projects resolve their own service", "compat1-proxy-1", `test "$(nslookup api | grep -c 'Address: 192')" = 1`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inContainer(t, tt.container, tt.script); got != tt.want {
				t.Fatalf("%s: %q succeeded = %v, want %v", tt.container, tt.script, got, tt.want)
			}
		})
	}

	ip := func(name string) string {
		out, err := exec.CommandContext(t.Context(), "container", "exec", name, "sh", "-c", "nslookup api | grep -m1 'Address: 192' | cut -d' ' -f2").Output() //nolint:gosec // G204: the callers below pass fixed names
		if err != nil {
			t.Fatal(err)
		}
		return string(bytes.TrimSpace(out))
	}
	if a, b := ip("compat1-proxy-1"), ip("compat2-proxy-1"); a == "" || a == b {
		t.Fatalf("api resolved to %q in compat1 and %q in compat2", a, b)
	}

	out := tunagi(t, "--project-directory", dir, "-p", "compat1", "up", "-d")
	if !bytes.Contains([]byte(out), []byte("Container compat1-api-1 Running")) {
		t.Fatalf("second up recreated containers:\n%s", out)
	}
}

func TestCompatLifecycle(t *testing.T) {
	if os.Getenv("TUNAGI_COMPAT") == "" {
		t.Skip("set TUNAGI_COMPAT=1 to run against Apple container")
	}
	dir := "../../testdata/compat/lifecycle"
	tunagi(t, "--project-directory", dir, "up", "-d")
	t.Cleanup(func() { tunagi(t, "--project-directory", dir, "down", "-v") })

	if out, err := getEventually(t, "http://127.0.0.1:18081/", 15*time.Second); !bytes.Contains(out, []byte("hello-from-bind")) {
		t.Fatalf("published port served %q, err %v", out, err)
	}
	if again := tunagi(t, "--project-directory", dir, "up", "-d"); bytes.Contains([]byte(again), []byte("Building")) || bytes.Contains([]byte(again), []byte("Recreating")) {
		t.Fatalf("second up rebuilt or recreated:\n%s", again)
	}
	tunagi(t, "--project-directory", dir, "down")
	tunagi(t, "--project-directory", dir, "up", "-d")
	if !inContainer(t, "lifecycle-store-1", `test "$(wc -l < /data/boots)" -ge 2`) {
		t.Fatal("volume data did not survive down and up")
	}
}

func TestCompatHealth(t *testing.T) {
	if os.Getenv("TUNAGI_COMPAT") == "" {
		t.Skip("set TUNAGI_COMPAT=1 to run against Apple container")
	}
	dir := "../../testdata/compat/health"
	out := tunagi(t, "--project-directory", dir, "up", "-d")
	t.Cleanup(func() { tunagi(t, "--project-directory", dir, "down", "-v") })
	if !bytes.Contains([]byte(out), []byte("Container health-db-1 Healthy")) {
		t.Fatalf("db was not reported healthy before app started:\n%s", out)
	}
	if !eventually(15*time.Second, func() bool {
		return inContainer(t, "health-app-1", "test \"$(wget -qO- http://localhost:8080/)\" = ok")
	}) {
		t.Fatal("app could not reach the healthy db by name")
	}
}

func TestCompatVolumes(t *testing.T) {
	if os.Getenv("TUNAGI_COMPAT") == "" {
		t.Skip("set TUNAGI_COMPAT=1 to run against Apple container")
	}
	t.Setenv("TUNAGI_TEST_TOKEN", "s3cr3t")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := "../../testdata/compat/volumes"
	tunagi(t, "--project-directory", dir, "up", "-d")
	t.Cleanup(func() { tunagi(t, "--project-directory", dir, "down", "-v") })

	checks := map[string]string{ //nolint:gosec // G101: s3cr3t is the made-up token set above
		"shared volume between services": `test "$(cat /shared/note)" = written`,
		"config from file":               `test "$(cat /app_conf)" = from-file`,
		"config from content":            `test "$(cat /etc/inline.conf)" = inline-content`,
		"secret from environment":        `test "$(cat /run/secrets/token)" = s3cr3t`,
	}
	for name, script := range checks {
		t.Run(name, func(t *testing.T) {
			for range 10 {
				if inContainer(t, "volumes-reader-1", script) {
					return
				}
				time.Sleep(500 * time.Millisecond)
			}
			t.Fatalf("%q failed in volumes-reader-1", script)
		})
	}
	for _, w := range []string{"volumes-worker-1", "volumes-worker-2"} {
		if !inContainer(t, w, `test "$(cat /cache/owner)" = "$(hostname)"`) {
			t.Fatalf("%s does not have its own anonymous volume", w)
		}
	}
}

// up -d returns before the server in the container listens, as in docker compose.
func getEventually(t *testing.T, url string, timeout time.Duration) ([]byte, error) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		out, err := exec.CommandContext(t.Context(), "curl", "-sf", "-m", "5", url).Output() //nolint:gosec // G204: the tests pass fixed URLs
		if err == nil || time.Now().After(deadline) {
			return out, err
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func eventually(timeout time.Duration, ok func() bool) bool {
	deadline := time.Now().Add(timeout)
	for !ok() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(500 * time.Millisecond)
	}
	return true
}
