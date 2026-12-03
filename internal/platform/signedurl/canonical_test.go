package signedurl

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PLT-028: the MAC input is escaped, so distinct parameter sets never share a
// signature (raw joining made {a:"1&b=2"} and {a:"1",b:"2"} identical).
func TestComputeSignature_DistinctParamSetsDiffer(t *testing.T) {
	s, err := NewSigner([]byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)

	one, err := s.computeSignature(PurposeInvite, url.Values{"a": {"1&b=2"}})
	require.NoError(t, err)
	two, err := s.computeSignature(PurposeInvite, url.Values{"a": {"1"}, "b": {"2"}})
	require.NoError(t, err)
	assert.NotEqual(t, one, two)

	withSig, err := s.computeSignature(PurposeInvite, url.Values{"a": {"1"}, "b": {"2"}, "sig": {"ignored"}})
	require.NoError(t, err)
	assert.Equal(t, two, withSig, "sig itself is never signed")
}
