package validator

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
)

// Every path in a table must name an attribute, or the attribute it was meant for would be
// reported as ignored.
func TestAttributeTablesNameAttributes(t *testing.T) {
	tables := []struct {
		name  string
		typ   reflect.Type
		known map[string]bool
	}{
		{"service", reflect.TypeFor[types.ServiceConfig](), serviceAttributes},
		{"network", reflect.TypeFor[types.NetworkConfig](), networkAttributes},
		{"volume", reflect.TypeFor[types.VolumeConfig](), volumeAttributes},
		{"file object", reflect.TypeFor[types.FileObjectConfig](), fileObjectAttributes},
	}
	for _, tt := range tables {
		for path := range tt.known {
			if !hasPath(tt.typ, strings.Split(path, ".")) {
				t.Errorf("%s table: %s is not an attribute", tt.name, path)
			}
		}
	}
}

func hasPath(t reflect.Type, keys []string) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if len(keys) == 0 {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for f := range t.Fields() {
		if f.Anonymous && f.Type.Kind() == reflect.Struct && hasPath(f.Type, keys) {
			return true
		}
		if key, ok := yamlKey(f); ok && key == keys[0] {
			return hasPath(f.Type, keys[1:])
		}
	}
	return false
}

func TestIgnoredAttributesAreReported(t *testing.T) {
	yaml := `services:
  a:
    image: x
    stop_signal: SIGINT
    logging:
      driver: json-file
    volumes_from: [b]
    privileged: true
    build:
      context: .
      tags: [x:1]
    deploy:
      replicas: 2
      resources:
        limits:
          cpus: "1"
          pids: 10
        reservations:
          memory: 1g
  b:
    image: x
networks:
  n:
    driver_opts:
      com.docker.network.bridge.name: br0
    ipam:
      driver: default
secrets:
  s:
    file: ./s
    labels:
      k: v
`
	var got []string
	for _, i := range Validate(loadYAML(t, yaml)) {
		if i.Level == Warning && strings.HasSuffix(i.Message, "is not supported and is ignored") {
			got = append(got, i.Where+" "+strings.Fields(i.Message)[0])
		}
	}
	want := []string{
		"network n driver_opts",
		"network n ipam.driver",
		"secret s labels",
		"service a build.tags",
		"service a deploy.resources.limits.pids",
		"service a deploy.resources.reservations",
		"service a logging",
		"service a privileged",
		"service a stop_signal",
		"service a volumes_from",
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestSupportedAttributesAreNotReported(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"env", "labels", "secret"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("K=V\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	yaml := `x-common: &common
  image: x
services:
  base:
    <<: *common
    environment:
      A: b
  a:
    extends: base
    build:
      context: .
      dockerfile: Dockerfile
      args:
        K: V
      target: dev
    command: ["run"]
    entrypoint: ["/bin/sh", "-c"]
    working_dir: /w
    user: "1000"
    env_file: ` + filepath.Join(dir, "env") + `
    label_file: ` + filepath.Join(dir, "labels") + `
    labels:
      k: v
    cap_add: [NET_ADMIN]
    init: true
    read_only: true
    shm_size: 64m
    tmpfs: [/tmp]
    ulimits:
      nofile: 1024
    dns: [1.1.1.1]
    platform: linux/arm64
    expose: ["3000"]
    ports: ["8080:80"]
    profiles: [dev]
    stdin_open: true
    tty: true
    secrets: [s]
    depends_on:
      b:
        condition: service_healthy
    deploy:
      replicas: 1
      resources:
        limits:
          cpus: "2"
          memory: 2g
    x-tunagi:
      http_port: 3000
  b:
    image: x
    healthcheck:
      test: ["CMD", "true"]
secrets:
  s:
    file: ` + filepath.Join(dir, "secret") + `
`
	p := loadYAML(t, yaml)
	p, err := p.WithProfiles([]string{"dev"})
	if err != nil {
		t.Fatal(err)
	}
	if issues := Validate(p); len(issues) > 0 {
		t.Fatalf("issues = %v", issues)
	}
}
