package dockerapi

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
		{"GET /containers/{id}/json", func(w http.ResponseWriter, r *http.Request) { s.containerInspect(w, r, r.PathValue("id")) }},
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
	State      state
	Archives   []int // archives staged, each under Staging/<n>
	next       int   // number of the next archive
}

type state int

const (
	created state = iota
	starting
	running
	stopped
)

func (st state) String() string {
	return [...]string{"created", "starting", "running", "exited"}[st]
}

// snapshot copies rec under the lock, for reading without it.
func (s *server) snapshot(rec *record) record {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *rec
	c.Networks = slices.Clone(rec.Networks)
	c.Archives = slices.Clone(rec.Archives)
	return c
}

type createBody struct {
	Image      string            `json:"Image"`
	Entrypoint json.RawMessage   `json:"Entrypoint"`
	Cmd        json.RawMessage   `json:"Cmd"`
	Env        []string          `json:"Env"`
	Labels     map[string]string `json:"Labels"`
	HostConfig struct {
		DNS          []string          `json:"Dns"`
		NetworkMode  string            `json:"NetworkMode"`
		Binds        []string          `json:"Binds"`
		Mounts       []json.RawMessage `json:"Mounts"`
		PortBindings map[string]any    `json:"PortBindings"`
	} `json:"HostConfig"`
	NetworkingConfig struct {
		EndpointsConfig map[string]any `json:"EndpointsConfig"`
	} `json:"NetworkingConfig"`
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
	if b.Image == "" || strings.HasPrefix(b.Image, "-") {
		writeErr(w, 400, "invalid image "+b.Image)
		return
	}
	if err := checkCreate(b); err != nil {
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
	if !s.ownNetwork(r.Context(), net) {
		writeErr(w, 403, fmt.Sprintf("network %s does not belong to project %s", net, s.project))
		return
	}
	idb := make([]byte, 32)
	rand.Read(idb)
	id := hex.EncodeToString(idb)
	name := cmp.Or(strings.TrimPrefix(r.URL.Query().Get("name"), "/"), id[:12])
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
		DNS:        b.HostConfig.DNS,
		Platform:   r.URL.Query().Get("platform"),
		Staging:    filepath.Join(s.data, id),
		Created:    time.Now(),
	}
	if other := s.find(name); other != nil && !s.gone(r.Context(), other) {
		writeErr(w, 409, "Conflict. The container name "+name+" is already in use")
		return
	}
	s.mu.Lock()
	s.records[id] = rec
	s.mu.Unlock()
	writeJSON(w, 201, map[string]any{"Id": id, "Warnings": []string{}})
}

// reservedLabels are tunagi's and compose's; a client setting them could leave the
// project or take over another project's proxy routes.
var reservedLabels = []string{"dev.tunagi.", "com.docker.compose."}

func checkCreate(b createBody) error {
	for _, e := range b.Env {
		// Apple container fills in a bare KEY from tunagi's own environment.
		if k, _, ok := strings.Cut(e, "="); !ok || k == "" {
			return fmt.Errorf("environment entry %q needs the form KEY=VALUE", e)
		}
	}
	for k, v := range b.Labels {
		for _, p := range reservedLabels {
			if strings.HasPrefix(k, p) {
				return fmt.Errorf("label %s is reserved", k)
			}
		}
		if k == "" || strings.Contains(k+v, "=") {
			return fmt.Errorf("label %s=%s is not supported", k, v)
		}
	}
	return nil
}

// gone drops a record whose container was removed outside the API, as by tunagi down.
func (s *server) gone(ctx context.Context, rec *record) bool {
	if st := s.snapshot(rec).State; st != running && st != stopped {
		return false
	}
	ac, err := s.lookupApple(ctx, rec.AppleID)
	if err != nil || ac != nil {
		return false
	}
	s.forget(rec)
	return true
}

func (s *server) forget(rec *record) {
	_ = os.RemoveAll(rec.Staging)
	s.mu.Lock()
	delete(s.records, rec.ID)
	s.mu.Unlock()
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
	out := []map[string]any{}
	s.mu.Lock()
	for _, rec := range s.records {
		out = append(out, map[string]any{"Id": rec.ID, "Names": []string{"/" + rec.Name}, "Image": rec.Image, "Labels": rec.Labels, "State": rec.State.String()})
	}
	s.mu.Unlock()
	writeJSON(w, 200, out)
}

