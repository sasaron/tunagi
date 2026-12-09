package compose

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/internal/dockerapi"
	"github.com/sasaron/tunagi/internal/hash"
	"github.com/sasaron/tunagi/internal/naming"
	"github.com/sasaron/tunagi/internal/units"
	"github.com/sasaron/tunagi/internal/volume"
	"github.com/sasaron/tunagi/pkg/api"
)

type runOptions struct {
	number  int
	oneshot bool
	oneoff  string
	remove  bool
}

func run(p *types.Project, s api.Settings, svc types.ServiceConfig, o runOptions, domains map[string]string) (Container, error) {
	name := containerName(p, svc, o)
	ports := publishedPorts(svc, s)
	networks, aliases, err := networkArgs(p, svc, o, domains)
	if err != nil {
		return Container{}, err
	}
	mounts, err := mountArgs(p, s, svc, o.number)
	if err != nil {
		return Container{}, err
	}
	proxyTarget, loopbackPort := proxyPlan(svc, ports, o)
	entry, args := entrypoint(svc)
	cmd := slices.Concat(
		networks,
		dnsArgs(svc, searchDomains(p, svc, domains)),
		envArgs(svc),
		portArgs(ports),
		mounts,
		identityArgs(svc),
		resourceArgs(svc, s),
		securityArgs(svc),
		terminalArgs(svc),
		dockerSocketArgs(svc, name),
		entry,
		Command{image(p, svc)},
		args,
	)
	labels := containerLabels(svc, o.number, proxyTarget)
	sum := configHash(p, s, svc, name, o.oneshot, labels, cmd)
	labels[api.LabelConfigHash] = sum
	return Container{
		Service:      svc.Name,
		Image:        image(p, svc),
		Name:         name,
		Oneshot:      o.oneshot,
		Hash:         sum,
		LoopbackPort: loopbackPort,
		Aliases:      aliases,
		Run:          runCommand(name, o, labels, cmd),
	}, nil
}

func containerName(p *types.Project, svc types.ServiceConfig, o runOptions) string {
	switch {
	case o.oneoff != "":
		return o.oneoff
	case svc.ContainerName != "":
		return svc.ContainerName
	}
	return naming.Container(p.Name, svc.Name, o.number)
}

// noNetwork is compose's network_mode for a container with only the loopback interface.
// Apple container's --network takes the same word.
const noNetwork = "none"

func offline(svc types.ServiceConfig) bool {
	return svc.NetworkMode == noNetwork
}

// publishedPorts leaves out the ports of an offline service: Apple container accepts
// -p with --network none, but nothing listens on the Mac.
func publishedPorts(svc types.ServiceConfig, s api.Settings) []types.ServicePortConfig {
	if s.NoPublish || offline(svc) {
		return nil
	}
	return svc.Ports
}

func containerNames(svc types.ServiceConfig, network string, o runOptions) []string {
	if o.oneoff != "" {
		return nil
	}
	return dns.ServiceNames(svc, network, o.number)
}

func networkArgs(p *types.Project, svc types.ServiceConfig, o runOptions, domains map[string]string) (Command, map[string][]string, error) {
	if offline(svc) {
		return Command{"--network", noNetwork}, nil, nil
	}
	var cmd Command
	byNetwork := map[string][]string{}
	for _, key := range networkOrder(p, svc) {
		name := networkName(p.Networks[key])
		var spec strings.Builder
		spec.WriteString(name)
		for _, a := range containerNames(svc, key, o) {
			fqdn := dns.FQDN(a, domains[key])
			if slices.Contains(byNetwork[name], fqdn) {
				continue
			}
			byNetwork[name] = append(byNetwork[name], fqdn)
			spec.WriteString(",alias=" + fqdn)
		}
		if n := len(byNetwork[name]); n > dns.MaxAliasesPerNetwork {
			return nil, nil, fmt.Errorf("service %s has %d names on network %s; Apple container allows %d per network", svc.Name, n, key, dns.MaxAliasesPerNetwork)
		}
		cmd = append(cmd, "--network", spec.String())
	}
	return cmd, byNetwork, nil
}

func searchDomains(p *types.Project, svc types.ServiceConfig, domains map[string]string) []string {
	var out []string
	for _, key := range networkOrder(p, svc) {
		out = append(out, domains[key])
	}
	return out
}

func dnsArgs(svc types.ServiceConfig, search []string) Command {
	var cmd Command
	for _, d := range append(search, svc.DNSSearch...) {
		cmd = append(cmd, "--dns-search", d)
	}
	for _, d := range svc.DNS {
		cmd = append(cmd, "--dns", d)
	}
	for _, o := range svc.DNSOpts {
		cmd = append(cmd, "--dns-option", o)
	}
	return cmd
}

