package setup

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"

	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
)

func thumbprintOfDER(der []byte) string {
	sum := sha256.Sum256(der)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ECO-039: core's control client is bound to a certificate by default.
func TestControlClientCertBinding(t *testing.T) {
	peerCert := thumbprintOfDER([]byte("core-bootstrap-cert"))
	next := thumbprintOfDER([]byte("core-next-cert"))

	t.Run("the bootstrap caller's certificate by default", func(t *testing.T) {
		got, err := controlClientCertBinding(EnsureControlClientRequestDTO{PeerCertThumbprint: peerCert})
		require.NoError(t, err)
		assert.Equal(t, peerCert, got)
	})
	t.Run("a named certificate wins, for a planned switch", func(t *testing.T) {
		got, err := controlClientCertBinding(EnsureControlClientRequestDTO{BoundCertThumbprint: " " + next + " ", PeerCertThumbprint: peerCert})
		require.NoError(t, err)
		assert.Equal(t, next, got)
	})
	t.Run("no certificate leaves the client unbound", func(t *testing.T) {
		got, err := controlClientCertBinding(EnsureControlClientRequestDTO{})
		require.NoError(t, err)
		assert.Empty(t, got)
	})
	for name, bad := range map[string]string{
		"padded":       base64.URLEncoding.EncodeToString(make([]byte, sha256.Size)),
		"hex":          strings.Repeat("ab", sha256.Size),
		"too short":    base64.RawURLEncoding.EncodeToString(make([]byte, 20)),
		"not base64":   strings.Repeat("!", 43),
		"standard b64": strings.Repeat("A", 20) + "+" + strings.Repeat("A", 22),
	} {
		t.Run("refuses a "+name+" thumbprint", func(t *testing.T) {
			_, err := controlClientCertBinding(EnsureControlClientRequestDTO{BoundCertThumbprint: bad, PeerCertThumbprint: peerCert})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "bound_cert_thumbprint")
		})
	}
}

// A malformed thumbprint is refused before anything is written.
func TestEnsureControlClientRefusesAMalformedThumbprint(t *testing.T) {
	db, _ := newMockGormDB(t)
	svc := NewSetupService(db, &mockUserRepo{},
		&mockTenantRepo{findSystemFn: func() (*Tenant, error) { return nil, nil }},
		&mockTenantMemberRepo{}, &mockClientRepo{}, &mockRoleRepo{}, &mockUserRoleRepo{},
		&mockUserIdentityRepo{}, &mockProfileRepo{},
		ControlRegistrationDeps{
			ServiceRepo: &mockServiceRepo{}, PolicyRepo: &mockPolicyRepo{}, ServicePolicyRepo: &mockServicePolicyRepo{},
			APIRepo: &mockAPIRepo{}, PermissionRepo: &mockPermissionRepo{}, RolePermissionRepo: &mockRolePermissionRepo{},
			ClientURIRepo: &mockClientURIRepo{},
		},
	)
	_, err := svc.EnsureControlClient(context.Background(), EnsureControlClientRequestDTO{
		Name: "core-control", ServiceName: "core", JWKS: `{"keys":[]}`, BoundCertThumbprint: "not-a-thumbprint",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bound_cert_thumbprint")
}

// The handler hands the service the VERIFIED peer certificate, and the
// request's explicit thumbprint separately; the response reports the binding.
func TestSetupGRPCHandler_EnsureControlClientBindsThePeerCertificate(t *testing.T) {
	der := []byte("core-bootstrap-cert")
	ctx := peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{
		State: tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{Raw: der}}}},
	}})
	var got EnsureControlClientRequestDTO
	h := NewSetupGRPCHandler(&mockSetupService{ensureControlClientFn: func(req EnsureControlClientRequestDTO) (*EnsureControlClientResponseDTO, error) {
		got = req
		return &EnsureControlClientResponseDTO{ClientID: "cid", BoundCertThumbprint: req.PeerCertThumbprint}, nil
	}})

	resp, err := h.EnsureControlClient(ctx, &authv1.EnsureControlClientRequest{Name: "core-control", ServiceName: "core", BoundCertThumbprint: "named"})
	require.NoError(t, err)
	assert.Equal(t, thumbprintOfDER(der), got.PeerCertThumbprint)
	assert.Equal(t, "named", got.BoundCertThumbprint)
	assert.Equal(t, thumbprintOfDER(der), resp.GetBoundCertThumbprint())

	_, err = h.EnsureControlClient(context.Background(), &authv1.EnsureControlClientRequest{Name: "core-control"})
	require.NoError(t, err)
	assert.Empty(t, got.PeerCertThumbprint, "no TLS peer, no binding")
}
