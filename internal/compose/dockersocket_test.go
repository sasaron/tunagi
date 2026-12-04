package compose

import (
	"slices"
	"strings"
	"testing"
)

func TestDockerSocketMount(t *testing.T) {
	const ours = "DOCKER_HOST=unix:///var/host-services/ssh-auth.sock"
	for name, c := range map[string]struct {
		service string
		want    []string
		refuse  []string
	}{
		"short": {
			service: "volumes: ['/var/run/docker.sock:/var/run/docker.sock']",
			want:    []string{"--ssh", ours, "HOSTNAME=p-s-1"},
			refuse:  []string{"/var/run/docker.sock"},
		},
		"long, read only": {
			service: "volumes: [{type: bind, source: /var/run/docker.sock, target: /var/run/docker.sock, read_only: true}]",
			want:    []string{"--ssh", ours},
		},
		"unix DOCKER_HOST at the mount": {
			service: "volumes: ['/var/run/docker.sock:/tmp/docker.sock']\n    environment: {DOCKER_HOST: 'unix:///tmp/docker.sock'}",
			want:    []string{"--ssh", ours},
			refuse:  []string{"DOCKER_HOST=unix:///tmp/docker.sock"},
		},
		"tcp DOCKER_HOST": {
			service: "volumes: ['/var/run/docker.sock:/var/run/docker.sock']\n    environment: {DOCKER_HOST: 'tcp://dind:2375'}",
			want:    []string{"DOCKER_HOST=tcp://dind:2375"},
			refuse:  []string{ours},
		},
		"no socket": {
			service: "volumes: ['/tmp/x:/x']",
			refuse:  []string{"--ssh", ours},
		},
	} {
		p := load(t, "name: p\nservices:\n  s:\n    image: img\n    "+c.service+"\n")
		d, err := DesiredState(p, testSettings, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		run := []string(d.Containers[0].Run)
		for _, w := range c.want {
			if !slices.Contains(run, w) {
				t.Errorf("%s: %q lacks %s", name, run, w)
			}
		}
		for _, r := range c.refuse {
			if slices.ContainsFunc(run, func(a string) bool { return strings.Contains(a, r) }) {
				t.Errorf("%s: %q has %s", name, run, r)
			}
		}
	}
}