func envArgs(svc types.ServiceConfig) Command {
	var cmd Command
	for _, k := range slices.Sorted(maps.Keys(svc.Environment)) {
		if k == "DOCKER_HOST" && replacesDockerHost(svc) {
			continue
		}
		if v := svc.Environment[k]; v != nil {
			cmd = append(cmd, "-e", k+"="+*v)
		}
	}
	return cmd
}

func portArgs(ports []types.ServicePortConfig) Command {
	var cmd Command
	for _, port := range ports {
		spec := port.Published + ":" + strconv.FormatUint(uint64(port.Target), 10)
		if port.HostIP != "" {
			spec = port.HostIP + ":" + spec
		}
		if port.Protocol != "" && port.Protocol != "tcp" {
			spec += "/" + port.Protocol
		}
		cmd = append(cmd, "-p", spec)
	}
	return cmd
}

func mountArgs(p *types.Project, s api.Settings, svc types.ServiceConfig, number int) (Command, error) {
	var cmd Command
	shared := volume.Shared(p)
	for _, v := range svc.Volumes {
		if isDockerSocket(v) {
			continue
		}
		arg, err := volume.MountArgs(p, s.DataDir, svc.Name+"-"+strconv.Itoa(number), shared, v)
		if err != nil {
			return nil, err
		}
		cmd = append(cmd, arg...)
	}
	cmd = append(cmd, objectMounts(p, s.DataDir, svc)...)
	for _, t := range svc.Tmpfs {
		cmd = append(cmd, "--tmpfs", t)
	}
	return cmd, nil
}

func identityArgs(svc types.ServiceConfig) Command {
	var cmd Command
	if svc.WorkingDir != "" {
		cmd = append(cmd, "-w", svc.WorkingDir)
	}
	if svc.User != "" {
		cmd = append(cmd, "-u", svc.User)
	}
	return cmd
}

func resourceArgs(svc types.ServiceConfig, s api.Settings) Command {
	var cmd Command
	if cpus := cpus(svc); cpus > 0 {
		cmd = append(cmd, "-c", strconv.Itoa(cpus))
	} else if s.CPUs > 0 {
		cmd = append(cmd, "-c", strconv.Itoa(s.CPUs))
	}
	if mem := memory(svc); mem > 0 {
		cmd = append(cmd, "-m", units.MiB(mem))
	} else if s.Memory != "" {
		cmd = append(cmd, "-m", s.Memory)
	}
	return cmd
}

func securityArgs(svc types.ServiceConfig) Command {
	var cmd Command
	if svc.Init != nil && *svc.Init {
		cmd = append(cmd, "--init")
	}
	if svc.ReadOnly {
		cmd = append(cmd, "--read-only")
	}
	for _, c := range svc.CapAdd {
		cmd = append(cmd, "--cap-add", c)
	}
	for _, c := range svc.CapDrop {
		cmd = append(cmd, "--cap-drop", c)
	}
	for _, k := range slices.Sorted(maps.Keys(svc.Ulimits)) {
		cmd = append(cmd, "--ulimit", k+"="+ulimit(svc.Ulimits[k]))
	}
	if svc.ShmSize > 0 {
		cmd = append(cmd, "--shm-size", units.MiB(int64(svc.ShmSize)))
	}
	return cmd
}

func ulimit(u *types.UlimitsConfig) string {
	if u.Single != 0 {
		return strconv.Itoa(u.Single)
	}
	return strconv.Itoa(u.Soft) + ":" + strconv.Itoa(u.Hard)
}

func terminalArgs(svc types.ServiceConfig) Command {
	var cmd Command
	if svc.Platform != "" {
		cmd = append(cmd, "--platform", svc.Platform)
	}
	if svc.Tty {
		cmd = append(cmd, "-t")
	}
	if svc.StdinOpen {
		cmd = append(cmd, "-i")
	}
	return cmd
}

func entrypoint(svc types.ServiceConfig) (flags Command, args []string) {
	args = slices.Clone([]string(svc.Command))
	if len(svc.Entrypoint) == 0 {
		return nil, args
	}
	return Command{"--entrypoint", svc.Entrypoint[0]}, append(slices.Clone([]string(svc.Entrypoint[1:])), args...)
}

func proxyPlan(svc types.ServiceConfig, ports []types.ServicePortConfig, o runOptions) (target, loopbackPort string) {
	port := httpPort(svc)
	if port == "" || o.oneoff != "" || o.number != 1 || offline(svc) {
		return "", ""
	}
	for _, pp := range ports {
		reachable := pp.HostIP == "" || pp.HostIP == "0.0.0.0" || pp.HostIP == "127.0.0.1"
		if strconv.FormatUint(uint64(pp.Target), 10) == port && pp.Published != "" && reachable {
			return "127.0.0.1:" + pp.Published, ""
		}
	}
	return "", port
}

func containerLabels(svc types.ServiceConfig, number int, proxyTarget string) map[string]string {
	labels := map[string]string{api.LabelNumber: strconv.Itoa(number)}
	if proxyTarget != "" {
		labels[api.LabelProxyTarget] = proxyTarget
	}
	maps.Copy(labels, svc.Labels)
	maps.Copy(labels, svc.CustomLabels)
	return labels
}

