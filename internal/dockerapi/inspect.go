package dockerapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/sasaron/tunagi/pkg/api"
)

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

// visible: the project's compose containers and the ones this API created.
func (s *server) visible(c appleContainer) bool {
	l := c.Configuration.Labels
	return l[api.LabelProject] == s.project || l[api.LabelDockerAPIProject] == s.project
}

func (s *server) inspectDoc(rec *record, ac *appleContainer) map[string]any {
	networks := map[string]any{}
	state := "created"
	if rec != nil {
		state = rec.State.String()
	}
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

func (s *server) containerInspect(w http.ResponseWriter, r *http.Request, id string) {
	ctx := r.Context()
	if found := s.find(id); found != nil {
		rec := s.snapshot(found)
		var ac *appleContainer
		if rec.State == running || rec.State == stopped {
			var err error
			if ac, err = s.lookupApple(ctx, rec.AppleID); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
		writeJSON(w, 200, s.inspectDoc(&rec, ac))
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
