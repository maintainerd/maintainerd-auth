package jwt

import (
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefuseCritical(t *testing.T) {
	plain := &jwtlib.Token{Header: map[string]any{"alg": "RS256"}}
	require.NoError(t, RefuseCritical(plain), "a token with no crit header is accepted")

	crit := &jwtlib.Token{Header: map[string]any{"alg": "RS256", "crit": []any{"exp"}}}
	err := RefuseCritical(crit)
	require.Error(t, err, "a token that lists a critical extension we do not implement is refused")
	assert.Contains(t, err.Error(), "critical")
}
