package validator

import (
	"maps"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
)

func (c *checker) service(where string, s types.ServiceConfig) {
	c.networkMode(where, s.NetworkMode)
	c.serviceNetworks(where, s)
	c.serviceVolumes(where, s)
	c.servicePorts(where, s)
	c.ignoredSettings(where, s)
}

func (c *checker) networkMode(where, mode string) {
	switch {
	case mode == "", mode == "bridge", mode == "default", mode == "none":
	case mode == "host":
		c.add(Error, where, "network_mode %q is not possible: each container runs in its own VM", mode)
	case strings.HasPrefix(mode, "service:"), strings.HasPrefix(mode, "container:"):
		c.add(Error, where, "network_mode %q is not possible: containers can't share a network stack", mode)
	default:
		c.add(Error, where, "network_mode %q is not supported", mode)
	}
}

func (c *checker) serviceNetworks(where string, s types.ServiceConfig) {
	for _, name := range slices.Sorted(maps.Keys(s.Networks)) {
		n := s.Networks[name]
		if n == nil {
			continue
		}
		if n.Ipv4Address != "" || n.Ipv6Address != "" || len(n.LinkLocalIPs) > 0 {
			c.add(Error, where, "networks.%s: fixed addresses are not supported; Apple container assigns addresses itself", name)
		}
		if n.MacAddress != "" {
			c.add(Warning, where, "networks.%s.mac_address is ignored", name)
		}
	}
}

func (c *checker) serviceVolumes(where string, s types.ServiceConfig) {
	for _, v := range s.Volumes {
		switch v.Type {
		case types.VolumeTypeBind, types.VolumeTypeVolume, types.VolumeTypeTmpfs:
		default:
			c.add(Error, where, "volume %s: type %q is not supported", v.Target, v.Type)
		}
		if v.Volume != nil && v.Volume.Subpath != "" {
			c.add(Error, where, "volume %s: subpath is not supported", v.Target)
		}
	}
}

func (c *checker) servicePorts(where string, s types.ServiceConfig) {
	if s.NetworkMode == "none" && len(s.Ports) > 0 {
		c.add(Warning, where, "ports are not published with network_mode none; the container has only the loopback interface")
	}
	for _, p := range s.Ports {
		if p.Published == "" {
			c.add(Error, where, "port %d: a host port is required; Apple container can't pick one", p.Target)
		} else if strings.Contains(p.Published, "-") {
			c.add(Error, where, "port %d: host port ranges are not supported", p.Target)
		}
	}
}

func (c *checker) ignoredSettings(where string, s types.ServiceConfig) {
	if s.Restart != "" && s.Restart != types.RestartPolicyNo {
		c.add(Warning, where, "restart: %s is ignored; containers are not restarted", s.Restart)
	}
	if s.Deploy != nil && s.Deploy.RestartPolicy != nil {
		c.add(Warning, where, "deploy.restart_policy is ignored; containers are not restarted")
	}
	switch {
	case s.Hostname == "":
	case s.NetworkMode == "none":
		c.add(Warning, where, "hostname is ignored; the hostname inside the container does not change")
	default:
		c.add(Warning, where, "hostname is only added as a DNS alias; the hostname inside the container does not change")
	}
	unsupported := map[string]bool{
		"pid":           s.Pid != "",
		"ipc":           s.Ipc != "",
		"devices":       len(s.Devices) > 0,
		"privileged":    s.Privileged,
		"userns_mode":   s.UserNSMode != "",
		"cgroup":        s.Cgroup != "",
		"cgroup_parent": s.CgroupParent != "",
		"runtime":       s.Runtime != "",
		"isolation":     s.Isolation != "",
		"sysctls":       len(s.Sysctls) > 0,
		"security_opt":  len(s.SecurityOpt) > 0,
	}
	for _, key := range slices.Sorted(maps.Keys(unsupported)) {
		if unsupported[key] {
			c.add(Warning, where, "%s is not supported and is ignored", key)
		}
	}
}

func (c *checker) healthyDependencies(p *types.Project, name string) {
	deps := p.Services[name].DependsOn
	for _, dep := range slices.Sorted(maps.Keys(deps)) {
		d, ok := p.Services[dep]
		if !ok || deps[dep].Condition != types.ServiceConditionHealthy {
			continue
		}
		if d.HealthCheck == nil || d.HealthCheck.Disable || len(d.HealthCheck.Test) == 0 || d.HealthCheck.Test[0] == "NONE" {
			c.add(Error, "service "+name, "depends on %s being healthy, but %s has no healthcheck in the compose file (a HEALTHCHECK in the image is not read)", dep, dep)
		}
	}
}

func onlyInternal(p *types.Project, s types.ServiceConfig) bool {
	if len(s.Networks) == 0 {
		return false
	}
	for key := range s.Networks {
		if !p.Networks[key].Internal {
			return false
		}
	}
	return true
}
