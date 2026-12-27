package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// newTestFS is a minimal SPA dist: an HTML shell and one hashed asset.
func newTestFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app-abc.js": {Data: []byte("console.log(1)")},
	}
}

func do(t *testing.T, h http.Handler, method, target string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestConfigJSPayloads(t *testing.T) {
	c := string(consoleConfigJS("https://identity.example.com"))
	if !strings.Contains(c, `VITE_AUTH_IDENTITY_BASE_URL: "https://identity.example.com"`) {
		t.Errorf("console config missing identity url: %s", c)
	}
	if !strings.Contains(c, `VITE_AUTH_API_BASE_URL: ""`) || !strings.Contains(c, `VITE_AUTH_PUBLIC_API_BASE_URL: ""`) {
		t.Errorf("console config should default APIs to same-origin (empty): %s", c)
	}
	i := string(identityConfigJS())
	if !strings.Contains(i, `VITE_AUTH_API_BASE_URL: ""`) {
		t.Errorf("identity config should default API to same-origin (empty): %s", i)
	}
}

func TestBuildSPA_ConfigJS(t *testing.T) {
	h := buildSPA(newTestFS(), []byte(`window.__ENV__ = {};`), nil, Security{})
	resp := do(t, h, http.MethodGet, "/config.js")
	body, _ := io.ReadAll(resp.Body)
	if string(body) != `window.__ENV__ = {};` {
		t.Errorf("unexpected config.js body: %q", body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("config.js Cache-Control = %q, want no-store", got)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/javascript") {
		t.Errorf("config.js Content-Type = %q", ct)
	}
}

func TestBuildSPA_IndexAndSecurityHeaders(t *testing.T) {
	h := buildSPA(newTestFS(), nil, nil, Security{})
	resp := do(t, h, http.MethodGet, "/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("index status = %d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("missing/invalid CSP on index: %q", csp)
	}
	for _, kv := range [][2]string{
		{"X-Frame-Options", "DENY"},
		{"X-Content-Type-Options", "nosniff"},
		{"Referrer-Policy", "strict-origin-when-cross-origin"},
	} {
		if got := resp.Header.Get(kv[0]); got != kv[1] {
			t.Errorf("%s = %q, want %q", kv[0], got, kv[1])
		}
	}
}

func TestBuildSPA_AssetImmutableCache(t *testing.T) {
	h := buildSPA(newTestFS(), nil, nil, Security{})
	resp := do(t, h, http.MethodGet, "/assets/app-abc.js")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("asset status = %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset Cache-Control = %q, want immutable", cc)
	}
}

func TestBuildSPA_ClientRouteFallsBackToIndex(t *testing.T) {
	h := buildSPA(newTestFS(), nil, nil, Security{})
	resp := do(t, h, http.MethodGet, "/tenants/42/settings") // not a real file
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SPA fallback status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "<title>app</title>") {
		t.Errorf("SPA fallback did not serve index.html: %q", body)
	}
}

func TestBuildSPA_APIMountAndStrip(t *testing.T) {
	var sawControl, sawData string
	control := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { sawControl = r.URL.Path })
	data := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { sawData = r.URL.Path })

	var sawPrefix string
	h := buildSPA(newTestFS(), nil, []mount{
		{pattern: "/api/", handler: control},
		{pattern: "/public-api/", strip: "/public-api", handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sawPrefix = r.Header.Get("X-Forwarded-Prefix")
			data.ServeHTTP(w, r)
		})},
	}, Security{})
	defer func() {
		// TOK-012: the stripped prefix reaches the API for DPoP htu matching.
		if sawPrefix != "/public-api" {
			t.Errorf("X-Forwarded-Prefix = %q, want /public-api", sawPrefix)
		}
	}()

	do(t, h, http.MethodGet, "/api/v1/tenants")
	if sawControl != "/api/v1/tenants" {
		t.Errorf("control handler saw %q, want /api/v1/tenants", sawControl)
	}

	// The console reaches the data plane at /public-api/...; the prefix must be
	// stripped so the router sees its normal /api/v1 path.
	do(t, h, http.MethodGet, "/public-api/api/v1/token")
	if sawData != "/api/v1/token" {
		t.Errorf("data handler saw %q, want /api/v1/token (stripped)", sawData)
	}
}

