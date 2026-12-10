package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"
)

func serve(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	cacheDir(t)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := newClient(&rest.Config{Host: srv.URL, Timeout: 5 * time.Second}, "test")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func legacyDiscovery(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api":
		writeJSON(w, map[string]any{"kind": "APIVersions", "versions": []string{"v1"}})
	case "/apis":
		writeJSON(w, map[string]any{"kind": "APIGroupList", "apiVersion": "v1", "groups": []any{
			map[string]any{
				"name": "good.io", "versions": []any{map[string]string{"groupVersion": "good.io/v1", "version": "v1"}},
				"preferredVersion": map[string]string{"groupVersion": "good.io/v1", "version": "v1"},
			},
			map[string]any{
				"name": "down.io", "versions": []any{map[string]string{"groupVersion": "down.io/v1", "version": "v1"}},
				"preferredVersion": map[string]string{"groupVersion": "down.io/v1", "version": "v1"},
			},
		}})
	case "/api/v1":
		writeJSON(w, map[string]any{"kind": "APIResourceList", "groupVersion": "v1", "resources": []any{
			map[string]any{"name": "pods", "singularName": "pod", "namespaced": true, "kind": "Pod", "shortNames": []string{"po"}},
			map[string]any{"name": "pods/log", "namespaced": true, "kind": "Pod"},
		}})
	case "/apis/good.io/v1":
		writeJSON(w, map[string]any{"kind": "APIResourceList", "groupVersion": "good.io/v1", "resources": []any{
			map[string]any{"name": "widgets", "singularName": "widget", "namespaced": false, "kind": "Widget"},
		}})
	case "/apis/down.io/v1":
		http.Error(w, "the server is currently unable to handle the request", http.StatusServiceUnavailable)
	default:
		http.NotFound(w, r)
	}
}

func TestDiscoverPartialFailure(t *testing.T) {
	c := serve(t, legacyDiscovery)

	d, failures, err := c.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 1 || failures[0].GroupVersion != "down.io/v1" || failures[0].Reason == "" {
		t.Fatalf("failures = %+v", failures)
	}

	byName := map[string]APIResource{}
	for _, r := range d.Resources {
		byName[r.Name] = r
	}
	pod := byName["pods"]
	if pod.Group != "" || pod.Version != "v1" || pod.Kind != "Pod" || !pod.Namespaced || pod.SingularName != "pod" ||
		len(pod.ShortNames) != 1 || pod.ShortNames[0] != "po" {
		t.Errorf("pods = %+v", pod)
	}
	if w := byName["widgets"]; w.Group != "good.io" || w.Version != "v1" || w.Namespaced {
		t.Errorf("widgets = %+v", w)
	}
	if _, ok := byName["pods/log"]; !ok {
		t.Error("subresources are returned as is and filtered by the catalog")
	}

	groups := map[string]APIGroup{}
	for _, g := range d.Groups {
		groups[g.Name] = g
	}
	if g := groups["good.io"]; g.PreferredVersion != "v1" || len(g.Versions) != 1 {
		t.Errorf("good.io = %+v", g)
	}
	if c.Context() != "test" {
		t.Errorf("context = %q", c.Context())
	}
}

func TestDiscoverFailsWhenServerIsUnreachable(t *testing.T) {
	cacheDir(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	host := srv.URL
	srv.Close()
	c, err := newClient(&rest.Config{Host: host, Timeout: 2 * time.Second}, "test")
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = c.Discover(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := Friendly(err).Error()
	if !strings.HasPrefix(msg, "cannot reach the cluster at ") || strings.Contains(msg, "\n") {
		t.Errorf("message = %q", msg)
	}
}

func TestDiscoverHonoursContext(t *testing.T) {
	release := make(chan struct{})
	c := serve(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, _, err := c.Discover(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if got := Friendly(err).Error(); got != "the cluster did not answer in time" {
		t.Errorf("message = %q", got)
	}
}

func TestOpenAPIFetchesPerGroupVersion(t *testing.T) {
	var docRequests atomic.Int32
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openapi/v3":
			writeJSON(w, map[string]any{"paths": map[string]any{
				"api/v1":       map[string]string{"serverRelativeURL": "/openapi/v3/api/v1?hash=abc"},
				"apis/apps/v1": map[string]string{"serverRelativeURL": "/openapi/v3/apis/apps/v1?hash=def"},
			}})
		case "/openapi/v3/api/v1", "/openapi/v3/apis/apps/v1":
			docRequests.Add(1)
			writeJSON(w, map[string]any{"openapi": "3.0.0", "path": r.URL.Path})
		default:
			http.NotFound(w, r)
		}
	})

	for gv, want := range map[string]string{"v1": "/openapi/v3/api/v1", "apps/v1": "/openapi/v3/apis/apps/v1"} {
		data, err := c.OpenAPI(context.Background(), gv)
		if err != nil {
			t.Fatalf("%s: %v", gv, err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s: document = %s", gv, data)
		}
	}
	if n := docRequests.Load(); n != 2 {
		t.Errorf("document requests = %d, want one per group-version", n)
	}
	if _, err := c.OpenAPI(context.Background(), "nope.io/v1"); err == nil {
		t.Error("expected an error for an unknown group-version")
	}
}

// cacheDir points the discovery cache at a scratch directory. Abandoned
// requests may still write to it after a test ends, so removal is best effort.
func cacheDir(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "cluster-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECACHEDIR", dir)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
}

// Abandoned requests of cancelled calls keep running after a test returns and
// would report to stderr, so the redirect is installed once for the package.
func TestMain(m *testing.M) {
	RedirectClientErrors(io.Discard)
	os.Exit(m.Run())
}
