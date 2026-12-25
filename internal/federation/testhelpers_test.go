package federation

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/require"
)

// initWIFTestKeys installs a fresh signing key and makes issuer the one
// accepted issuer, restoring both afterwards.
func initWIFTestKeys(t *testing.T, issuer string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	prevPriv, prevPub, prevHost := config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname
	config.AppPublicHostname = issuer
	config.JWTPrivateKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	config.JWTPublicKey = pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&priv.PublicKey)})
	require.NoError(t, jwt.InitJWTKeys())
	t.Cleanup(func() {
		jwt.ResetJWTKeys()
		config.JWTPrivateKey, config.JWTPublicKey, config.AppPublicHostname = prevPriv, prevPub, prevHost
	})
}

// mockAccessTokenMinter delegates to the real minter unless mintFn is set.
type mockAccessTokenMinter struct {
	mintFn func(context.Context, jwt.AccessTokenRequest) (string, error)
}

func (m *mockAccessTokenMinter) MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error) {
	if m.mintFn != nil {
		return m.mintFn(ctx, req)
	}
	return jwt.Minter{}.MintAccessToken(ctx, req)
}

// captureAuditLogger keeps every audit row the service writes.
type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

// testRecorder is the required audit recorder, capturing into the returned logger.
func testRecorder(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	logger := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(logger, nil)
	require.NoError(t, err)
	return rec, logger
}

// newTestWIFService builds the service through its constructor with a
// throwaway audit recorder.
func newTestWIFService(t *testing.T, d WorkloadIdentityFederationDeps) WorkloadIdentityFederationService {
	t.Helper()
	if d.Audit == nil {
		d.Audit, _ = testRecorder(t)
	}
	svc, err := NewWorkloadIdentityFederationService(d)
	require.NoError(t, err)
	return svc
}

// fakeClients is the client domain: live clients by internal id, with the
// tenant rule the owner applies to a by-UUID read.
type fakeClients struct {
	byID  map[int64]*shared.WorkloadClientRef
	err   error
	reads int
}

func (f *fakeClients) WorkloadClientByID(_ context.Context, id int64) (*shared.WorkloadClientRef, error) {
	f.reads++
	return f.byID[id], f.err
}

func (f *fakeClients) WorkloadClientByUUID(_ context.Context, tenantID int64, u uuid.UUID) (*shared.WorkloadClientRef, error) {
	f.reads++
	if f.err != nil {
		return nil, f.err
	}
	for _, c := range f.byID {
		if c.ClientUUID == u && c.TenantID == tenantID {
			return c, nil
		}
	}
	return nil, nil
}

func (f *fakeClients) ClientUUIDs(_ context.Context, tenantID int64, ids []int64) (map[int64]uuid.UUID, error) {
	f.reads++
	if f.err != nil {
		return nil, f.err
	}
	out := map[int64]uuid.UUID{}
	for _, id := range ids {
		if c := f.byID[id]; c != nil && c.TenantID == tenantID {
			out[id] = c.ClientUUID
		}
	}
	return out, nil
}

// fakeServiceNames is the iam service reader: names by (tenant, service id).
type fakeServiceNames struct {
	names map[[2]int64]string
	err   error
}

func (f fakeServiceNames) ServiceNameInTenant(_ context.Context, serviceID, tenantID int64) (string, error) {
	return f.names[[2]int64{tenantID, serviceID}], f.err
}
