package dockerapi

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fake serves the API over a stand-in container CLI and returns the CLI calls.
func fake(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	bin, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "argv.log")
	t.Setenv("FAKE_LOG", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ts := httptest.NewServer(New(Config{Project: "p", Domain: "test", StagingDir: t.TempDir()}))
	t.Cleanup(ts.Close)
	return ts, func() []string {
		b, _ := os.ReadFile(log) //nolint:gosec // G304: the test chose the path
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
}

func call(t *testing.T, method, url string, body io.Reader) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

func createBodyJSON(t *testing.T, extra map[string]any) io.Reader {
	t.Helper()
	b := map[string]any{"Image": "img", "HostConfig": map[string]any{"NetworkMode": "p_default"}}
	maps.Copy(b, extra)
	j, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(j)
}

func mustCreate(t *testing.T, ts *httptest.Server, extra map[string]any) string {
	t.Helper()
	code, out := call(t, "POST", ts.URL+"/v1.44/containers/create?name=fn", createBodyJSON(t, extra))
	if code != 201 {
		t.Fatalf("create: %d %s", code, out)
	}
	var r struct {
		ID string `json:"Id"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func runs(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.HasPrefix(l, "ARGV\trun\t") {
			out = append(out, l)
		}
	}
	return out
}

func TestCreateRefusesUnsafeInput(t *testing.T) {
	ts, _ := fake(t)
	for name, extra := range map[string]map[string]any{
		"bare env key":    {"Env": []string{"AWS_SECRET_ACCESS_KEY"}},
		"tunagi label":    {"Labels": map[string]string{"dev.tunagi.docker-api.project": "other"}},
		"compose label":   {"Labels": map[string]string{"com.docker.compose.project": "other"}},
		"option as image": {"Image": "--help"},
		"other network":   {"HostConfig": map[string]any{"NetworkMode": "other_default"}},
	} {
		if code, out := call(t, "POST", ts.URL+"/containers/create", createBodyJSON(t, extra)); code < 400 {
			t.Errorf("%s: create returned %d %s", name, code, out)
		}
	}
}

func TestStartPutsProjectLabelLast(t *testing.T) {
	ts, calls := fake(t)
	id := mustCreate(t, ts, map[string]any{"Labels": map[string]string{"z": "1"}})
	if code, out := call(t, "POST", ts.URL+"/containers/"+id+"/start", nil); code != 204 {
		t.Fatalf("start: %d %s", code, out)
	}
	r := runs(calls())
	if len(r) != 1 || !strings.Contains(r[0], "--label\tz=1\t--label\tdev.tunagi.docker-api.project=p") {
		t.Fatalf("run = %q", r)
	}
}

func TestConcurrentStartRunsOnce(t *testing.T) {
	ts, calls := fake(t)
	id := mustCreate(t, ts, nil)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			call(t, "POST", ts.URL+"/containers/"+id+"/start", nil)
			call(t, "GET", ts.URL+"/containers/"+id+"/json", nil)
		})
	}
	wg.Wait()
	if r := runs(calls()); len(r) != 1 {
		t.Fatalf("container run called %d times", len(r))
	}
}

func TestBrokenArchiveIsNotMounted(t *testing.T) {
	ts, calls := fake(t)
	id := mustCreate(t, ts, nil)
	b := archive(t,
		&tar.Header{Name: "opt/a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1},
		&tar.Header{Name: "opt/link", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
	)
	if code, _ := call(t, "PUT", ts.URL+"/containers/"+id+"/archive?path=/", b); code != 500 {
		t.Fatalf("archive put: %d", code)
	}
	call(t, "POST", ts.URL+"/containers/"+id+"/start", nil)
	if r := runs(calls()); len(r) != 1 || strings.Contains(r[0], "\t-v\t") {
		t.Fatalf("run = %q", r)
	}
}

func TestListWithoutContainersIsEmptyArray(t *testing.T) {
	ts, _ := fake(t)
	if _, out := call(t, "GET", ts.URL+"/containers/json", nil); strings.TrimSpace(out) != "[]" {
		t.Fatalf("list = %s", out)
	}
}

func TestStopWithoutLimitUsesDefault(t *testing.T) {
	ts, calls := fake(t)
	id := mustCreate(t, ts, nil)
	call(t, "POST", ts.URL+"/containers/"+id+"/start", nil)
	if code, out := call(t, "POST", ts.URL+"/containers/"+id+"/stop?t=-1", nil); code != 204 {
		t.Fatalf("stop: %d %s", code, out)
	}
	for _, l := range calls() {
		if strings.HasPrefix(l, "ARGV\tstop") && strings.Contains(l, "--time") {
			t.Fatalf("stop = %q", l)
		}
	}
	if _, out := call(t, "GET", ts.URL+"/containers/"+id+"/json", nil); !strings.Contains(out, `"Status":"exited"`) {
		t.Fatalf("inspect after stop = %s", out)
	}
}

func TestInspectUnknownContainerIsNotFound(t *testing.T) {
	ts, _ := fake(t)
	if code, out := call(t, "GET", ts.URL+"/containers/nope/json", nil); code != 404 {
		t.Fatalf("inspect: %d %s", code, out)
	}
}
