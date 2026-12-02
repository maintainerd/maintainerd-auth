package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/docs"
	"gopkg.in/yaml.v3"
)

// Every path in docs/openapi.yaml must be a registered route on the plane its
// `servers` entry names: the top-level server (control plane, 8080) unless the
// path overrides it with the public plane (8081).
func TestOpenAPISpecPathsAreRegisteredRoutes(t *testing.T) {
	type server struct {
		URL string `yaml:"url"`
	}
	var spec struct {
		Servers []server                  `yaml:"servers"`
		Paths   map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(docs.OpenAPISpec, &spec); err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	if len(spec.Servers) == 0 {
		t.Fatal("spec has no top-level servers")
	}

	application := &Application{}
	handlers := initHandlers(application)
	routers := map[string]*chi.Mux{
		":8080": buildInternalRouter(handlers, application).(*chi.Mux),
		":8081": buildPublicRouter(handlers, application).(*chi.Mux),
	}
	// "http://localhost:8081/api/v1" → router for :8081, prefix "/api/v1".
	resolve := func(url string) (*chi.Mux, string) {
		for port, mux := range routers {
			if i := strings.Index(url, port); i >= 0 {
				return mux, url[i+len(port):]
			}
		}
		t.Fatalf("server %q names no known plane", url)
		return nil, ""
	}

	methods := map[string]string{"get": http.MethodGet, "post": http.MethodPost, "put": http.MethodPut, "patch": http.MethodPatch, "delete": http.MethodDelete}
	for path, item := range spec.Paths {
		url := spec.Servers[0].URL
		if raw, ok := item["servers"].([]any); ok && len(raw) > 0 {
			url, _ = raw[0].(map[string]any)["url"].(string)
		}
		mux, prefix := resolve(url)
		for key, method := range methods {
			if _, ok := item[key]; !ok {
				continue
			}
			if !mux.Match(chi.NewRouteContext(), method, prefix+path) {
				t.Errorf("%s %s%s (server %s) is not a registered route", method, prefix, path, url)
			}
		}
	}
}

// The spec documents the control plane, so it is not served on the public port.
func TestPublicRouterDoesNotServeOpenAPISpec(t *testing.T) {
	application := &Application{}
	handlers := initHandlers(application)
	public := buildPublicRouter(handlers, application).(*chi.Mux)
	if public.Match(chi.NewRouteContext(), http.MethodGet, "/openapi.json") {
		t.Error("public router serves /openapi.json")
	}
	for name, mux := range map[string]*chi.Mux{
		"internal":   buildInternalRouter(handlers, application).(*chi.Mux),
		"management": buildManagementRouter(application).(*chi.Mux),
	} {
		if !mux.Match(chi.NewRouteContext(), http.MethodGet, "/openapi.json") {
			t.Errorf("%s router does not serve /openapi.json", name)
		}
	}
}
