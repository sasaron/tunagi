package loader

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sasaron/tunagi/internal/api"
)

func files(t *testing.T, m map[string]string) string {
	t.Helper()
	for _, key := range []string{"COMPOSE_FILE", "COMPOSE_PROJECT_NAME", "COMPOSE_PROFILES"} {
		unset(t, key)
	}
	dir := t.TempDir()
	for name, body := range m {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func unset(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func env(t *testing.T, o Options, service, key string) string {
	t.Helper()
	p, err := Load(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	v := p.Services[service].Environment[key]
	if v == nil {
		return ""
	}
	return *v
}

func TestAuxFileSeesProjectNameFromComposeFile(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml":  "name: shop\nservices:\n  web:\n    image: nginx\n",
		auxFileNames[0]: "services:\n  web:\n    environment:\n      DOMAIN: ${TUNAGI_DOMAIN}\n      PUBLIC: http://web.${TUNAGI_PUBLIC_HOST}\n",
	})
	o := Options{WorkingDir: dir, Domain: "tunagi.internal", ProxyPort: 8080}
	if got := env(t, o, "web", "DOMAIN"); got != "shop.tunagi.internal" {
		t.Errorf("DOMAIN = %q", got)
	}
	if got := env(t, o, "web", "PUBLIC"); got != "http://web.shop.localhost:8080" {
		t.Errorf("PUBLIC = %q", got)
	}
}

func TestAuxFileFollowsProjectNameOption(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml":  "name: shop\nservices:\n  web:\n    image: nginx\n",
		auxFileNames[0]: "services:\n  web:\n    environment:\n      DOMAIN: ${TUNAGI_DOMAIN}\n",
	})
	o := Options{WorkingDir: dir, ProjectName: "shop-b", Domain: "x.internal"}
	if got := env(t, o, "web", "DOMAIN"); got != "shop-b.x.internal" {
		t.Errorf("DOMAIN = %q", got)
	}
}

func TestAuxFileMergesAfterOverride(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml":          "name: shop\nservices:\n  web:\n    image: nginx\n    environment:\n      A: base\n      B: base\n",
		"compose.override.yaml": "services:\n  web:\n    environment:\n      A: override\n      B: override\n",
		auxFileNames[0]:         "services:\n  web:\n    environment:\n      A: aux\n",
	})
	o := Options{WorkingDir: dir, Domain: "x.internal"}
	if got := env(t, o, "web", "A"); got != "aux" {
		t.Errorf("A = %q, want aux", got)
	}
	if got := env(t, o, "web", "B"); got != "override" {
		t.Errorf("B = %q, want override", got)
	}
}

func TestAuxFileIsNotAddedToExplicitFiles(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml":  "name: shop\nservices:\n  web:\n    image: nginx\n",
		auxFileNames[0]: "services:\n  web:\n    environment:\n      A: aux\n",
	})
	o := Options{WorkingDir: dir, ConfigPaths: []string{filepath.Join(dir, "compose.yaml")}}
	if got := env(t, o, "web", "A"); got != "" {
		t.Errorf("A = %q, want unset", got)
	}
	o.AuxFile = auxFileNames[0]
	if got := env(t, o, "web", "A"); got != "aux" {
		t.Errorf("with AuxFile, A = %q, want aux", got)
	}
}

func TestVarsReachExplicitFiles(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml": "name: shop\nservices:\n  web:\n    image: nginx\n",
		"extra.yaml":   "services:\n  web:\n    environment:\n      DOMAIN: ${TUNAGI_DOMAIN}\n",
	})
	o := Options{WorkingDir: dir, Domain: "x.internal", ConfigPaths: []string{filepath.Join(dir, "compose.yaml"), filepath.Join(dir, "extra.yaml")}}
	if got := env(t, o, "web", "DOMAIN"); got != "shop.x.internal" {
		t.Errorf("DOMAIN = %q", got)
	}
}

func TestAuxFileCannotRenameProject(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml":  "name: shop\nservices:\n  web:\n    image: nginx\n",
		auxFileNames[0]: "name: other\n",
	})
	_, err := Load(context.Background(), Options{WorkingDir: dir})
	if err == nil || !strings.Contains(err.Error(), "project name") {
		t.Fatalf("err = %v, want project name error", err)
	}
}

func TestLabels(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml": "name: shop\nservices:\n  web:\n    image: nginx\n",
	})
	p, err := Load(context.Background(), Options{WorkingDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	labels := p.Services["web"].CustomLabels
	if labels[api.LabelProject] != "shop" || labels[api.LabelService] != "web" || labels[api.LabelWorkingDir] != dir {
		t.Fatalf("labels = %v", labels)
	}
}

func TestNameSuffixRenamesProjectAndVars(t *testing.T) {
	dir := files(t, map[string]string{
		"compose.yaml": "name: shop\nservices:\n  web:\n    image: nginx\n    environment:\n      NET: ${COMPOSE_PROJECT_NAME}_default\n      DOMAIN: ${TUNAGI_DOMAIN}\n",
	})
	o := Options{WorkingDir: dir, Domain: "x.internal", NameSuffix: "fix_login"}
	p, err := Load(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "shop-fix_login" {
		t.Fatalf("name = %q", p.Name)
	}
	if got := *p.Services["web"].Environment["NET"]; got != "shop-fix_login_default" {
		t.Errorf("NET = %q", got)
	}
	if got := *p.Services["web"].Environment["DOMAIN"]; got != "shop-fix_login.x.internal" {
		t.Errorf("DOMAIN = %q", got)
	}
}
