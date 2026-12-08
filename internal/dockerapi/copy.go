package dockerapi

import (
	"archive/tar"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// copyRoutes follow moby's router/container/copy.go.
func (s *server) copyRoutes() []route {
	return []route{
		{"HEAD /containers/{id}/archive", func(w http.ResponseWriter, r *http.Request) { s.archiveStat(w, r, r.PathValue("id")) }},
		{"PUT /containers/{id}/archive", func(w http.ResponseWriter, r *http.Request) { s.archivePut(w, r, r.PathValue("id")) }},
	}
}

// archiveStat reports every path as a directory; the image can't be read before start.
func (s *server) archiveStat(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	p := r.URL.Query().Get("path")
	// The fields are in the order of their keys, as encoding/json writes a map.
	stat, err := json.Marshal(struct {
		LinkTarget string `json:"linkTarget"`
		Mode       uint32 `json:"mode"`
		Mtime      string `json:"mtime"`
		Name       string `json:"name"`
		Size       int    `json:"size"`
	}{Mode: 1<<31 | 0o755, Mtime: time.Now().Format(time.RFC3339), Name: path.Base(p), Size: 4096})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(stat))
	w.WriteHeader(http.StatusOK)
}

func (s *server) archivePut(w http.ResponseWriter, r *http.Request, id string) {
	rec := s.find(id)
	if rec == nil {
		writeErr(w, 404, "No such container: "+id)
		return
	}
	s.mu.Lock()
	if rec.State != created {
		s.mu.Unlock()
		writeErr(w, 409, "files can be put into a container only before it starts")
		return
	}
	rec.next++
	num := rec.next
	s.mu.Unlock()
	root := filepath.Join(rec.Staging, fmt.Sprint(num))
	dest := r.URL.Query().Get("path")
	n, err := untar(r.Body, root, dest)
	if err != nil {
		// A broken archive must not be mounted half extracted.
		_ = os.RemoveAll(root)
		writeErr(w, 500, err.Error())
		return
	}
	s.mu.Lock()
	rec.Archives = append(rec.Archives, num)
	s.mu.Unlock()
	log.Printf("ARCHIVE %s: %d entries into %s", strconv.Quote(rec.Name), n, strconv.Quote(dest)) //nolint:gosec // G706: the strings are quoted, and n is a count
	w.WriteHeader(http.StatusOK)
}

// untar extracts r into dest under root. os.Root keeps every entry inside root.
func untar(r io.Reader, root, dest string) (int, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return 0, err
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rt.Close() }()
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
		target := inside(dest, h.Name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := rt.MkdirAll(target, os.FileMode(h.Mode&0o7777)|0o700); err != nil {
				return n, err
			}
		case tar.TypeReg:
			if err := rt.MkdirAll(path.Dir(target), 0o755); err != nil {
				return n, err
			}
			f, err := rt.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode&0o7777))
			if err != nil {
				return n, err
			}
			_, copyErr := io.Copy(f, tr) //nolint:gosec // G110: a tar entry is not compressed; it writes no more than the client sent
			if err := errors.Join(copyErr, f.Close()); err != nil {
				return n, err
			}
		case tar.TypeSymlink, tar.TypeLink:
			// A link could point later entries outside root.
			return n, fmt.Errorf("entry %s is a link, which is not supported", h.Name)
		default:
			log.Printf("ARCHIVE skip %s (type %c)", h.Name, h.Typeflag)
		}
	}
}

// inside joins dest and name as a path relative to the root; ".." stops at the root.
func inside(dest, name string) string {
	p := strings.TrimPrefix(path.Join(path.Clean("/"+dest), path.Clean("/"+name)), "/")
	if p == "" {
		return "."
	}
	return p
}

// mounts mounts the first directory holding files; it hides the image's content there.
func mounts(root string) ([][2]string, error) {
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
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
