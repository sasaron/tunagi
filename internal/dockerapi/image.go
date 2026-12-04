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
