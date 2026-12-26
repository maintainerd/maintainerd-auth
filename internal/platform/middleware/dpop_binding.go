package middleware

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"net/http"
	"net/url"
	"strings"
)

// schemeDPoP is the lower-cased RFC 9449 Authorization scheme of a sender-constrained token.
const schemeDPoP = "dpop"

// DPoPBindingValidator verifies a DPoP proof against the access token it is
// presented with. It returns nil when the proof is valid AND its key thumbprint
// matches the token's cnf.jkt binding.
//
// It is injected rather than imported so this package does not depend on the dpop
// package (the dependency runs the other way for the token endpoint).
type DPoPBindingValidator func(
	ctx context.Context,
	proofHeader string,
	method string,
	requestURL string,
	accessToken string,
	cnfJKT string,
) error

type dpopBindingKey struct{}

type dpopBinding struct {
	validate   DPoPBindingValidator
	requestURL func(*http.Request) string
}

// DPoPProof is the request's DPoP header. Repeated headers are combined with a
// comma (RFC 9110 §5.3), which no validator accepts as a JWT: RFC 9449 §4.3
// allows one proof, and reading only the first would ignore the rest.
func DPoPProof(r *http.Request) string {
	return strings.Join(r.Header.Values("DPoP"), ",")
}

// DPoPPublicURL is the URL a DPoP proof's htu must name for path on request r.
// It is the public API URL, except when the request arrived through one of
// this deployment's frontend hosts (a tenant identity or console subdomain that
// proxies /api/ same-origin, keeping Host): the browser signed that origin, so
// that origin is expected. Before, only APP_PUBLIC_HOSTNAME matched and a SPA
// on a tenant host could never present a valid proof (TOK-012). Any host
// outside the deployment still gets the public URL.
func DPoPPublicURL(r *http.Request, path string) string {
	base := strings.TrimRight(config.AppPublicHostname, "/")
	if _, _, _, ok := shared.ResolveTenantHost(r.Host); ok {
		if u, err := url.Parse(base); err == nil && u.Scheme != "" {
			base = u.Scheme + "://" + r.Host
		}
		// A frontend host may reach the API under a stripped prefix (the
		// console's /public-api/); the browser signed the URL it called (TOK-012).
		base += forwardedPrefix(r)
	}
	return base + path
}

// forwardedPrefix is the X-Forwarded-Prefix the same-origin proxy set when it
// stripped a path prefix, or "" when absent or not a plain path.
func forwardedPrefix(r *http.Request) string {
	p := strings.TrimRight(strings.TrimSpace(r.Header.Get("X-Forwarded-Prefix")), "/")
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "?#\\ ") || strings.Contains(p, "..") {
		return ""
	}
	return p
}

// DPoPBindingMiddleware puts the resource-side DPoP enforcement JWTAuthMiddleware
// uses on every request. The routers mount it at their root (ARC-003).
//
// Without it, a sender-constrained token cannot be used at all: the enforcement
// below fails closed rather than degrading to bearer semantics, since silently
// accepting a bound token without its proof is exactly the theft scenario DPoP
// exists to prevent.
func DPoPBindingMiddleware(validator DPoPBindingValidator, requestURL func(*http.Request) string) func(http.Handler) http.Handler {
	binding := dpopBinding{validate: validator, requestURL: requestURL}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), dpopBindingKey{}, binding)))
		})
	}
}

// errDPoPRequired is returned when a sender-constrained token is presented without
// a matching proof.
var errDPoPRequired = errors.New("this access token is bound to a DPoP key and must be presented with a valid DPoP proof")

// tokenConfirmationThumbprint reads the cnf.jkt confirmation claim (RFC 9449 §6.1),
// which is present only on sender-constrained tokens.
func tokenConfirmationThumbprint(rawClaims map[string]any) string {
	cnf, ok := rawClaims["cnf"].(map[string]any)
	if !ok {
		return ""
	}
	jkt, _ := cnf["jkt"].(string)
	return strings.TrimSpace(jkt)
}

// enforceDPoPBinding implements RFC 9449 §7.1 on the resource side.
//
// The gap this closes: tokens were issued with a cnf.jkt binding, but nothing ever
// checked it. A bound token presented as `Authorization: Bearer <token>` was
// accepted like any other, so stealing one was enough — the binding was decorative.
// Conversely `Authorization: DPoP <token>`, the scheme RFC 9449 requires, was not
// recognized at all, so a correctly behaving client could not authenticate.
//
// A token with no cnf claim is unconstrained and keeps plain bearer semantics.
//
// Several layers check the token on one request (MultiIssuerAuthMiddleware, a
// client gate, then JWTAuthMiddleware), but a proof is single-use: the
// validator records its jti. So the first successful check verifies and
// consumes it and returns r marked with that (proof, token) pair; a later layer
// handed the marked request accepts the same pair without asking the validator
// again. A proof replayed on another request carries no marker and is refused.
func enforceDPoPBinding(r *http.Request, scheme, token string, rawClaims map[string]any) (*http.Request, error) {
	jkt := tokenConfirmationThumbprint(rawClaims)
	if jkt == "" {
		return r, nil
	}

	// §7.1: a sender-constrained token MUST be presented with the DPoP scheme.
	// Accepting it under Bearer (or from a cookie, which carries no scheme) would
	// let a stolen token be replayed without the key.
	if !strings.EqualFold(scheme, schemeDPoP) {
		return r, errDPoPRequired
	}

	proof := DPoPProof(r)
	if strings.TrimSpace(proof) == "" {
		return r, errDPoPRequired
	}
	verified := dpopVerified{proof: proof, token: token}
	if v, ok := r.Context().Value(dpopVerifiedKey{}).(dpopVerified); ok && v == verified {
		return r, nil
	}
	binding, _ := r.Context().Value(dpopBindingKey{}).(dpopBinding)
	if binding.validate == nil {
		// Fail closed: with no validator wired there is no way to check the binding,
		// and accepting the token anyway would silently reduce it to a bearer token.
		return r, errDPoPRequired
	}

	requestURL := r.URL.String()
	if binding.requestURL != nil {
		requestURL = binding.requestURL(r)
	}

	if err := binding.validate(r.Context(), proof, r.Method, requestURL, token, jkt); err != nil {
		return r, err
	}
	return r.WithContext(context.WithValue(r.Context(), dpopVerifiedKey{}, verified)), nil
}

// dpopVerifiedKey marks a request whose DPoP proof was already verified (and
// its jti consumed) for the given token by an earlier middleware layer.
type dpopVerifiedKey struct{}

type dpopVerified struct{ proof, token string }

// IsSenderConstrainedToken reports whether an access token is bound to a DPoP key.
//
// It exists for transports that cannot verify a proof at all. DPoP is defined over
// HTTP (htu/htm bind a proof to a method and URL), so a bound token presented over
// a non-HTTP transport such as gRPC can never be proven. Accepting it there would
// silently downgrade it to a bearer token and reopen the theft path, so callers must
// reject it instead.
func IsSenderConstrainedToken(rawClaims map[string]any) bool {
	return tokenConfirmationThumbprint(rawClaims) != ""
}
