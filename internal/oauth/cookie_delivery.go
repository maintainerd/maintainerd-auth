package oauth

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// cookieDeliveryRecorder buffers a wrapped handler's status code and body so
// auth cookies (which must be set BEFORE WriteHeader) can be derived from the
// JSON token payload and added before the original response is flushed through.
// Headers written by the wrapped handler land directly on the embedded
// ResponseWriter's header map, so only the status line and body are buffered.
type cookieDeliveryRecorder struct {
	http.ResponseWriter
	status      int
	body        bytes.Buffer
	wroteHeader bool
}

func (rec *cookieDeliveryRecorder) WriteHeader(status int) {
	if !rec.wroteHeader {
		rec.status = status
		rec.wroteHeader = true
	}
}

func (rec *cookieDeliveryRecorder) Write(b []byte) (int, error) {
	if !rec.wroteHeader {
		rec.status = http.StatusOK
		rec.wroteHeader = true
	}
	return rec.body.Write(b)
}

// deliverAuthCookies invokes next and, when the client asked for cookie-based
// delivery (X-Token-Delivery: cookie) and next returns a 2xx JSON token
// response, ALSO sets the tokens as httpOnly cookies — mirroring the login and
// refresh handlers. This gives a cookie-based client (the admin console) a real
// browser session from the OAuth token endpoint, which otherwise only returns
// body tokens. Body-token API clients (which never send the header) are
// unaffected: next runs and its response passes straight through.
//
// The cookies are the IdP's own session (`__Host-` on this host), so only a
// first-party client may have its tokens put there: a third-party client
// asking for cookie mode would otherwise overwrite the user's console session
// with its own token (ECO-014). Its header is ignored and it gets the usual
// body. When the cookies are set, the body no longer carries the tokens.
func deliverAuthCookies(w http.ResponseWriter, r *http.Request, firstParty middleware.FirstPartyClientResolver, next http.HandlerFunc) {
	if r.Header.Get("X-Token-Delivery") != "cookie" || firstParty == nil ||
		!firstParty.IsFirstPartyClient(r.Context(), extractOAuthClientCredentials(r, r.PostFormValue("client_id"), "").ClientID) {
		next(w, r)
		return
	}

	rec := &cookieDeliveryRecorder{ResponseWriter: w, status: http.StatusOK}
	next(rec, r)

	if rec.status >= 200 && rec.status < 300 {
		var payload map[string]any
		if err := json.Unmarshal(rec.body.Bytes(), &payload); err == nil {
			// The token endpoint may return the tokens at the top level (raw
			// OAuth response) or wrapped in a {success, data:{...}} envelope.
			tokens := payload
			if data, ok := payload["data"].(map[string]any); ok {
				tokens = data
			}
			if _, ok := tokens["access_token"].(string); ok {
				// SetAuthCookies reads expires_in as int64 from a map; JSON
				// numbers decode to float64, so normalise it for the correct
				// cookie max-age (it falls back to a default otherwise).
				if ei, ok := tokens["expires_in"].(float64); ok {
					tokens["expires_in"] = int64(ei)
				}
				cookie.SetAuthCookies(w, tokens)
				for _, k := range []string{"access_token", "id_token", "refresh_token"} {
					delete(tokens, k)
				}
				if body, err := json.Marshal(payload); err == nil {
					rec.body.Reset()
					rec.body.Write(body)
				}
			}
		}
	}

	w.WriteHeader(rec.status)
	_, _ = w.Write(rec.body.Bytes()) // nosemgrep
}
