package server

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/maintainerd/maintainerd-auth/docs"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
)

// jsonFields are the names a request type reads.
func jsonFields(t reflect.Type) []string {
	var names []string
	for i := range t.NumField() {
		field := t.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch {
		case field.Anonymous && name == "":
			names = append(names, jsonFields(field.Type)...)
		case name != "" && name != "-":
			names = append(names, name)
		}
	}
	return names
}

// HYG-008: a request in the API file has the fields the server reads, no more
// and no fewer. The routes are compared in openapi_routes_test.go.
func TestOpenAPIRequestsMatchTheCode(t *testing.T) {
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `yaml:"properties"`
				Required   []string       `yaml:"required"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	require.NoError(t, yaml.Unmarshal(docs.OpenAPISpec, &spec))

	for name, want := range map[string]struct {
		request any
		// form are fields that a handler reads from the form itself.
		form []string
	}{
		"ClientCreateRequest":             {request: client.ClientCreateRequestDTO{}},
		"ClientUpdateRequest":             {request: client.ClientUpdateRequestDTO{}},
		"IdentityProviderCreateRequest":   {request: idp.IdentityProviderCreateRequestDTO{}},
		"IdentityProviderUpdateRequest":   {request: idp.IdentityProviderUpdateRequestDTO{}},
		"LoginRequest":                    {request: authn.LoginRequestDTO{}},
		"RegisterRequest":                 {request: authn.RegisterRequestDTO{}},
		"SMSSendRequest":                  {request: authn.SMSLoginSendDTO{}},
		"SMSVerifyRequest":                {request: authn.SMSLoginVerifyDTO{}},
		"OAuthClientRegistrationRequest":  {request: oauth.OAuthClientRegistrationRequestDTO{}},
		"OAuthDeviceAuthorizationRequest": {request: oauth.OAuthDeviceAuthorizationRequestDTO{}},
		"OAuthIntrospectRequest":          {request: oauth.OAuthIntrospectRequestDTO{}},
		"OAuthPARRequest":                 {request: oauth.OAuthPARRequestDTO{}},
		"OAuthRevokeRequest":              {request: oauth.OAuthRevokeRequestDTO{}},
		"OAuthTokenRequest":               {oauth.OAuthTokenRequestDTO{}, []string{"device_code", "auth_req_id", "subject_token", "subject_token_type", "subject_issuer"}},
		"ProfileRequest":                  {request: user.ProfileRequestDTO{}},
		"RoleCreateOrUpdateRequest":       {request: iam.RoleCreateOrUpdateRequestDTO{}},
		"TenantCreateRequest":             {request: tenant.TenantCreateRequestDTO{}},
		"TenantUpdateRequest":             {request: tenant.TenantUpdateRequestDTO{}},
		"UserCreateRequest":               {request: user.UserCreateRequestDTO{}},
		"UserUpdateRequest":               {request: user.UserUpdateRequestDTO{}},
		"WebhookEndpointCreateRequest":    {request: webhook.WebhookEndpointCreateRequestDTO{}},
		"WebhookEndpointUpdateRequest":    {request: webhook.WebhookEndpointUpdateRequestDTO{}},
	} {
		schema, ok := spec.Components.Schemas[name]
		require.True(t, ok, "%s is not in the API file", name)
		documented := make([]string, 0, len(schema.Properties))
		for property := range schema.Properties {
			documented = append(documented, property)
		}
		read := append(jsonFields(reflect.TypeOf(want.request)), want.form...)
		sort.Strings(documented)
		sort.Strings(read)
		assert.Equal(t, read, documented, name)
		assert.Subset(t, documented, schema.Required, "%s requires a field it does not have", name)
	}
}
