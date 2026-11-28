package setup

import (
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	clientmodel "github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// TestNewConsoleClientRecordIsAnOrdinaryPublicClient is the regression guard for a
// LOGIN OUTAGE that looked like a broken install.
//
// This service is a universal authorization server: it authenticates whoever
// presents a registered client_id and gives no application special treatment. A
// caller's console is therefore an ORDINARY public client — the same thing an
// operator creates in the console for any third-party app, with its own client_id
// and redirect URIs.
//
// This RPC used to register it with is_system = true, which means something else
// entirely: a client THIS service seeded for its own surfaces. The public auth
// surface refuses those as a client_id by design, so /oauth/authorize and /login
// answered "Invalid or inactive client configuration" for a client whose row was
// otherwise perfectly valid. The only way to make that combination work would have
// been to teach this server to recognise other people's applications by name.
func TestNewConsoleClientRecordIsAnOrdinaryPublicClient(t *testing.T) {
	got := newConsoleClientRecord(1, "some-app-console", "", "console.example.test", "abc123")
	require.NotNil(t, got)

	// THE ASSERTION THAT MATTERS. is_system is this server's marker for its own
	// seeded surfaces; a registered caller's app must never claim it.
	assert.False(t, got.IsSystem,
		"a caller's console is an ordinary registered client — is_system makes the public auth surface refuse it")

	// A public browser client: no secret, PKCE-only, authorization_code.
	assert.Equal(t, shared.ClientTypeSPA, got.ClientType)
	assert.Equal(t, clientmodel.TokenAuthMethodNone, got.TokenEndpointAuthMethod)
	assert.Nil(t, got.SecretHash, "a single-page app cannot keep a secret; issuing one ships it to every visitor")
	assert.Contains(t, got.GrantTypes, clientmodel.GrantTypeAuthorizationCode)
	assert.Contains(t, got.ResponseTypes, clientmodel.ResponseTypeCode)

	// Active and tenant-bound, both of which the login path checks.
	assert.Equal(t, shared.StatusActive, got.Status)
	assert.Equal(t, int64(1), got.TenantID)

	// The login path rejects a client with no domain, so an empty one is an
	// outage rather than a cosmetic gap.
	require.NotNil(t, got.Domain)
	assert.Equal(t, "console.example.test", *got.Domain)

	require.NotNil(t, got.Identifier)
	assert.Equal(t, "abc123", *got.Identifier, "the identifier IS the public client_id the browser sends")
}

func TestConsoleClientIdentifierIsStableAndPublic(t *testing.T) {
	assert.Equal(t, "maintainerd-secret-console", consoleClientIdentifier(" maintainerd-secret-console "),
		"setup-created console client ids must be stable so browser runtime config can point at them")
}

func TestNewSetupRoleIsActive(t *testing.T) {
	role := newSetupRole(1, "core-admin", "Full access to Maintainerd Core")

	assert.Equal(t, shared.StatusActive, role.Status,
		"setup-created roles must grant immediately instead of depending on blank-status projection behavior")
	assert.True(t, role.IsSystem)
	assert.Equal(t, int64(1), role.TenantID)
}

// TestEnsureConsoleAPIGrantsRefusesAnUnknownAPI pins the one behaviour that must
// not be a silent skip.
//
// The grant exists because the token endpoint only stamps an `aud` the client is
// linked to through client_apis; an unlinked audience is invalid_target. So if a
// caller names an API that is not registered (a typo, or an audience that was
// never created) and this quietly moved on, provisioning would report success and
// the failure would surface much later and much further away: the operator signs
// in, the whole authorization-code flow completes, and the code exchange fails —
// or worse, a token is issued that the caller's own verifier then rejects on every
// request. Failing here names the identifier while someone can still fix it.
func TestEnsureConsoleAPIGrantsRefusesAnUnknownAPI(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`SELECT \* FROM "apis"`).
		WillReturnRows(sqlmock.NewRows([]string{"api_id"})) // no such API

	err := ensureConsoleAPIGrants(db, 1, 4, []string{"https://core.example.test"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "https://core.example.test",
		"the message must name the identifier that could not be granted")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// An empty list is a no-op and must touch the database at all — a console that
// only calls endpoints needing no audience needs no grant, and turning that into
// an error would make the audience-less case impossible to provision.
func TestEnsureConsoleAPIGrantsAcceptsNoGrants(t *testing.T) {
	db, mock := newMockGormDB(t)

	require.NoError(t, ensureConsoleAPIGrants(db, 1, 4, nil))
	require.NoError(t, ensureConsoleAPIGrants(db, 1, 4, []string{"", "   "}))

	assert.NoError(t, mock.ExpectationsWereMet(), "no query should have run")
}

// The display name falls back to the client name rather than being left empty —
// it is what the hosted login page shows the operator.
func TestNewConsoleClientRecordFallsBackToTheName(t *testing.T) {
	assert.Equal(t, "some-app-console",
		newConsoleClientRecord(1, "some-app-console", "", "console.example.test", "abc123").DisplayName)
	assert.Equal(t, "My Console",
		newConsoleClientRecord(1, "some-app-console", "My Console", "console.example.test", "abc123").DisplayName)
}
