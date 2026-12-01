package compose

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/hash"
	"github.com/sasaron/tunagi/internal/paths"
)

func objectFiles(p *types.Project, dataDir string) ([]File, error) {
	var out []File
	add := func(kind string, name string, o types.FileObjectConfig, mode uint32) error {
		if o.File != "" || bool(o.External) {
			return nil
		}
		content := o.Content
		if o.Environment != "" {
			v, ok := p.Environment[o.Environment]
			if !ok {
				return fmt.Errorf("%s %s: environment variable %s is not set", kind, name, o.Environment)
			}
			content = v
		}
		out = append(out, File{Path: paths.ProjectObject(dataDir, p.Name, kind, name), Content: content, Mode: mode})
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(p.Configs)) {
		if err := add("configs", name, types.FileObjectConfig(p.Configs[name]), 0o644); err != nil {
			return nil, err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Secrets)) {
		if err := add("secrets", name, types.FileObjectConfig(p.Secrets[name]), 0o600); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func objectContents(p *types.Project, dataDir string, svc types.ServiceConfig) []string {
	files, err := objectFiles(p, dataDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, ref := range svc.Configs {
		out = append(out, objectContent(files, p.Configs[ref.Source].File, paths.ProjectObject(dataDir, p.Name, "configs", ref.Source)))
	}
	for _, ref := range svc.Secrets {
		out = append(out, objectContent(files, p.Secrets[ref.Source].File, paths.ProjectObject(dataDir, p.Name, "secrets", ref.Source)))
	}
	return out
}

func objectContent(files []File, source, generated string) string {
	if source != "" {
		return "file:" + source
	}
	for _, f := range files {
		if f.Path == generated {
			return hash.Of(f.Content)
		}
	}
	return ""
}

func objectMounts(p *types.Project, dataDir string, svc types.ServiceConfig) []string {
	var out []string
	add := func(kind, defaultDir string, ref types.FileReferenceConfig, o types.FileObjectConfig) {
		target := ref.Target
		if target == "" {
			target = defaultDir + ref.Source
		} else if !strings.HasPrefix(target, "/") {
			target = defaultDir + target
		}
		source := o.File
		if source == "" {
			source = paths.ProjectObject(dataDir, p.Name, kind, ref.Source)
		}
		out = append(out, "-v", source+":"+target+":ro")
	}
	for _, ref := range svc.Configs {
		add("configs", "/", types.FileReferenceConfig(ref), types.FileObjectConfig(p.Configs[ref.Source]))
	}
	for _, ref := range svc.Secrets {
		add("secrets", "/run/secrets/", types.FileReferenceConfig(ref), types.FileObjectConfig(p.Secrets[ref.Source]))
	}
	return out
}
