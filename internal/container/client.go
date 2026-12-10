// Package container calls the container CLI and reads its JSON output.
package container

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/sasaron/tunagi/pkg/api"
)

type Runner interface {
	Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error
	Output(ctx context.Context, args []string) ([]byte, error)
}

type Exec struct{}

type envKey struct{}

// WithEnv adds environment variables to the container CLI that Exec runs under ctx.
func WithEnv(ctx context.Context, env ...string) context.Context {
	prev, _ := ctx.Value(envKey{}).([]string)
	return context.WithValue(ctx, envKey{}, append(slices.Clone(prev), env...))
}

func command(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // G204: Exec runs the command line tunagi builds; that is its purpose
	if env, _ := ctx.Value(envKey{}).([]string); len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd
}

func (Exec) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := command(ctx, args)
	var captured bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, io.MultiWriter(stderr, &captured)
	err := cmd.Run()
	if err != nil && strings.Contains(captured.String(), "not found") {
		return fmt.Errorf("%w: %w", api.ErrNotFound, err)
	}
	return err
}

func (Exec) Output(ctx context.Context, args []string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := command(ctx, args)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

type Port struct {
	HostAddress   string `json:"hostAddress"`
	HostPort      int    `json:"hostPort"`
	ContainerPort int    `json:"containerPort"`
	Proto         string `json:"proto"`
}

type Container struct {
	ID          string
	State       string
	Labels      map[string]string
	Ports       []Port
	ImageDigest string
}

func (c Container) Running() bool { return c.State == "running" }

type Network struct {
	Name   string
	Labels map[string]string
}

type Volume struct {
	Name   string
	Labels map[string]string
}

type Client struct {
	Runner Runner
}

func (c Client) Containers(ctx context.Context) ([]Container, error) {
	var raw []struct {
		ID            string `json:"id"`
		Configuration struct {
			Labels         map[string]string `json:"labels"`
			PublishedPorts []Port            `json:"publishedPorts"`
			Image          struct {
				Descriptor struct {
					Digest string `json:"digest"`
				} `json:"descriptor"`
			} `json:"image"`
		} `json:"configuration"`
		Status struct {
			State string `json:"state"`
		} `json:"status"`
	}
	if err := c.list(ctx, &raw, "container", "list", "--all", "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Container, len(raw))
	for i, r := range raw {
		out[i] = Container{ID: r.ID, State: r.Status.State, Labels: r.Configuration.Labels, Ports: r.Configuration.PublishedPorts, ImageDigest: r.Configuration.Image.Descriptor.Digest}
	}
	return out, nil
}

func (c Client) Networks(ctx context.Context) ([]Network, error) {
	var raw []struct {
		ID            string `json:"id"`
		Configuration struct {
			Labels map[string]string `json:"labels"`
		} `json:"configuration"`
	}
	if err := c.list(ctx, &raw, "container", "network", "list", "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Network, len(raw))
	for i, r := range raw {
		out[i] = Network{Name: r.ID, Labels: r.Configuration.Labels}
	}
	return out, nil
}

func (c Client) Volumes(ctx context.Context) ([]Volume, error) {
	var raw []struct {
		ID            string `json:"id"`
		Configuration struct {
			Labels map[string]string `json:"labels"`
		} `json:"configuration"`
	}
	if err := c.list(ctx, &raw, "container", "volume", "list", "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Volume, len(raw))
	for i, r := range raw {
		out[i] = Volume{Name: r.ID, Labels: r.Configuration.Labels}
	}
	return out, nil
}

const MinimumVersion = "1.6.0"

func (c Client) Version(ctx context.Context) (string, error) {
	var raw []struct {
		AppName string `json:"appName"`
		Version string `json:"version"`
	}
	if err := c.list(ctx, &raw, "container", "system", "version", "--format", "json"); err != nil {
		return "", err
	}
	for _, r := range raw {
		if r.AppName == "container" {
			return r.Version, nil
		}
	}
	return "", errors.New("container system version did not report the CLI version")
}

// InstallRoot returns the install root of the running container system service, where container
// looks for plugins.
func (c Client) InstallRoot(ctx context.Context) (string, error) {
	var raw struct {
		Paths struct {
			InstallRoot string `json:"installRoot"`
		} `json:"paths"`
	}
	if err := c.list(ctx, &raw, "container", "system", "status", "--format", "json"); err != nil {
		return "", err
	}
	if raw.Paths.InstallRoot == "" {
		return "", errors.New("container system status did not report the install root; start the system with `container system start`")
	}
	return raw.Paths.InstallRoot, nil
}

func parseVersion(version string) ([3]int, bool) {
	var v [3]int
	for i, part := range strings.SplitN(version, ".", 3) {
		n, err := strconv.Atoi(strings.TrimFunc(part, func(r rune) bool { return r < '0' || r > '9' }))
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func Supported(version string) bool {
	v, ok := parseVersion(version)
	minimum, _ := parseVersion(MinimumVersion)
	if !ok {
		return false
	}
	for i := range v {
		if v[i] != minimum[i] {
			return v[i] > minimum[i]
		}
	}
	return true
}

func (c Client) DNSDomains(ctx context.Context) ([]string, error) {
	out, err := c.Runner.Output(ctx, []string{"container", "system", "dns", "list", "--quiet"})
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

func (c Client) ImageDigest(ctx context.Context, ref string) (string, error) {
	var raw []struct {
		Configuration struct {
			Descriptor struct {
				Digest string `json:"digest"`
			} `json:"descriptor"`
		} `json:"configuration"`
	}
	if err := c.list(ctx, &raw, "container", "image", "inspect", ref); err != nil {
		return "", err
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("image %s not found", ref)
	}
	return raw[0].Configuration.Descriptor.Digest, nil
}

func (c Client) list(ctx context.Context, v any, args ...string) error {
	out, err := c.Runner.Output(ctx, args)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return nil
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("read output of %s: %w", strings.Join(args, " "), err)
	}
	return nil
}
