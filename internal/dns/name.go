// Package dns covers name resolution: DNS labels and domains, the names each container
// answers to, duplicate checks, *.localhost names, and registering the parent domain.
package dns

import (
	"strings"

	"github.com/sasaron/tunagi/internal/naming"
)

func Label(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return naming.Fit(strings.Trim(b.String(), "-_"), s)
}

func Name(name string) string {
	parts := strings.Split(strings.TrimSuffix(name, "."), ".")
	for i, part := range parts {
		parts[i] = Label(part)
	}
	return strings.Join(parts, ".")
}

func NetworkDomain(network, project, parent string) string {
	return Label(network) + "." + Label(project) + "." + parent
}

func ProjectDomain(project, parent string) string {
	return Label(project) + "." + parent
}

func HostDomain(name, parent string) string {
	return Label(name) + "." + parent
}

func FQDN(name, domain string) string {
	return Name(name) + "." + domain
}
