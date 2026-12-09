package validator

import (
	"context"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
)

func loadYAML(t *testing.T, yaml string) *types.Project {
	t.Helper()
	p, err := loader.LoadWithContext(context.Background(), types.ConfigDetails{
		WorkingDir:  t.TempDir(),
		ConfigFiles: []types.ConfigFile{{Filename: "compose.yaml", Content: []byte(yaml)}},
		Environment: types.Mapping{},
	}, func(o *loader.Options) { o.SetProjectName("p", true) })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNetworkModeNoneIsAccepted(t *testing.T) {
	if issues := Validate(loadYAML(t, "services:\n  a:\n    image: x\n    network_mode: none\n")); len(issues) != 0 {
		t.Fatalf("got %v, want no issues", issues)
	}
}

func TestProject(t *testing.T) {
	tests := []struct {
		name  string
		yaml  string
		level Level
		want  string
	}{
		{"host", "services:\n  a:\n    image: x\n    network_mode: host\n", Error, `network_mode "host"`},
		{"none with ports", "services:\n  a:\n    image: x\n    network_mode: none\n    ports: [\"8080:80\"]\n", Warning, "not published"},
		{"service", "services:\n  a:\n    image: x\n  b:\n    image: x\n    network_mode: service:a\n", Error, `network_mode "service:a"`},
		{"fixed address", "services:\n  a:\n    image: x\n    networks:\n      n:\n        ipv4_address: 10.0.0.5\nnetworks:\n  n: {}\n", Error, "fixed addresses"},
		{"gateway", "services:\n  a:\n    image: x\n    networks: [n]\nnetworks:\n  n:\n    ipam:\n      config:\n        - subnet: 10.0.0.0/24\n          gateway: 10.0.0.1\n", Error, "only subnet"},
		{"overlay", "services:\n  a:\n    image: x\n    networks: [n]\nnetworks:\n  n:\n    driver: overlay\n", Error, `driver "overlay"`},
		{"nfs", "services:\n  a:\n    image: x\n    volumes: [\"data:/d\"]\nvolumes:\n  data:\n    driver_opts:\n      type: nfs\n      o: addr=1.2.3.4\n      device: :/x\n", Error, `type "nfs"`},
		{"no host port", "services:\n  a:\n    image: x\n    ports: [\"80\"]\n", Error, "host port is required"},
		{"shared external volume", "services:\n  a:\n    image: x\n    volumes: [\"data:/d\"]\n  b:\n    image: x\n    volumes: [\"data:/d\"]\nvolumes:\n  data:\n    external: true\n", Error, "mounted by 2 containers"},
		{"shared database volume", "services:\n  a:\n    image: postgres:18\n    volumes: [\"data:/d\"]\n  b:\n    image: x\n    volumes: [\"data:/d\"]\nvolumes:\n  data: {}\n", Warning, "file locks"},
		{"healthy without healthcheck", "services:\n  a:\n    image: x\n  b:\n    image: x\n    depends_on:\n      a:\n        condition: service_healthy\n", Error, "no healthcheck"},
		{"restart", "services:\n  a:\n    image: x\n    restart: always\n", Warning, "restart: always"},
		{"hostname", "services:\n  a:\n    image: x\n    hostname: h\n", Warning, "DNS alias"},
		{"hostname with none", "services:\n  a:\n    image: x\n    hostname: h\n    network_mode: none\n", Warning, "hostname is ignored"},
		{"only internal", "services:\n  a:\n    image: x\n    networks: [n]\nnetworks:\n  n:\n    internal: true\n", Warning, "no DNS"},
		{"privileged", "services:\n  a:\n    image: x\n    privileged: true\n", Warning, "privileged"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := Validate(loadYAML(t, tt.yaml))
			for _, i := range issues {
				if i.Level == tt.level && strings.Contains(i.Message, tt.want) {
					return
				}
			}
			t.Fatalf("no %s containing %q in %v", tt.level, tt.want, issues)
		})
	}
}

func TestNotImplemented(t *testing.T) {
	yaml := `services:
  a:
    image: x
    networks: [back]
    healthcheck:
      test: ["CMD", "true"]
    extra_hosts: ["h:1.2.3.4"]
  b:
    image: x
networks:
  back: {}
`
	var got []string
	for _, i := range NotImplemented(loadYAML(t, yaml)) {
		got = append(got, i.Where+" "+strings.Fields(i.Message)[0])
	}
	want := []string{"service a extra_hosts"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestProjectAcceptsSupportedForms(t *testing.T) {
	yaml := `services:
  a:
    image: x
    ports: ["8080:80"]
    networks: [front]
    volumes:
      - data:/data
      - src:/src
      - ./host:/host
volumes:
  data:
    driver_opts:
      size: 10g
  src:
    driver_opts:
      type: none
      o: bind
      device: /tmp
networks:
  front:
    ipam:
      config:
        - subnet: 10.0.0.0/24
`
	if issues := Validate(loadYAML(t, yaml)); len(issues) > 0 {
		t.Fatalf("issues = %v", issues)
	}
}
