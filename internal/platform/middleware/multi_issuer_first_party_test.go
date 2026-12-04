package middleware

import (
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// A token is first-party only when its iss is exactly our issuer.
//
// TOK-013: the check used to consult a per-process set of every registered
// client domain, so a client whose domain was a partner IdP's issuer (free text,
// any tenant admin can set it) made that IdP's tokens "ours": they were sent to
// maintainerd's own validation and rejected, breaking federation with that IdP.
func TestIsFirstPartyIssuer(t *testing.T) {
	const ours = "https://auth.example.com"
	orig := config.AppPublicHostname
	config.AppPublicHostname = ours
	t.Cleanup(func() { config.AppPublicHostname = orig })

	if !isFirstPartyIssuer(ours) {
		t.Fatal("our own issuer must be first-party")
	}
	for _, foreign := range []string{
		"https://accounts.google.com", // a client domain equal to a federated issuer
		"",                            // unparseable token
		"https://auth.example.com.evil.com",
		"https://auth.example.com/realms/tenant-a",
		"maintainerd-auth",
	} {
		if isFirstPartyIssuer(foreign) {
			t.Fatalf("%q must go down the federation path", foreign)
		}
	}
}
