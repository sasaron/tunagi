package compose

import (
	"maps"
	"path/filepath"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/naming"
)

func builds(p *types.Project) []Build {
	var out []Build
	for _, name := range slices.Sorted(maps.Keys(p.Services)) {
		if svc := p.Services[name]; svc.Build != nil {
			out = append(out, Build{Image: image(p, svc), Run: build(p, svc)})
		}
	}
	return out
}

func image(p *types.Project, svc types.ServiceConfig) string {
	if svc.Image != "" {
		return svc.Image
	}
	return naming.DefaultImage(p.Name, svc.Name)
}

func build(p *types.Project, svc types.ServiceConfig) Command {
	b := svc.Build
	cmd := Command{"container", "build", "-t", image(p, svc)}
	if b.Dockerfile != "" {
		dockerfile := b.Dockerfile
		if !filepath.IsAbs(dockerfile) {
			dockerfile = filepath.Join(b.Context, dockerfile)
		}
		cmd = append(cmd, "-f", dockerfile)
	}
	for _, k := range slices.Sorted(maps.Keys(b.Args)) {
		if v := b.Args[k]; v != nil {
			cmd = append(cmd, "--build-arg", k+"="+*v)
		}
	}
	if b.Target != "" {
		cmd = append(cmd, "--target", b.Target)
	}
	if svc.Platform != "" {
		cmd = append(cmd, "--platform", svc.Platform)
	}
	return append(cmd, b.Context)
}
