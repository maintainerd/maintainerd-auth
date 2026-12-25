package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/docs"
	"gopkg.in/yaml.v3"
)

var openAPIMethods = map[string]string{"get": http.MethodGet, "post": http.MethodPost, "put": http.MethodPut, "patch": http.MethodPatch, "delete": http.MethodDelete}

type openAPIServer struct {
	URL string `yaml:"url"`
}

// documentedRoutes parses docs/openapi.yaml into "port METHOD /full/route"
// entries. An operation's servers are its own `servers`, else its path's,
// else the top-level server (control plane, 8080). Path parameter names are
// dropped so `{id}` and `{user_uuid}` compare equal.
func documentedRoutes(t *testing.T) map[string]bool {
	t.Helper()
	var spec struct {
		Servers []openAPIServer           `yaml:"servers"`
		Paths   map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(docs.OpenAPISpec, &spec); err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	if len(spec.Servers) == 0 {
		t.Fatal("spec has no top-level servers")
	}
	urls := func(v any, fallback []string) []string {
		raw, ok := v.([]any)
		if !ok || len(raw) == 0 {
			return fallback
		}
		out := make([]string, 0, len(raw))
		for _, s := range raw {
			u, _ := s.(map[string]any)["url"].(string)
			out = append(out, u)
		}
		return out
	}
	out := map[string]bool{}
	for path, item := range spec.Paths {
		pathServers := urls(item["servers"], []string{spec.Servers[0].URL})
		for key, method := range openAPIMethods {
			op, ok := item[key].(map[string]any)
			if !ok {
				continue
			}
			for _, url := range urls(op["servers"], pathServers) {
				i := strings.LastIndex(url, ":")
				port, prefix, _ := strings.Cut(url[i:], "/")
				if prefix != "" {
					prefix = "/" + prefix
				}
				out[port+" "+method+" "+openAPIParamPattern.ReplaceAllString(prefix+path, "{}")] = true
			}
		}
	}
	return out
}

var openAPIParamPattern = regexp.MustCompile(`\{[^}]*\}`)

func openAPITestRouters() map[string]*chi.Mux {
	application := &Application{}
	handlers := initHandlers(application)
	return map[string]*chi.Mux{
		":8080": buildInternalRouter(handlers, application).(*chi.Mux),
		":8081": buildPublicRouter(handlers, application).(*chi.Mux),
		":8082": buildManagementRouter(application).(*chi.Mux),
	}
}

// Every operation in docs/openapi.yaml must be a registered route on each
// plane its servers name.
func TestOpenAPISpecPathsAreRegisteredRoutes(t *testing.T) {
	routers := openAPITestRouters()
	for entry := range documentedRoutes(t) {
		parts := strings.SplitN(entry, " ", 3)
		mux, ok := routers[parts[0]]
		if !ok {
			t.Errorf("%s: server names no known plane", entry)
			continue
		}
		// Parameter placeholders match any segment.
		if !mux.Match(chi.NewRouteContext(), parts[1], strings.ReplaceAll(parts[2], "{}", "x")) {
			t.Errorf("%s is not a registered route", entry)
		}
	}
}

// Every route registered on the three routers must be documented in
// docs/openapi.yaml, on the plane that serves it (HYG-002). A route mounted
// for every method (r.Handle, e.g. /metrics) needs only its GET documented.
func TestEveryRegisteredRouteIsDocumented(t *testing.T) {
	documented := documentedRoutes(t)
	for port, mux := range openAPITestRouters() {
		methods := map[string]map[string]bool{}
		_ = chi.Walk(mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if methods[route] == nil {
				methods[route] = map[string]bool{}
			}
			methods[route][method] = true
			return nil
		})
		for route, set := range methods {
			for method := range set {
				if set[http.MethodConnect] && method != http.MethodGet {
					continue
				}
				switch method {
				case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				default:
					continue
				}
				entry := port + " " + method + " " + openAPIParamPattern.ReplaceAllString(route, "{}")
				if !documented[entry] {
					t.Errorf("%s is routed but missing from docs/openapi.yaml", entry)
				}
			}
		}
	}
}

// The struct parse above skips duplicate keys outside paths; the handler does not.
func TestServeOpenAPISpecServesTheWholeSpec(t *testing.T) {
	w := httptest.NewRecorder()
	ServeOpenAPISpec(w, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("status %d: %.200s", w.Code, w.Body.String())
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
