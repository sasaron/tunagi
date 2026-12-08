// Package dockerapi serves the Docker Engine API subset that a service mounting
// docker.sock needs to start containers of its own, confined to one project.
package dockerapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sasaron/tunagi/internal/container"
)

const (
	apiVersion  = "1.44"
	labelDocker = "dev.tunagi.docker-api.name"

	// SocketInContainer is where `container run --ssh` puts the forwarded socket.
	SocketInContainer = "/var/host-services/ssh-auth.sock"
)

type server struct {
	project string
	domain  string
	data    string
	client  container.Client

	mux *http.ServeMux

	mu      sync.Mutex
	records map[string]*record // by ID
}

// Config says which project the API serves.
type Config struct {
	Project string
	// Domain is tunagi's parent domain, for the containers' search domains.
	Domain string
	// StagingDir holds archives put into containers before they start.
	StagingDir string
}

// New returns the API handler for one project.
func New(c Config) http.Handler {
	s := &server{
		project: c.Project, domain: c.Domain, data: c.StagingDir,
		client: container.Client{Runner: container.Exec{}}, records: map[string]*record{}, mux: http.NewServeMux(),
	}
	for _, r := range s.routes() {
		s.mux.HandleFunc(r.pattern, r.handler)
	}
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notImplemented(w, r.Method, r.URL.Path) })
	return s
}

var versionPrefix = regexp.MustCompile(`^/v\d+\.\d+`)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w, status: 200}
	path := r.URL.Path
	r.URL.Path = versionPrefix.ReplaceAllString(path, "")
	s.mux.ServeHTTP(sw, r)
	log.Printf("REQ %s -> %d (%s)", strconv.Quote(r.Method+" "+path+"?"+r.URL.RawQuery), sw.status, time.Since(start).Round(time.Millisecond))
}

// route is one endpoint, as in moby's daemon/server/router packages.
type route struct {
	pattern string // net/http pattern: "METHOD /path"
	handler http.HandlerFunc
}

func (s *server) routes() []route {
	return slices.Concat(s.systemRoutes(), s.imageRoutes(), s.containerRoutes(), s.copyRoutes(), s.networkRoutes())
}

func notImplemented(w http.ResponseWriter, m, p string) {
	log.Printf("UNIMPLEMENTED %s %s", strconv.Quote(m), strconv.Quote(p))
	writeErr(w, 501, fmt.Sprintf("tunagi: %s %s is not implemented", m, p))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("ERR writing the response: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	log.Printf("ERR %d %s", code, strconv.Quote(msg))
	writeJSON(w, code, map[string]string{"message": msg})
}

func ctr(ctx context.Context, args ...string) ([]byte, error) {
	start := time.Now()
	cmd := exec.CommandContext(ctx, "container", args...) //nolint:gosec // G204: running the container CLI is what this package does; the arguments go as argv, not through a shell
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	log.Printf("CLI container %s (%s) err=%v", strconv.Quote(strings.Join(redact(args), " ")), time.Since(start).Round(time.Millisecond), err)
	if err != nil {
		return out, fmt.Errorf("container %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Serving reports whether an API answers on socket. It asks even when ctx is canceled,
// because callers remove the socket when the answer is no.
func Serving(ctx context.Context, socket string) bool {
	c, err := (&net.Dialer{Timeout: time.Second}).DialContext(context.WithoutCancel(ctx), "unix", socket)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// redact hides environment values, which often hold credentials, from the log.
func redact(args []string) []string {
	out := slices.Clone(args)
	for i := 1; i < len(out); i++ {
		if out[i-1] == "-e" {
			if k, _, ok := strings.Cut(out[i], "="); ok {
				out[i] = k + "=…"
			}
		}
	}
	return out
}
