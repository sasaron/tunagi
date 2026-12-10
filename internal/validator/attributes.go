package validator

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
)

// The compose specification asks an implementation to warn about the attributes it does not
// support. The tables below list the attributes tunagi reads, by their path of yaml keys. An
// attribute with a value that is not listed is reported as ignored, so an attribute that
// compose-go adds later is reported too instead of being dropped without a word.
//
// A listed struct is not looked into. A struct with listed children is looked into, and its
// other children are reported. Lists and maps are taken as a whole.

// serviceAttributes are the service attributes tunagi reads, or that compose-go resolves while
// loading, or that another check in this package reports on.
var serviceAttributes = set(
	"build.context", "build.dockerfile", "build.args", "build.target",
	"cap_add", "cap_drop",
	"command", "entrypoint", "working_dir", "user",
	"configs", "secrets",
	"container_name", "hostname",
	"cpus", "mem_limit",
	"deploy.replicas", "deploy.restart_policy",
	"deploy.resources.limits.cpus", "deploy.resources.limits.memory",
	"depends_on", "healthcheck",
	"dns", "dns_opt", "dns_search",
	"environment", "env_file",
	"expose", "ports",
	"extends",              // resolved by compose-go
	"extra_hosts", "links", // reported by NotImplemented
	"image", "platform",
	"init", "read_only", "shm_size", "tmpfs", "ulimits",
	"labels", "label_file",
	"name", "profiles", "scale",
	"network_mode", "networks",
	"provider", "restart",
	"stdin_open", "tty",
	"volumes",
)

var networkAttributes = set(
	"name", "driver", "external", "internal", "labels",
	"ipam.config",
)

var volumeAttributes = set(
	"name", "driver", "driver_opts", "external", "labels",
)

var fileObjectAttributes = set(
	"name", "file", "environment", "content", "external",
)

func set(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// ignoredAttributes returns the paths of the attributes in v that have a value but are not in
// known, sorted.
func ignoredAttributes(v any, known map[string]bool) []string {
	var out []string
	walk(reflect.ValueOf(v), "", known, &out)
	slices.Sort(out)
	return out
}

func walk(v reflect.Value, prefix string, known map[string]bool, out *[]string) {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			walk(v.Field(i), prefix, known, out)
			continue
		}
		key, ok := yamlKey(f)
		if !ok {
			continue
		}
		path := prefix + key
		fv := v.Field(i)
		switch {
		case known[path]:
		case hasChildren(known, path):
			for fv.Kind() == reflect.Pointer {
				if fv.IsNil() {
					break
				}
				fv = fv.Elem()
			}
			if fv.Kind() == reflect.Struct {
				walk(fv, path+".", known, out)
			}
		case !fv.IsZero():
			*out = append(*out, path)
		}
	}
}

// yamlKey returns the key of a field in a compose file. Fields that are not in the file and
// the x- extensions, which the specification leaves to each implementation, have none.
func yamlKey(f reflect.StructField) (string, bool) {
	name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
	if name == "" || name == "-" || strings.HasPrefix(name, "#") {
		return "", false
	}
	return name, true
}

func hasChildren(known map[string]bool, path string) bool {
	return slices.ContainsFunc(slices.Collect(maps.Keys(known)), func(k string) bool {
		return strings.HasPrefix(k, path+".")
	})
}

func (c *checker) ignored(where string, v any, known map[string]bool) {
	for _, path := range ignoredAttributes(v, known) {
		c.add(Warning, where, "%s is not supported and is ignored", path)
	}
}

func (c *checker) projectAttributes(p *types.Project) {
	for _, name := range slices.Sorted(maps.Keys(p.Configs)) {
		c.ignored("config "+name, types.FileObjectConfig(p.Configs[name]), fileObjectAttributes)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Secrets)) {
		c.ignored("secret "+name, types.FileObjectConfig(p.Secrets[name]), fileObjectAttributes)
	}
	if len(p.Models) > 0 {
		c.add(Warning, "project", "models is not supported and is ignored")
	}
}
