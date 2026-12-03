//go:build e2e

// Package e2e_test drives the production routers end to end the way relying
// parties and the hosted login drive them: real OIDC client libraries
// (go-oidc + x/oauth2), cookie-carrying browser sessions with the CSRF
// double-submit, and plain HTTP clients for the machine flows (TST-014).
//
// The stack is the integration harness: Postgres 17 and Redis 7 in
// testcontainers, the live migrations, app.NewApp and the real public and
// internal routers in httptest servers. Nothing is stubbed. Docker is required.
package e2e_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

var env *harness.Env

func TestMain(m *testing.M) {
	// Every test acts as its own client IP (see newAgent): trust the loopback
	// hop so X-Forwarded-For names the caller and the per-IP budgets on the
	// credential routes are per test, as they are per user in production.
	if err := os.Setenv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var err error
	env, err = harness.Boot(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e harness:", err)
		os.Exit(1)
	}
	if err := deployHostedLoginOnAPISite(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e fixture:", err)
		env.Close()
		os.Exit(1)
	}
	code := m.Run()
	env.Close()
	os.Exit(code)
}

// deployHostedLoginOnAPISite bootstraps the system tenant and places the
// seeded hosted-login (auth-identity) client on the API's own site, the way a
// deployment serves identity.example.com beside identity-api.example.com.
// First-party is decided by registrable domain (client.IsFirstPartyClient), and
// the harness serves the API on 127.0.0.1, so the seeded
// identity.integration.test host would otherwise make the hosted login a third
// party and shut it out of the account surface.
func deployHostedLoginOnAPISite() error {
	ctx := context.Background()
	if _, err := env.Bootstrap(ctx); err != nil {
		return err
	}
	const q = `SELECT client_id FROM clients WHERE is_system AND name = ?`
	if err := env.DB.Exec(`UPDATE clients SET domain = '127.0.0.1' WHERE is_system AND name = ?`,
		shared.SystemClientNameAuthIdentity).Error; err != nil {
		return err
	}
	return env.DB.Exec(`UPDATE client_uris SET uri = 'https://127.0.0.1/callback'
		 WHERE type = 'redirect_uri' AND client_id = (`+q+`)`, shared.SystemClientNameAuthIdentity).Error
}
