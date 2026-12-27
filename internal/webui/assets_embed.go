//go:build embedassets

// This file is compiled only for the release image (`go build -tags embedassets`).
// The Docker build populates internal/webui/console and internal/webui/identity
// with each SPA's built dist output before compiling, so the assets are baked
// into the single binary.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:console
var consoleAssets embed.FS

//go:embed all:identity
var identityAssets embed.FS

// Enabled reports that SPA assets are embedded, so rest.go starts the console
// and identity listeners.
const Enabled = true

// Console serves the admin console SPA with its APIs mounted same-origin:
// the control plane at /api and the data plane at /public-api (prefix stripped
// so the router sees its normal /api/v1 path).
func Console(control, data http.Handler, identityURL string, sec Security) http.Handler {
	static, _ := fs.Sub(consoleAssets, "console")
	sec.frameSrc = sameDeploymentFrames(identityURL)
	return buildSPA(static, consoleConfigJS(identityURL), []mount{
		{pattern: "/api/", handler: control},
		{pattern: "/public-api/", strip: "/public-api", handler: data},
	}, sec)
}

// Identity serves the hosted identity SPA. It talks only to the data plane, at
// /api plus the root-level OIDC discovery under /.well-known.
// consoleHost is the console's system hostname, allowed to frame the identity
// SPA for silent renew.
func Identity(data http.Handler, consoleHost string, sec Security) http.Handler {
	static, _ := fs.Sub(identityAssets, "identity")
	return buildFramedSPA(static, identityConfigJS(), identityMounts(data), sameDeploymentFrames(consoleHost), sec)
}