// OIDC Core 3.1.2.1 (OpenID conformance oidcc-ensure-post-request-succeeds): a
// form-POST authorization request is re-issued as the GET the SPA route reads.
func TestIdentitySPA_AuthorizePostBecomesGet(t *testing.T) {
	h := buildFramedSPA(newTestFS(), nil, identityMounts(http.NotFoundHandler()), "'self'", Security{})
	for _, p := range []string{"/oauth/authorize", "/authorize"} {
		req := httptest.NewRequest(http.MethodPost, p, strings.NewReader("client_id=c1&response_type=code&scope=openid&state=s%26t"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("%s: status = %d, want 303", p, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != p+"?client_id=c1&response_type=code&scope=openid&state=s%26t" {
			t.Errorf("%s: Location = %q", p, got)
		}
	}
}

// OAU-002: a form-POST logout is re-issued as the GET the SPA route reads.
func TestIdentitySPA_EndSessionPostBecomesGet(t *testing.T) {
	h := buildFramedSPA(newTestFS(), nil, identityMounts(http.NotFoundHandler()), "'self'", Security{})
	req := httptest.NewRequest(http.MethodPost, "/oauth/end_session", strings.NewReader("id_token_hint=abc&post_logout_redirect_uri=https%3A%2F%2Fapp.example.com%2F"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/oauth/end_session?id_token_hint=abc&post_logout_redirect_uri=https%3A%2F%2Fapp.example.com%2F" {
		t.Errorf("Location = %q", got)
	}
	if res := do(t, h, http.MethodGet, "/oauth/end_session?id_token_hint=abc"); res.StatusCode != http.StatusOK {
		t.Errorf("GET still serves the SPA shell, got %d", res.StatusCode)
	}
}

// OAU-013: the identity SPA may be framed by the console (silent renew);
// the console itself, and an unset host, keep framing locked down.
func TestSameDeploymentFrames(t *testing.T) {
	if got := sameDeploymentFrames("https://console.example.com/"); got != "'self' https://console.example.com https://*.console.example.com" {
		t.Errorf("frame-ancestors = %q", got)
	}
	if got := sameDeploymentFrames(""); got != "'self'" {
		t.Errorf("empty host = %q", got)
	}
	res := do(t, buildFramedSPA(newTestFS(), nil, nil, sameDeploymentFrames("console.example.com"), Security{}), http.MethodGet, "/")
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self' https://console.example.com") {
		t.Errorf("CSP = %q", csp)
	}
	if res.Header.Get("X-Frame-Options") != "" {
		t.Error("X-Frame-Options DENY would override the allow-list")
	}
	if res := do(t, buildSPA(newTestFS(), nil, nil, Security{}), http.MethodGet, "/"); res.Header.Get("X-Frame-Options") != "DENY" {
		t.Error("the console keeps X-Frame-Options DENY")
	}
}

// OAU-048: without frame-src the browser blocked the console's silent sign-in
// under default-src 'self', and every one waited for its timeout.
func TestSPA_CSPFrameSrc(t *testing.T) {
	csp := func(sec Security) string {
		return do(t, buildSPA(newTestFS(), nil, nil, sec), http.MethodGet, "/").Header.Get("Content-Security-Policy")
	}
	if got := csp(Security{frameSrc: sameDeploymentFrames("identity.example.com")}); !strings.Contains(got, "; frame-src 'self' https://identity.example.com https://*.identity.example.com; ") {
		t.Errorf("CSP = %q", got)
	}
	if got := csp(Security{}); strings.Contains(got, "frame-src") {
		t.Errorf("a page that frames nothing needs no frame-src: %q", got)
	}
}

func TestSPA_HSTSAndNosniffOnEveryResponse(t *testing.T) {
	for _, tc := range []struct {
		hsts bool
		want string
	}{
		{true, "max-age=31536000; includeSubDomains"},
		{false, ""},
	} {
		h := buildSPA(newTestFS(), []byte("x"), nil, Security{HSTS: tc.hsts})
		for _, p := range []string{"/", "/assets/app-abc.js", "/config.js", "/missing"} {
			res := do(t, h, http.MethodGet, p)
			if got := res.Header.Get("Strict-Transport-Security"); got != tc.want {
				t.Errorf("hsts=%v %s HSTS = %q, want %q", tc.hsts, p, got, tc.want)
			}
			if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("hsts=%v %s nosniff = %q", tc.hsts, p, got)
			}
		}
	}
}

func TestSPA_CSPImgSrc(t *testing.T) {
	csp := func(origins string) string {
		return do(t, buildSPA(newTestFS(), nil, nil, Security{ImgSrcOrigins: origins}), http.MethodGet, "/").Header.Get("Content-Security-Policy")
	}
	if got := csp("https:"); !strings.Contains(got, "img-src 'self' data: blob: https:;") {
		t.Errorf("default CSP must keep off-platform https logos rendering: %s", got)
	}
	if got := csp("none"); !strings.Contains(got, "img-src 'self' data: blob:;") || strings.Contains(got, "https:") {
		t.Errorf("`none` must allow no off-platform image: %s", got)
	}
	got := csp("https://cdn.example.com http://plain.example.com https://x.example.com;script-src")
	if !strings.Contains(got, "img-src 'self' data: blob: https://cdn.example.com;") || strings.Contains(got, "plain") || strings.Contains(got, "script-src;") {
		t.Errorf("configured origins not applied safely: %s", got)
	}
}
