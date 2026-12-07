package grpcutil

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

func ctxWithVerifiedCert(der []byte) context.Context {
	return peer.NewContext(context.Background(), &peer.Peer{
		AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{Raw: der}}}}},
	})
}

// The thumbprint must be computed the way RFC 8705 §3.1 defines x5t#S256:
// base64url, no padding, over the DER. A padded or hex encoding would never
// match a value an operator generated with the documented openssl recipe.
func TestPeerCertThumbprintEncoding(t *testing.T) {
	der := []byte("certificate-der-bytes")

	got, ok := PeerCertThumbprint(ctxWithVerifiedCert(der))
	require.True(t, ok)

	sum := sha256.Sum256(der)
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(sum[:]), got)
	assert.NotContains(t, got, "=", "x5t#S256 is unpadded base64url")
	assert.Len(t, got, 43, "a SHA-256 in unpadded base64url is 43 characters")
}

// Reading an unverified certificate would compare against whatever the client
// sent, defeating the point of the binding.
func TestPeerCertThumbprintIgnoresUnverifiedCertificates(t *testing.T) {
	ctx := peer.NewContext(context.Background(), &peer.Peer{
		AuthInfo: credentials.TLSInfo{
			State: tls.ConnectionState{
				PeerCertificates: []*x509.Certificate{{Raw: []byte("attacker-supplied")}},
				// No VerifiedChains: nothing established this came from our CA.
			},
		},
	})
	_, ok := PeerCertThumbprint(ctx)
	assert.False(t, ok, "an unverified certificate must not satisfy the binding")
}

func TestPeerCertThumbprintWithoutTLS(t *testing.T) {
	_, ok := PeerCertThumbprint(context.Background())
	assert.False(t, ok, "no peer")
	_, ok = PeerCertThumbprint(peer.NewContext(context.Background(), &peer.Peer{}))
	assert.False(t, ok, "a peer without TLS")
	_, ok = PeerCertThumbprint(peer.NewContext(context.Background(), &peer.Peer{
		AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{}}}},
	}))
	assert.False(t, ok, "an empty chain")
}
