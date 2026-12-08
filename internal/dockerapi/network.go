package dockerapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"slices"

	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/pkg/api"
)

// networkRoutes follow moby's router/network.
func (s *server) networkRoutes() []route {
	return []route{
		{"GET /networks/{name}", func(w http.ResponseWriter, r *http.Request) { s.networkInspect(w, r, r.PathValue("name")) }},
		{"POST /networks/{name}/connect", func(w http.ResponseWriter, r *http.Request) { s.networkConnect(w, r, r.PathValue("name")) }},
	}
}

// searchDomain returns the search domain of one of the project's networks, and false
// for any other network.
func (s *server) searchDomain(ctx context.Context, name string) (string, bool) {
	networks, err := s.client.Networks(ctx)
	if err != nil {
		log.Printf("ERR listing networks: %v", err)
		return "", false
	}
	for _, n := range networks {
		if n.Name == name && n.Labels[api.LabelProject] == s.project && n.Labels[api.LabelNetwork] != "" {
			return dns.NetworkDomain(n.Labels[api.LabelNetwork], s.project, s.domain), true
		}
	}
	return "", false
}

func (s *server) ownNetwork(ctx context.Context, name string) bool {
	_, ok := s.searchDomain(ctx, name)
	return ok
}

func (s *server) networkInspect(w http.ResponseWriter, r *http.Request, name string) {
	if !s.ownNetwork(r.Context(), name) {
		writeErr(w, 404, "network "+name+" not found")
		return
	}
	list, err := appleList(r.Context())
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
			if p, err := netip.ParsePrefix(n.IPv4Address); err == nil {
				subnet = p.Masked().String()
			}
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
	var b struct {
		Container string `json:"Container"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	rec := s.find(b.Container)
	if rec == nil {
		writeErr(w, 404, "No such container: "+b.Container)
		return
	}
	if !s.ownNetwork(r.Context(), name) {
		writeErr(w, 403, fmt.Sprintf("network %s does not belong to project %s", name, s.project))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.State != created {
		writeErr(w, 409, "Apple container can attach a network only before the container starts")
		return
	}
	if !slices.Contains(rec.Networks, name) {
		rec.Networks = append(rec.Networks, name)
	}
	w.WriteHeader(http.StatusOK)
}
