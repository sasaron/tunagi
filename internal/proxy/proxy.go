// Package proxy is the *.localhost proxy.
package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/dns"
	"github.com/sasaron/tunagi/pkg/api"
)

const (
	cacheTTL     = 2 * time.Second
	refreshEvery = time.Second
)

type Server struct {
	List func(context.Context) ([]container.Container, error)

	mu      sync.Mutex
	fetched time.Time
	cached  []container.Container
}

func (s *Server) containers(ctx context.Context, refresh bool) ([]container.Container, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	age := time.Since(s.fetched)
	if age < refreshEvery || !refresh && age < cacheTTL {
		return s.cached, nil
	}
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	s.cached, s.fetched = list, time.Now()
	return list, nil
}

func (s *Server) target(ctx context.Context, service, projectLabel string) (*url.URL, error) {
	for _, refresh := range []bool{false, true} {
		list, err := s.containers(ctx, refresh)
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			l := c.Labels
			if !c.Running() || l[api.LabelNumber] != "1" || l[api.LabelProxyTarget] == "" {
				continue
			}
			if dns.Label(l[api.LabelProject]) == projectLabel && dns.Label(l[api.LabelService]) == service {
				return &url.URL{Scheme: "http", Host: l[api.LabelProxyTarget]}, nil
			}
		}
	}
	return nil, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	service, projectLabel, ok := dns.ParseServiceHost(r.Host)
	if !ok {
		http.Error(w, "tunagi proxy: use http://<service>.<project>.localhost", http.StatusMisdirectedRequest)
		return
	}
	target, err := s.target(r.Context(), service, projectLabel)
	if err != nil {
		http.Error(w, "tunagi proxy: "+err.Error(), http.StatusBadGateway)
		return
	}
	if target == nil {
		http.Error(w, fmt.Sprintf("tunagi proxy: no running service %s with an HTTP port in project %s", service, projectLabel), http.StatusNotFound)
		return
	}
	rp := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
		pr.SetURL(target)
		pr.Out.Host = pr.In.Host
		pr.SetXForwarded()
	}}
	rp.ServeHTTP(w, r)
}

func Listen(ctx context.Context, port int, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second}
	errs := make(chan error, 2)
	for _, host := range []string{"127.0.0.1", "::1"} {
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(host, fmt.Sprint(port)))
		if err != nil {
			return err
		}
		go func() { errs <- srv.Serve(l) }()
	}
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	case err := <-errs:
		return err
	}
}
