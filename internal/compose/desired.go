package compose

import (
	"maps"
	"slices"
	"strconv"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/api"
	"github.com/sasaron/tunagi/internal/settings"
	"github.com/sasaron/tunagi/internal/volume"
)

type Resource struct {
	Name     string
	External bool
	Hash     string
	Create   Command
}

type Container struct {
	Service      string
	Image        string
	Name         string
	Oneshot      bool
	Hash         string
	LoopbackPort string
	Aliases      map[string][]string
	Run          Command
}

func (c Container) PublishOnLoopback(hostPort int) Command {
	target := "127.0.0.1:" + strconv.Itoa(hostPort)
	flags := Command{"-p", target + ":" + c.LoopbackPort, "--label", api.LabelProxyTarget + "=" + target}
	return slices.Concat(c.Run[:4], flags, c.Run[4:])
}

type Desired struct {
	Builds     []Build
	Networks   []Resource
	Volumes    []Resource
	Dirs       []string
	Files      []File
	Containers []Container
}

type File struct {
	Path    string
	Content string
	Mode    uint32
}

type Build struct {
	Image string
	Run   Command
}

func (p Desired) images() []string {
	var out []string
	for _, c := range p.Containers {
		if !slices.Contains(out, c.Image) {
			out = append(out, c.Image)
		}
	}
	for _, b := range p.Builds {
		if !slices.Contains(out, b.Image) {
			out = append(out, b.Image)
		}
	}
	return out
}

func (p Desired) Commands() []Command {
	var cmds []Command
	for _, b := range p.Builds {
		cmds = append(cmds, b.Run)
	}
	for _, r := range append(slices.Clone(p.Networks), p.Volumes...) {
		if !r.External {
			cmds = append(cmds, r.Create)
		}
	}
	for _, c := range p.Containers {
		cmds = append(cmds, c.Run)
	}
	return cmds
}

type NetworkLabels map[string]map[string]string

func DesiredState(p *types.Project, s settings.Settings, existing NetworkLabels) (Desired, error) {
	out := Desired{Builds: builds(p), Networks: networks(p)}
	named, dirs := volume.Specs(p, s.DataDir)
	out.Volumes, out.Dirs = resources(named), dirs
	files, err := objectFiles(p, s.DataDir)
	if err != nil {
		return out, err
	}
	out.Files = files
	out.Containers, err = containers(p, s, existing)
	if err != nil {
		return out, err
	}
	out.Volumes = append(out.Volumes, resources(volume.Anonymous(p))...)
	return out, checkAliases(out.Containers)
}

func networks(p *types.Project) []Resource {
	var out []Resource
	for _, key := range slices.Sorted(maps.Keys(p.Networks)) {
		n := p.Networks[key]
		out = append(out, Resource{Name: networkName(n), External: bool(n.External), Hash: networkHash(n), Create: networkCreate(p.Name, key, n)})
	}
	return out
}

func containers(p *types.Project, s settings.Settings, existing NetworkLabels) ([]Container, error) {
	order, err := serviceOrder(p)
	if err != nil {
		return nil, err
	}
	domains := networkDomains(p, s.Domain, existing)
	oneshot := oneshotServices(p)
	var out []Container
	for _, name := range order {
		svc := p.Services[name]
		for n := 1; n <= svc.GetScale(); n++ {
			c, err := run(p, s, svc, runOptions{number: n, oneshot: oneshot[name]}, domains)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func resources(specs []volume.Spec) []Resource {
	out := make([]Resource, len(specs))
	for i, v := range specs {
		out[i] = Resource{Name: v.Name, External: v.External, Create: Command(v.Create)}
	}
	return out
}
