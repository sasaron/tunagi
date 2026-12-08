package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/pkg/api"
)

func TestServeForwardsKeepingHost(t *testing.T) {
	var gotHost string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		_, _ = io.WriteString(w, "hello")
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)

	s := &Server{List: func(context.Context) ([]container.Container, error) {
		return []container.Container{
			{ID: "shop-web-1", State: "running", Labels: map[string]string{
				api.LabelProject: "shop", api.LabelService: "web", api.LabelNumber: "1", api.LabelProxyTarget: u.Host,
			}},
		}, nil
	}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://web.shop.localhost:8080/", http.NoBody)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "hello" || gotHost != "web.shop.localhost:8080" {
		t.Fatalf("code %d body %q host %q", rec.Code, rec.Body.String(), gotHost)
	}

	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://api.shop.localhost:8080/", http.NoBody))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown service: code %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://evil.example.com/", http.NoBody))
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("foreign host: code %d", rec.Code)
	}
}
