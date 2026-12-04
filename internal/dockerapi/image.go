package dockerapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// imageRoutes follow moby's router/image.
func (s *server) imageRoutes() []route {
	return []route{
		{"POST /images/create", s.pull},
		// Image names contain slashes, so the trailing /json is matched in the handler.
		{"GET /images/{rest...}", func(w http.ResponseWriter, r *http.Request) {
			name, ok := strings.CutSuffix(r.PathValue("rest"), "/json")
			if !ok {
				notImplemented(w, r.Method, r.URL.Path)
				return
			}
			s.imageInspect(w, name)
		}},
	}
}

func (s *server) pull(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ref := q.Get("fromImage")
	if tag := q.Get("tag"); strings.HasPrefix(tag, "sha256:") {
		ref += "@" + tag
	} else if tag != "" {
		ref += ":" + tag
	}
	if ref == "" || strings.HasPrefix(ref, "-") {
		writeErr(w, 400, "invalid image "+ref)
		return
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
	if strings.HasPrefix(name, "-") {
		writeErr(w, 404, "No such image: "+name)
		return
	}
	out, err := ctr(context.Background(), "image", "inspect", name)
	if err != nil {
		writeErr(w, 404, "No such image: "+name)
		return
	}
	var raw []struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(out, &raw)
	id := ""
	if len(raw) > 0 && raw[0].ID != "" {
		id = "sha256:" + raw[0].ID
	}
	writeJSON(w, 200, map[string]any{"Id": id, "RepoTags": []string{name}, "RepoDigests": []string{}, "Os": "linux"})
}
