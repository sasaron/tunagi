package dns

import (
	"net"
	"strconv"
	"strings"
)

func PublicHost(project string, port int) string {
	host := Label(project) + ".localhost"
	if port != 0 && port != 80 {
		host += ":" + strconv.Itoa(port)
	}
	return host
}

func ServiceURL(service, project string, port int) string {
	return "http://" + Label(service) + "." + PublicHost(project, port)
}

func ParseServiceHost(host string) (service, project string, ok bool) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	rest, found := strings.CutSuffix(strings.ToLower(host), ".localhost")
	if !found {
		return "", "", false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}
