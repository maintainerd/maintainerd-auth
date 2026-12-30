package dpop

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"fmt"
	"math/big"
)

// buildECPublicKey reconstructs an *ecdsa.PublicKey from raw x/y coordinates
// and a curve name (P-256, P-384, P-521).
func buildECPublicKey(crv string, x, y []byte) (*ecdsa.PublicKey, error) {
	var curve elliptic.Curve
	switch crv {
	case "P-256":
		curve = elliptic.P256()
	case "P-384":
		curve = elliptic.P384()
	case "P-521":
		curve = elliptic.P521()
	default:
		return nil, fmt.Errorf("unsupported EC curve: %q", crv)
	}

	// The uncompressed point (SEC 1): 0x04, then x and y at the full width of the
	// curve. Parsing it checks that the point is on the curve.
	size := (curve.Params().BitSize + 7) / 8
	x, y = bytes.TrimLeft(x, "\x00"), bytes.TrimLeft(y, "\x00")
	if len(x) > size || len(y) > size {
		return nil, fmt.Errorf("EC coordinates are too long for curve %q", crv)
	}
	point := make([]byte, 1+2*size)
	point[0] = 4
	copy(point[1+size-len(x):], x)
	copy(point[1+2*size-len(y):], y)
	pub, err := ecdsa.ParseUncompressedPublicKey(curve, point)
	if err != nil {
		return nil, fmt.Errorf("EC point is not on curve %q: %w", crv, err)
	}
	return pub, nil
}

// minRSAKeyBits is the shortest RSA proof key accepted (RFC 7518 §3.3).
const minRSAKeyBits = 2048

// buildRSAPublicKey reconstructs an *rsa.PublicKey from base64url-encoded n and e.
func buildRSAPublicKey(nb64, eb64 string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nb64)
	if err != nil {
		return nil, fmt.Errorf("RSA JWK n decode: %w", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eb64)
	if err != nil {
		return nil, fmt.Errorf("RSA JWK e decode: %w", err)
	}

	n := new(big.Int).SetBytes(nBytes)
	e := int(new(big.Int).SetBytes(eBytes).Int64())
	if e == 0 {
		return nil, fmt.Errorf("RSA JWK e decoded to zero")
	}

	if n.BitLen() < minRSAKeyBits {
		return nil, fmt.Errorf("RSA JWK is shorter than %d bits", minRSAKeyBits)
	}

	return &rsa.PublicKey{N: n, E: e}, nil
}
