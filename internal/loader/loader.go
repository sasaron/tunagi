// Package loader loads compose files, helper files and settings for a request from the
// command line, and checks for attributes that can't be reproduced.
package loader

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/consts"
	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/pkg/api"
)

const (
	envDomain     = "TUNAGI_DOMAIN"
	envPublicHost = "TUNAGI_PUBLIC_HOST"
)

var auxFileNames = []string{"compose.tunagi.yaml", "compose.tunagi.yml"}

type Options struct {
	WorkingDir  string
	ConfigPaths []string
	ProjectName string
	Profiles    []string
	EnvFiles    []string
	Services    []string
	AuxFile     string
	Domain      string
	ProxyPort   int
	NameSuffix  string
}

func Load(ctx context.Context, o Options) (*types.Project, error) {
	base, err := projectOptions(o, nil)
	if err != nil {
		return nil, err
	}
	first, err := base.LoadProject(ctx)
	if err != nil {
		return nil, err
	}
	if first.Name == "" {
		return nil, errors.New("project name can't be empty")
	}
	aux, err := auxFile(o, base)
	if err != nil {
		return nil, err
	}
	name, vars := projectName(first.Name, o)
	if o.NameSuffix != "" {
		o.ProjectName = name
	}
	p, err := loadWith(ctx, o, vars, aux)
	if err != nil {
		return nil, err
	}
	if p.Name != name {
		return nil, fmt.Errorf("%s changes the project name from %q to %q; set the name in the compose file instead", filepath.Base(aux), name, p.Name)
	}
	return postProcess(p, o)
}

func projectName(loaded string, o Options) (name string, vars []string) {
	name = loaded
	if o.NameSuffix != "" {
		name += "-" + dns.Label(o.NameSuffix)
		vars = append(vars, "COMPOSE_PROJECT_NAME="+name)
	}
	return name, append(vars, interpolationVars(name, o.Domain, o.ProxyPort)...)
}

func loadWith(ctx context.Context, o Options, vars []string, aux string) (*types.Project, error) {
	po, err := projectOptions(o, vars)
	if err != nil {
		return nil, err
	}
	if aux != "" {
		po.ConfigPaths = append(po.ConfigPaths, aux)
	}
	return po.LoadProject(ctx)
}

func interpolationVars(projectName, domain string, proxyPort int) []string {
	return []string{
		envDomain + "=" + dns.ProjectDomain(projectName, domain),
		envPublicHost + "=" + dns.PublicHost(projectName, proxyPort),
	}
}

func projectOptions(o Options, vars []string) (*cli.ProjectOptions, error) {
	fns := []cli.ProjectOptionsFn{
		cli.WithWorkingDirectory(o.WorkingDir),
		cli.WithOsEnv,
	}
	if o.WorkingDir == "" {
		if pwd, err := os.Getwd(); err == nil {
			fns = append(fns, cli.WithEnv([]string{"PWD=" + pwd}))
		}
	}
	fns = append(fns,
		cli.WithEnvFiles(o.EnvFiles...),
		cli.WithDotEnv,
		cli.WithConfigFileEnv,
		cli.WithDefaultConfigPath,
		// The directory found above may hold another .env, so both run again, as in docker compose.
		cli.WithEnvFiles(o.EnvFiles...), //nolint:gocritic // dupOption: see the comment above
		cli.WithDotEnv,                  //nolint:gocritic // dupOption: see the comment above
		cli.WithDefaultProfiles(o.Profiles...),
		cli.WithName(o.ProjectName),
	)
	if len(vars) > 0 {
		fns = append(fns, cli.WithEnv(vars))
	}
	return cli.NewProjectOptions(o.ConfigPaths, fns...)
}

func auxFile(o Options, po *cli.ProjectOptions) (string, error) {
	if o.AuxFile != "" {
		path := o.AuxFile
		if !filepath.IsAbs(path) && o.WorkingDir != "" {
			path = filepath.Join(o.WorkingDir, path)
		}
		if _, err := os.Stat(path); err != nil {
			return "", err
		}
		return path, nil
	}
	if len(o.ConfigPaths) > 0 || po.Environment[consts.ComposeFilePath] != "" || len(po.ConfigPaths) == 0 {
		return "", nil
	}
	dir := filepath.Dir(po.ConfigPaths[0])
	for _, name := range auxFileNames {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", nil
}

func postProcess(p *types.Project, o Options) (*types.Project, error) {
	p, err := p.WithServicesEnabled(o.Services...)
	if err != nil {
		return nil, err
	}
	for name := range p.Services {
		s := p.Services[name]
		s.CustomLabels = map[string]string{
			api.LabelProject:     p.Name,
			api.LabelService:     name,
			api.LabelWorkingDir:  p.WorkingDir,
			api.LabelConfigFiles: strings.Join(p.ComposeFiles, ","),
			api.LabelOneoff:      "False",
		}
		if len(o.EnvFiles) > 0 {
			s.CustomLabels[api.LabelEnvFiles] = strings.Join(o.EnvFiles, ",")
		}
		p.Services[name] = s
	}
	p, err = p.WithSelectedServices(o.Services)
	if err != nil {
		return nil, err
	}
	p = p.WithoutUnnecessaryResources()
	p, err = p.WithServicesEnvironmentResolved(true)
	if err != nil {
		return nil, err
	}
	if err := p.CheckContainerNameUnicity(); err != nil {
		return nil, err
	}
	return p, nil
}
