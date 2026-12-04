// Command dockerapi is a study prototype, not part of tunagi: a Docker Engine API
// subset on a unix socket that LocalStack 4.4.0's Lambda (docker-py 7.1.0) needs,
// translated to the container CLI. It logs every request; unknown routes get 501.
// See docs/docker-api-study.md.
package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sasaron/tunagi/internal/dns"
)

const (
	apiVersion  = "1.44"
	labelOwner  = "dev.tunagi.docker-api.project"
	labelDocker = "dev.tunagi.docker-api.name"
)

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

type server struct {
	project   string
	domain    string
	data      string
	ignoreDNS bool

	mu      sync.Mutex
	records map[string]*record // by ID
}

func main() {
	socket := flag.String("socket", "", "unix socket to listen on")
	project := flag.String("project", "", "compose project the API is confined to")
	domain := flag.String("domain", "tunagi.internal", "tunagi parent domain")
	data := flag.String("data", "", "directory for staged archives")
	ignoreDNS := flag.Bool("ignore-dns", false, "ignore HostConfig.Dns from the client")
	flag.Parse()
	if *socket == "" || *project == "" || *data == "" {
		log.Fatal("-socket, -project and -data are required")
	}
	log.SetFlags(log.Ltime | log.Lmicroseconds)
	_ = os.Remove(*socket)
	l, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.Chmod(*socket, 0o600); err != nil {
		log.Fatal(err)
	}
	s := &server{project: *project, domain: *domain, data: *data, ignoreDNS: *ignoreDNS, records: map[string]*record{}}
	log.Printf("listening on %s for project %s", *socket, *project)
	log.Fatal(http.Serve(l, s))
}

var versionPrefix = regexp.MustCompile(`^/v[0-9]+\.[0-9]+`)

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
	p := versionPrefix.ReplaceAllString(r.URL.Path, "")
	s.route(sw, r, p)
	log.Printf("REQ %s %s?%s -> %d (%s)", r.Method, r.URL.Path, r.URL.RawQuery, sw.status, time.Since(start).Round(time.Millisecond))
}

func (s *server) route(w http.ResponseWriter, r *http.Request, p string) {
	m := r.Method
	switch {
	case p == "/_ping" && (m == "GET" || m == "HEAD"):
		w.Header().Set("API-Version", apiVersion)
		io.WriteString(w, "OK")
	case p == "/version" && m == "GET":
		writeJSON(w, 200, map[string]any{"ApiVersion": apiVersion, "MinAPIVersion": "1.24", "Version": "tunagi-study", "Os": "linux", "Arch": "arm64"})
	case p == "/info" && m == "GET":
		writeJSON(w, 200, map[string]any{"ID": "tunagi-study", "OSType": "linux", "Architecture": "aarch64", "Name": "tunagi"})
	case p == "/images/create" && m == "POST":
		s.pull(w, r)
	case strings.HasPrefix(p, "/images/") && strings.HasSuffix(p, "/json") && m == "GET":
		s.imageInspect(w, strings.TrimSuffix(strings.TrimPrefix(p, "/images/"), "/json"))
	case p == "/containers/create" && m == "POST":
		s.create(w, r)
	case p == "/containers/json" && m == "GET":
		s.list(w)
	case strings.HasPrefix(p, "/containers/"):
		rest := strings.TrimPrefix(p, "/containers/")
		id, action, _ := strings.Cut(rest, "/")
		switch {
		case action == "json" && m == "GET":
			s.containerInspect(w, id)
		case action == "archive" && m == "HEAD":
			s.archiveStat(w, r, id)
		case action == "archive" && m == "PUT":
			s.archivePut(w, r, id)
		case action == "start" && m == "POST":
			s.start(w, r, id)
		case action == "stop" && m == "POST":
			s.stop(w, r, id)
		case action == "logs" && m == "GET":
			s.logs(w, r, id)
		case action == "" && m == "DELETE":
			s.remove(w, r, id)
		default:
			notImplemented(w, m, p)
		}
	case strings.HasPrefix(p, "/networks/"):
		rest := strings.TrimPrefix(p, "/networks/")
		name, action, _ := strings.Cut(rest, "/")
		switch {
		case action == "" && m == "GET":
			s.networkInspect(w, name)
		case action == "connect" && m == "POST":
			s.networkConnect(w, r, name)
		default:
			notImplemented(w, m, p)
		}
	default:
		notImplemented(w, m, p)
	}
}

