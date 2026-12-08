// Package naming makes container and network names.
package naming

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

const maxLabel = 63

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:8]
}

func Fit(name, original string) string {
	if name != "" && len(name) <= maxLabel {
		return name
	}
	suffix := "-" + shortHash(original)
	if len(name) > maxLabel-len(suffix) {
		name = strings.TrimRight(name[:maxLabel-len(suffix)], "-_")
	}
	if name == "" {
		return "x" + suffix
	}
	return name + suffix
}

// Network returns the name of a network. Apple container rejects network names with uppercase
// letters and any ID over 63 characters.
func Network(name string) string {
	return Fit(strings.ToLower(name), name)
}

func Container(project, service string, number int) string {
	name := project + "-" + service + "-" + strconv.Itoa(number)
	return Fit(name, name)
}

func Oneoff(project, service, suffix string) string {
	name := project + "-" + service + "-run-" + suffix
	return Fit(name, name)
}

func DefaultImage(project, service string) string {
	return project + "-" + service
}

func AnonymousVolume(project, service, target string) string {
	sum := sha256.Sum256([]byte(target))
	return project + "_" + service + "_" + hex.EncodeToString(sum[:])[:12]
}