func (s *server) start(w http.ResponseWriter, r *http.Request, id string) {
	found := s.find(id)
	if found == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	s.mu.Lock()
	prev := found.State
	if prev == starting || prev == running {
		s.mu.Unlock()
		w.WriteHeader(http.StatusNotModified)
		return
	}
	found.State = starting
	rec := *found
	rec.Networks = slices.Clone(found.Networks)
	rec.Archives = slices.Clone(found.Archives)
	s.mu.Unlock()
	// The CLI must finish even if the client hangs up, or the container is left half made.
	ctx := context.WithoutCancel(r.Context())
	var err error
	if prev == stopped {
		_, err = ctr(ctx, "start", rec.AppleID)
	} else {
		err = s.run(ctx, rec)
	}
	s.mu.Lock()
	if err != nil {
		found.State = prev
	} else {
		found.State = running
	}
	s.mu.Unlock()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) run(ctx context.Context, rec record) error {
	args := []string{"run", "-d", "--name", rec.AppleID}
	for _, k := range slices.Sorted(maps.Keys(rec.Labels)) {
		args = append(args, "--label", k+"="+rec.Labels[k])
	}
	// tunagi's labels go last: the CLI keeps the last value of a key.
	args = append(args, "--label", api.LabelDockerAPIProject+"="+s.project, "--label", labelDocker+"="+rec.Name)
	for _, n := range rec.Networks {
		args = append(args, "--network", n)
		if d, ok := s.searchDomain(ctx, n); ok {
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
	for _, n := range rec.Archives {
		ms, err := mounts(filepath.Join(rec.Staging, fmt.Sprint(n)))
		if err != nil {
			return err
		}
		for _, m := range ms {
			if strings.Contains(m[0]+m[1], ":") {
				return fmt.Errorf("can't mount %s: Apple container takes no colon in a mount path", m[1])
			}
			args = append(args, "-v", m[0]+":"+m[1])
		}
	}
	cmd := rec.Cmd
	if len(rec.Entrypoint) > 0 {
		args = append(args, "--entrypoint", rec.Entrypoint[0])
		cmd = append(append([]string{}, rec.Entrypoint[1:]...), cmd...)
	}
	args = append(args, rec.Image)
	args = append(args, cmd...)
	_, err := ctr(ctx, args...)
	return err
}

func (s *server) stop(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	if s.snapshot(rec).State != running {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	args := []string{"stop"}
	// Docker's t=-1 waits without limit; the CLI has no such value, so its default applies.
	if t := r.URL.Query().Get("t"); t != "" {
		n, err := strconv.Atoi(t)
		if err != nil {
			writeErr(w, 400, "invalid t "+t)
			return
		}
		if n >= 0 {
			args = append(args, "--time", t)
		}
	}
	if _, err := ctr(context.WithoutCancel(r.Context()), append(args, rec.AppleID)...); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.mu.Lock()
	rec.State = stopped
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) remove(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	switch s.snapshot(rec).State {
	case created:
		// Nothing runs yet; only the record goes.
	case starting:
		writeErr(w, 409, "container "+id+" is starting")
		return
	case running, stopped:
		if _, err := ctr(context.WithoutCancel(r.Context()), "delete", "--force", rec.AppleID); err != nil && !s.gone(r.Context(), rec) {
			writeErr(w, 500, err.Error())
			return
		}
	}
	s.forget(rec)
	w.WriteHeader(http.StatusNoContent)
}

// logs sends everything as stdout frames: Apple container keeps one stream.
func (s *server) logs(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	var out []byte
	if st := s.snapshot(rec).State; st == running || st == stopped {
		var err error
		if out, err = ctr(r.Context(), "logs", rec.AppleID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
	w.WriteHeader(http.StatusOK)
	// A frame's length is 32 bits wide, so longer output goes out as several frames.
	for len(out) > 0 {
		n := min(len(out), math.MaxInt32)
		hdr := make([]byte, 8)
		hdr[0] = 1
		binary.BigEndian.PutUint32(hdr[4:], uint32(n))
		_, _ = w.Write(hdr)
		_, _ = w.Write(out[:n])
		out = out[n:]
	}
}