func configHash(p *types.Project, s api.Settings, svc types.ServiceConfig, name string, oneshot bool, labels map[string]string, cmd Command) string {
	stable := maps.Clone(labels)
	for _, k := range []string{api.LabelConfigFiles, api.LabelWorkingDir, api.LabelEnvFiles} {
		delete(stable, k)
	}
	parts := slices.Concat(Command{name, strconv.FormatBool(oneshot)}, labelArgs(stable), cmd, objectContents(p, s.DataDir, svc))
	return hash.Of(parts...)
}

func runCommand(name string, o runOptions, labels map[string]string, args Command) Command {
	cmd := Command{"container", "run", "--progress", "none"}
	if o.remove {
		cmd = append(cmd, "--rm")
	}
	if !o.oneshot {
		cmd = append(cmd, "-d")
	}
	cmd = append(cmd, "--name", name)
	return slices.Concat(cmd, labelArgs(labels), args)
}

// dockerSocket is where services expect the Docker socket.
const dockerSocket = "/var/run/docker.sock"

func mountsDockerSocket(svc types.ServiceConfig) bool {
	return slices.ContainsFunc(svc.Volumes, isDockerSocket)
}

func isDockerSocket(v types.ServiceVolumeConfig) bool {
	return v.Type == types.VolumeTypeBind && (v.Source == dockerSocket || v.Target == dockerSocket)
}

// dockerSocketArgs replaces a docker.sock mount: virtiofs can't carry a socket, so
// --ssh forwards the project's Docker API socket (SSH_AUTH_SOCK) instead.
// HOSTNAME lets the service find its own container, as Docker sets it.
func dockerSocketArgs(svc types.ServiceConfig, name string) Command {
	if !mountsDockerSocket(svc) {
		return nil
	}
	cmd := Command{"--ssh"}
	if replacesDockerHost(svc) {
		cmd = append(cmd, "-e", "DOCKER_HOST=unix://"+dockerapi.SocketInContainer)
	}
	if _, ok := svc.Environment["HOSTNAME"]; !ok {
		cmd = append(cmd, "-e", "HOSTNAME="+name)
	}
	return cmd
}

// replacesDockerHost: a unix DOCKER_HOST pointed at the dropped mount, and no unix
// socket crosses into the container, so tunagi's socket takes its place.
func replacesDockerHost(svc types.ServiceConfig) bool {
	if !mountsDockerSocket(svc) {
		return false
	}
	v := svc.Environment["DOCKER_HOST"]
	return v == nil || *v == "" || strings.HasPrefix(*v, "unix://")
}

func httpPort(svc types.ServiceConfig) string {
	if ext, ok := svc.Extensions["x-tunagi"].(map[string]any); ok {
		if port, ok := ext["http_port"]; ok {
			return fmt.Sprint(port)
		}
	}
	if len(svc.Ports) > 0 {
		return strconv.FormatUint(uint64(svc.Ports[0].Target), 10)
	}
	if len(svc.Expose) > 0 {
		port, _, _ := strings.Cut(svc.Expose[0], "/")
		return port
	}
	return ""
}

func labelArgs(labels map[string]string) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(labels)) {
		out = append(out, "--label", k+"="+labels[k])
	}
	return out
}

func cpus(svc types.ServiceConfig) int {
	n := float64(svc.CPUS)
	if svc.Deploy != nil && svc.Deploy.Resources.Limits != nil && svc.Deploy.Resources.Limits.NanoCPUs > 0 {
		n = float64(svc.Deploy.Resources.Limits.NanoCPUs.Value())
	}
	return int(math.Ceil(n))
}

func memory(svc types.ServiceConfig) int64 {
	if svc.Deploy != nil && svc.Deploy.Resources.Limits != nil && svc.Deploy.Resources.Limits.MemoryBytes > 0 {
		return int64(svc.Deploy.Resources.Limits.MemoryBytes)
	}
	return int64(svc.MemLimit)
}

func convertOneoff(p *types.Project, s api.Settings, service string, existing NetworkLabels, o api.RunOptions) (Container, error) {
	svc, ok := p.Services[service]
	if !ok {
		return Container{}, fmt.Errorf("no such service: %s", service)
	}
	if len(o.Command) > 0 {
		svc.Command = o.Command
	}
	if !o.ServicePort {
		svc.Ports = nil
	}
	svc.StdinOpen, svc.Tty = o.Interactive, o.Interactive
	labels := map[string]string{}
	maps.Copy(labels, svc.CustomLabels)
	labels[api.LabelOneoff] = "True"
	svc.CustomLabels = labels
	return run(p, s, svc, runOptions{number: 1, oneshot: true, oneoff: o.Name, remove: o.Remove}, networkDomains(p, s.Domain, existing))
}
