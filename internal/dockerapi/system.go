package dockerapi

import (
	"io"
	"net/http"
)

// systemRoutes follow moby's router/system.
func (s *server) systemRoutes() []route {
	return []route{
		{"GET /_ping", s.ping},
		{"HEAD /_ping", s.ping},
		{"GET /version", s.version},
		{"GET /info", s.info},
	}
}

func (s *server) ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Api-Version", apiVersion)
	_, _ = io.WriteString(w, "OK")
}

func (s *server) version(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ApiVersion": apiVersion, "MinAPIVersion": "1.24", "Version": "tunagi", "Os": "linux", "Arch": "arm64"})
}

func (s *server) info(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ID": "tunagi", "OSType": "linux", "Architecture": "aarch64", "Name": "tunagi"})
}