func notImplemented(w http.ResponseWriter, m, p string) {
	log.Printf("UNIMPLEMENTED %s %s", m, p)
	writeErr(w, 501, fmt.Sprintf("tunagi docker-api study: %s %s is not implemented", m, p))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	log.Printf("ERR %d %s", code, msg)
	writeJSON(w, code, map[string]string{"message": msg})
}

func ctr(ctx context.Context, args ...string) ([]byte, error) {
	start := time.Now()
	cmd := exec.CommandContext(ctx, "container", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	log.Printf("CLI container %s (%s) err=%v", strings.Join(args, " "), time.Since(start).Round(time.Millisecond), err)
	if err != nil {
		return out, fmt.Errorf("container %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// ---- images

func (s *server) pull(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ref := q.Get("fromImage")
	if tag := q.Get("tag"); tag != "" {
		ref += ":" + tag
	}
	args := []string{"image", "pull"}
	if pl := q.Get("platform"); pl != "" {
		args = append(args, "--platform", pl)
	}
	if _, err := ctr(r.Context(), append(args, ref)...); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "Pulled " + ref})
}

func (s *server) imageInspect(w http.ResponseWriter, name string) {
	out, err := ctr(context.Background(), "image", "inspect", name)
	if err != nil {
		writeErr(w, 404, "No such image: "+name)
		return
	}
	var raw []struct {
		Index struct {
			Digest string `json:"digest"`
		} `json:"index"`
		Name string `json:"name"`
	}
	_ = json.Unmarshal(out, &raw)
	id := ""
	if len(raw) > 0 {
		id = raw[0].Index.Digest
	}
	writeJSON(w, 200, map[string]any{"Id": id, "RepoTags": []string{name}, "RepoDigests": []string{}, "Os": "linux"})
}

// ---- containers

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
	log.Printf("BODY create %s", body)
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
		writeErr(w, 400, "binds, mounts and published ports are not supported by this study")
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

func (s *server) ownNetwork(name string) bool {
	return strings.HasPrefix(name, s.project+"_")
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

type appleContainer struct {
	Configuration struct {
		ID     string            `json:"id"`
		Labels map[string]string `json:"labels"`
		Image  struct {
			Reference string `json:"reference"`
		} `json:"image"`
	} `json:"configuration"`
	Status struct {
		State    string `json:"state"`
		Networks []struct {
			Network     string `json:"network"`
			IPv4Address string `json:"ipv4Address"`
			IPv4Gateway string `json:"ipv4Gateway"`
		} `json:"networks"`
	} `json:"status"`
}

func appleList(ctx context.Context) ([]appleContainer, error) {
	out, err := ctr(ctx, "list", "--all", "--format", "json")
	if err != nil {
		return nil, err
	}
	var list []appleContainer
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// visible reports whether a container in Apple container may be seen through the API:
// the project's compose containers (read-only) and containers this API created.
func (s *server) visible(c appleContainer) bool {
	l := c.Configuration.Labels
	return l["com.docker.compose.project"] == s.project || l[labelOwner] == s.project
}

func (s *server) inspectDoc(rec *record, ac *appleContainer) map[string]any {
	networks := map[string]any{}
	state := "created"
	if ac != nil {
		state = ac.Status.State
		for _, n := range ac.Status.Networks {
			ip, prefix, _ := strings.Cut(n.IPv4Address, "/")
			_ = prefix
			networks[n.Network] = map[string]any{"IPAddress": ip, "Gateway": n.IPv4Gateway, "NetworkID": n.Network}
		}
	}
	if rec == nil {
		return map[string]any{
			"Id":              ac.Configuration.ID,
			"Name":            "/" + ac.Configuration.ID,
			"Image":           ac.Configuration.Image.Reference,
			"State":           map[string]any{"Status": state, "Running": state == "running"},
			"Config":          map[string]any{"Tty": false, "Labels": ac.Configuration.Labels, "Image": ac.Configuration.Image.Reference},
			"HostConfig":      map[string]any{},
			"Mounts":          []any{},
			"NetworkSettings": map[string]any{"Networks": networks},
		}
	}
	if ac == nil {
		for _, n := range rec.Networks {
			networks[n] = map[string]any{"IPAddress": "", "NetworkID": n}
		}
	}
	return map[string]any{
		"Id":              rec.ID,
		"Name":            "/" + rec.Name,
		"Image":           rec.Image,
		"Created":         rec.Created.Format(time.RFC3339Nano),
		"State":           map[string]any{"Status": state, "Running": state == "running"},
		"Config":          map[string]any{"Tty": false, "Labels": rec.Labels, "Image": rec.Image, "Env": rec.Env},
		"HostConfig":      map[string]any{"NetworkMode": rec.Networks[0], "Dns": rec.DNS},
		"Mounts":          []any{},
		"NetworkSettings": map[string]any{"Networks": networks},
	}
}

func (s *server) lookupApple(ctx context.Context, appleID string) (*appleContainer, error) {
	list, err := appleList(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Configuration.ID == appleID {
			return &list[i], nil
		}
	}
	return nil, nil
}

func (s *server) containerInspect(w http.ResponseWriter, id string) {
	ctx := context.Background()
	if rec := s.find(id); rec != nil {
		var ac *appleContainer
		if rec.Started {
			var err error
			if ac, err = s.lookupApple(ctx, rec.AppleID); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
		writeJSON(w, 200, s.inspectDoc(rec, ac))
		return
	}
	ac, err := s.lookupApple(ctx, id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if ac == nil || !s.visible(*ac) {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	writeJSON(w, 200, s.inspectDoc(nil, ac))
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

// The study answers every path as an existing directory: before start it can't look
// into the image. LocalStack then sends a tar of "." to be put at that directory.
func (s *server) archiveStat(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	p := r.URL.Query().Get("path")
	stat, _ := json.Marshal(map[string]any{"name": path.Base(p), "size": 4096, "mode": uint32(1<<31 | 0o755), "mtime": time.Now().Format(time.RFC3339), "linkTarget": ""})
	w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(stat))
	w.WriteHeader(200)
}

func (s *server) archivePut(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	if rec.Started {
		writeErr(w, 409, "this study puts files only before start")
		return
	}
	dest := path.Clean("/" + r.URL.Query().Get("path"))
	s.mu.Lock()
	rec.Archives++
	root := filepath.Join(rec.Staging, fmt.Sprint(rec.Archives))
	s.mu.Unlock()
	n, err := untar(r.Body, filepath.Join(root, filepath.FromSlash(dest)))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	log.Printf("ARCHIVE %s: %d entries into %s", rec.Name, n, dest)
	w.WriteHeader(200)
}

func untar(r io.Reader, dir string) (int, error) {
	tr := tar.NewReader(r)
	n := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		n++
		target := filepath.Join(dir, filepath.FromSlash(path.Clean("/"+h.Name)))
		if !strings.HasPrefix(target, filepath.Clean(dir)) {
			return n, fmt.Errorf("entry %s leaves the destination", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(h.Mode)&0o7777|0o700); err != nil {
				return n, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return n, err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0o7777)
			if err != nil {
				return n, err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return n, err
			}
			f.Close()
		case tar.TypeSymlink:
			_ = os.MkdirAll(filepath.Dir(target), 0o755)
			_ = os.Remove(target)
			if err := os.Symlink(h.Linkname, target); err != nil {
				return n, err
			}
		default:
			log.Printf("ARCHIVE skip %s (type %c)", h.Name, h.Typeflag)
		}
	}
}

// mounts turns the staged tree into bind mounts. Starting from /, it descends while a
// directory holds exactly one subdirectory and nothing else; the first directory
// holding files is mounted whole. Files directly under / are mounted one by one.
// A mount hides what the image has at that path: that is the main deviation from
// Docker, where put_archive merges into the image's filesystem.
func mounts(root string) ([][2]string, error) {
	if _, err := os.Stat(root); err != nil {
		return nil, nil
	}
	var out [][2]string
	var walk func(host, guest string) error
	walk = func(host, guest string) error {
		entries, err := os.ReadDir(host)
		if err != nil {
			return err
		}
		if guest != "/" {
			if len(entries) == 1 && entries[0].IsDir() {
				return walk(filepath.Join(host, entries[0].Name()), path.Join(guest, entries[0].Name()))
			}
			if len(entries) > 0 {
				out = append(out, [2]string{host, guest})
			}
			return nil
		}
		for _, e := range entries {
			h, g := filepath.Join(host, e.Name()), path.Join(guest, e.Name())
			if e.IsDir() {
				if err := walk(h, g); err != nil {
					return err
				}
			} else {
				out = append(out, [2]string{h, g})
			}
		}
		return nil
	}
	err := walk(root, "/")
	sort.Slice(out, func(i, j int) bool { return out[i][1] < out[j][1] })
	return out, err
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
		"--label", labelOwner + "=" + s.project, "--label", labelDocker + "=" + rec.Name}
	for k, v := range rec.Labels {
		args = append(args, "--label", k+"="+v)
	}
	for _, n := range rec.Networks {
		args = append(args, "--network", n)
		key := strings.TrimPrefix(n, s.project+"_")
		args = append(args, "--dns-search", dns.NetworkDomain(dns.Label(key), dns.Label(s.project), s.domain))
	}
	if !s.ignoreDNS {
		for _, d := range rec.DNS {
			args = append(args, "--dns", d)
		}
	}
	for _, e := range rec.Env {
		args = append(args, "-e", e)
	}
	if rec.Platform != "" {
		args = append(args, "--platform", rec.Platform)
	}
	// Each archive is staged and mounted on its own, so two archives that share an
	// ancestor (/ and /var/task) don't make one mount of the common ancestor.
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

// logs answers in Docker's multiplexed format (Tty is false): an 8-byte header per frame.
// Apple container keeps one stream, so everything is sent as stdout.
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

// ---- networks

func (s *server) networkInspect(w http.ResponseWriter, name string) {
	if !s.ownNetwork(name) {
		writeErr(w, 404, "network "+name+" not found")
		return
	}
	list, err := appleList(context.Background())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	byApple := map[string]*record{}
	s.mu.Lock()
	for _, rec := range s.records {
		byApple[rec.AppleID] = rec
	}
	s.mu.Unlock()
	containers := map[string]any{}
	gateway, subnet := "", ""
	for _, c := range list {
		if !s.visible(c) {
			continue
		}
		for _, n := range c.Status.Networks {
			if n.Network != name || n.IPv4Address == "" {
				continue
			}
			gateway = n.IPv4Gateway
			subnet = n.IPv4Address
			id, cname := c.Configuration.ID, c.Configuration.ID
			if rec := byApple[c.Configuration.ID]; rec != nil {
				id, cname = rec.ID, rec.Name
			}
			containers[id] = map[string]any{"Name": cname, "IPv4Address": n.IPv4Address}
		}
	}
	writeJSON(w, 200, map[string]any{
		"Name": name, "Id": name, "Driver": "bridge", "Scope": "local",
		"IPAM":       map[string]any{"Config": []any{map[string]any{"Subnet": subnet, "Gateway": gateway}}},
		"Containers": containers,
	})
}

func (s *server) networkConnect(w http.ResponseWriter, r *http.Request, name string) {
	var b struct{ Container string }
	json.NewDecoder(r.Body).Decode(&b)
	rec := s.find(b.Container)
	if rec == nil {
		writeErr(w, 404, "No such container: "+b.Container)
		return
	}
	if !s.ownNetwork(name) {
		writeErr(w, 403, fmt.Sprintf("network %s does not belong to project %s", name, s.project))
		return
	}
	if rec.Started {
		writeErr(w, 409, "Apple container can't attach a network to a running container")
		return
	}
	s.mu.Lock()
	rec.Networks = append(rec.Networks, name)
	s.mu.Unlock()
	w.WriteHeader(200)
}
