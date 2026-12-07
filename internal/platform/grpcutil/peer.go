package grpcutil

import (
	"context"
	"crypto/sha256"
	"encoding/base64"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

// PeerCertThumbprint returns the base64url-encoded SHA-256 thumbprint of the
// peer's verified leaf certificate, in the encoding RFC 8705 §3.1 defines for
// the x5t#S256 confirmation value.
//
// It reads VerifiedChains, never PeerCertificates: the latter is whatever the
// client sent, so using it would compare against a certificate nobody checked
// was issued by this deployment's CA.
func PeerCertThumbprint(ctx context.Context) (string, bool) {
	p, ok := peer.FromContext(ctx)
	if !ok || p == nil {
		return "", false
	}
	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return "", false
	}
	for _, chain := range tlsInfo.State.VerifiedChains {
		if len(chain) == 0 || chain[0] == nil {
			continue
		}
		sum := sha256.Sum256(chain[0].Raw)
		return base64.RawURLEncoding.EncodeToString(sum[:]), true
	}
	return "", false
}
