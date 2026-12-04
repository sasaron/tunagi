package dockerapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sasaron/tunagi/pkg/api"
)

// containerRoutes follow moby's router/container (container_routes.go and inspect.go).
func (s *server) containerRoutes() []route {
	id := func(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { h(w, r, r.PathValue("id")) }
	}
	return []route{
		{"POST /containers/create", s.create},
		{"GET /containers/json", func(w http.ResponseWriter, r *http.Request) { s.list(w) }},
		{"GET /containers/{id}/json", func(w http.ResponseWriter, r *http.Request) { s.containerInspect(w, r.PathValue("id")) }},
		{"POST /containers/{id}/start", id(s.start)},
		{"POST /containers/{id}/stop", id(s.stop)},
		{"GET /containers/{id}/logs", id(s.logs)},
		{"DELETE /containers/{id}", id(s.remove)},
	}
}

type record struct {
	ID         string
	Name       string // Docker name, as the client gave it
	AppleID    string // container ID in Apple container (63 chars max)
	Image      string
	Entrypoint []string
	Cmd        []string
	Env        []string
	Labels     map[string]string
	Networks   []string
	DNS        []string
	Platform   string
	Staging    string
	Created    time.Time
	Started    bool
	Archives   int // number of archives staged, each under Staging/<n>
}

type createBody struct {
	Image      string
	Entrypoint json.RawMessage
	Cmd        json.RawMessage
	Env        []string
	Labels     map[string]string
	HostConfig struct {
		Dns          []string
		NetworkMode  string
		Binds        []string
		Mounts       []json.RawMessage
		PortBindings map[string]any
	}
	NetworkingConfig struct {
		EndpointsConfig map[string]any
	}
}

func stringsOf(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	return nil
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var b createBody
	if err := json.Unmarshal(body, &b); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if _, err := ctr(r.Context(), "image", "inspect", b.Image); err != nil {
		writeErr(w, 404, "No such image: "+b.Image)
		return
	}
	if len(b.HostConfig.Binds) > 0 || len(b.HostConfig.Mounts) > 0 || len(b.HostConfig.PortBindings) > 0 {
		writeErr(w, 400, "binds, mounts and published ports are not supported")
		return
	}
	net := b.HostConfig.NetworkMode
	if net == "" || net == "default" || net == "bridge" {
		writeErr(w, 400, "the container must join a network of project "+s.project)
		return
	}
	if !s.ownNetwork(net) {
		writeErr(w, 403, fmt.Sprintf("network %s does not belong to project %s", net, s.project))
		return
	}
	idb := make([]byte, 32)
	rand.Read(idb)
	id := hex.EncodeToString(idb)
	name := strings.TrimPrefix(r.URL.Query().Get("name"), "/")
	if name == "" {
		name = id[:12]
	}
	sum := sha256.Sum256([]byte(name))
	rec := &record{
		ID:         id,
		Name:       name,
		AppleID:    fmt.Sprintf("%s-dk-%s", s.project, hex.EncodeToString(sum[:])[:10]),
		Image:      b.Image,
		Entrypoint: stringsOf(b.Entrypoint),
		Cmd:        stringsOf(b.Cmd),
		Env:        b.Env,
		Labels:     b.Labels,
		Networks:   []string{net},
		DNS:        b.HostConfig.Dns,
		Platform:   r.URL.Query().Get("platform"),
		Staging:    filepath.Join(s.data, id),
		Created:    time.Now(),
	}
	s.mu.Lock()
	for _, other := range s.records {
		if other.Name == name {
			s.mu.Unlock()
			writeErr(w, 409, "Conflict. The container name "+name+" is already in use")
			return
		}
	}
	s.records[id] = rec
	s.mu.Unlock()
	writeJSON(w, 201, map[string]any{"Id": id, "Warnings": []string{}})
}

func (s *server) find(idOrName string) *record {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range s.records {
		if rec.ID == idOrName || rec.Name == idOrName || rec.AppleID == idOrName || (len(idOrName) >= 12 && strings.HasPrefix(rec.ID, idOrName)) {
			return rec
		}
	}
	return nil
}

func (s *server) list(w http.ResponseWriter) {
	var out []map[string]any
	s.mu.Lock()
	for _, rec := range s.records {
		out = append(out, map[string]any{"Id": rec.ID, "Names": []string{"/" + rec.Name}, "Image": rec.Image, "Labels": rec.Labels, "State": map[bool]string{true: "running", false: "created"}[rec.Started]})
	}
	s.mu.Unlock()
	writeJSON(w, 200, out)
}

func (s *server) start(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	if rec.Started {
		w.WriteHeader(304)
		return
	}
	args := []string{"run", "-d", "--name", rec.AppleID,
		"--label", api.LabelDockerAPIProject + "=" + s.project, "--label", labelDocker + "=" + rec.Name}
	for k, v := range rec.Labels {
		args = append(args, "--label", k+"="+v)
	}
	for _, n := range rec.Networks {
		args = append(args, "--network", n)
		if d, ok := s.searchDomain(r.Context(), n); ok {
			args = append(args, "--dns-search", d)
		}
	}
	for _, d := range rec.DNS {
		args = append(args, "--dns", d)
	}
	for _, e := range rec.Env {
		args = append(args, "-e", e)
	}
	if rec.Platform != "" {
		args = append(args, "--platform", rec.Platform)
	}
	// One archive at a time, so / and /var/task don't become one mount of /var.
	var ms [][2]string
	for i := 1; i <= rec.Archives; i++ {
		m, err := mounts(filepath.Join(rec.Staging, fmt.Sprint(i)))
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		ms = append(ms, m...)
	}
	for _, m := range ms {
		args = append(args, "-v", m[0]+":"+m[1])
	}
	cmd := rec.Cmd
	if len(rec.Entrypoint) > 0 {
		args = append(args, "--entrypoint", rec.Entrypoint[0])
		cmd = append(append([]string{}, rec.Entrypoint[1:]...), cmd...)
	}
	args = append(args, rec.Image)
	args = append(args, cmd...)
	if _, err := ctr(r.Context(), args...); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.mu.Lock()
	rec.Started = true
	s.mu.Unlock()
	w.WriteHeader(204)
}

func (s *server) stop(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	if !rec.Started {
		w.WriteHeader(304)
		return
	}
	t := r.URL.Query().Get("t")
	if t == "" {
		t = "10"
	}
	if _, err := ctr(r.Context(), "stop", "--time", t, rec.AppleID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(204)
}

func (s *server) remove(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	if rec.Started {
		if _, err := ctr(r.Context(), "delete", "--force", rec.AppleID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	os.RemoveAll(rec.Staging)
	s.mu.Lock()
	delete(s.records, rec.ID)
	s.mu.Unlock()
	w.WriteHeader(204)
}

// logs sends everything as stdout frames: Apple container keeps one stream.
func (s *server) logs(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	var out []byte
	if rec.Started {
		var err error
		if out, err = ctr(r.Context(), "logs", rec.AppleID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
	w.WriteHeader(200)
	if len(out) > 0 {
		hdr := make([]byte, 8)
		hdr[0] = 1
		binary.BigEndian.PutUint32(hdr[4:], uint32(len(out)))
		w.Write(hdr)
		w.Write(out)
	}
}
