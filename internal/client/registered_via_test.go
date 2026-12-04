package client

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// UIX-021: a dynamically registered client is told apart in the API response.
func TestClientResponse_RegisteredVia(t *testing.T) {
	result := ToClientServiceDataResult(&Client{Name: "app", RegisteredVia: "dcr"})
	assert.Equal(t, "dcr", result.RegisteredVia)
	assert.Equal(t, "dcr", toClientResponseDTO(*result).RegisteredVia)
}
