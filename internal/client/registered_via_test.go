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

// UIX-109: the display links a DCR client registered reach REST and gRPC alike.
func TestClientResponse_DCRDisplayLinks(t *testing.T) {
	logo, policy, tos := "https://app.example/logo.png", "https://app.example/privacy", "https://app.example/terms"
	result := ToClientServiceDataResult(&Client{Name: "app", RegisteredVia: "dcr", LogoURI: &logo, PolicyURI: &policy, TOSURI: &tos})
	dto := toClientResponseDTO(*result)
	assert.Equal(t, &logo, dto.LogoURI)
	assert.Equal(t, &policy, dto.PolicyURI)
	assert.Equal(t, &tos, dto.TOSURI)
	pb := toClientProto(result)
	assert.Equal(t, logo, pb.GetLogoUri())
	assert.Equal(t, policy, pb.GetPolicyUri())
	assert.Equal(t, tos, pb.GetTosUri())

	bare := toClientProto(ToClientServiceDataResult(&Client{Name: "console-app"}))
	assert.Nil(t, bare.LogoUri, "absent, not an empty string, when none was registered")
}
