package iam

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// IAM-008: users are policy principals through their roles, and a decision
// reports the statement ids that decided it and the policy version evaluated.

type stubRolePolicyRepo struct {
	RolePolicyRepository
	policies []Policy
	gotUser  uuid.UUID
	gotTen   int64
}

func (s *stubRolePolicyRepo) FindPoliciesByUserUUID(_ context.Context, u uuid.UUID, tenantID int64) ([]Policy, error) {
	s.gotUser, s.gotTen = u, tenantID
	return s.policies, nil
}

func (s *stubRolePolicyRepo) FindRoleGrantsByUserUUID(context.Context, uuid.UUID, int64) ([]RoleGrant, error) {
	return nil, nil
}

func TestEvaluate_MatchedStatements(t *testing.T) {
	doc := PolicyDocument{Version: "v1", Statement: []PolicyStatement{
		{Sid: "ReadAll", Effect: "allow", Action: []string{"doc:read"}, Resource: []string{"*"}},
		{Effect: "allow", Action: []string{"doc:*"}, Resource: []string{"*"}},
		{Sid: "NoSecret", Effect: "deny", Action: []string{"doc:read"}, Resource: []string{"secret"}},
	}}

	allow := Evaluate([]PolicyDocument{doc}, AuthzRequest{Action: "doc:read", Resource: "public"})
	assert.True(t, allow.Allowed)
	assert.Equal(t, []string{"ReadAll"}, allow.MatchedStatements, "every matching named allow; unnamed ones are not listed")

	deny := Evaluate([]PolicyDocument{doc}, AuthzRequest{Action: "doc:read", Resource: "secret"})
	assert.False(t, deny.Allowed)
	assert.Equal(t, []string{"NoSecret"}, deny.MatchedStatements, "the deny that decided")
}

func TestServiceAuthorization_UserPrincipal(t *testing.T) {
	userUUID := uuid.New()
	roles := &stubRolePolicyRepo{policies: []Policy{
		{PolicyUUID: uuid.New(), Status: "active", Document: datatypes.JSON(`{"version":"v1","statement":[{"sid":"Read","effect":"allow","action":["doc:read"],"resource":["*"]}]}`)},
		{PolicyUUID: uuid.New(), Status: "active", Document: datatypes.JSON(`{"version":"v1","statement":[{"sid":"Guard","effect":"deny","action":["doc:read"],"resource":["secret"]}]}`)},
		{PolicyUUID: uuid.New(), Status: "inactive", Document: datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["doc:write"],"resource":["*"]}]}`)},
	}}
	svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, nil, 0)
	ask := func(action, resource string) Decision {
		return svc.Authorize(context.Background(), AuthzRequest{Principal: userUUID.String(), PrincipalType: PrincipalTypeUser, Action: action, Resource: resource, TenantID: 7})
	}

	got := ask("doc:read", "public")
	assert.True(t, got.Allowed)
	assert.Equal(t, []string{"Read"}, got.MatchedStatements)
	assert.NotEmpty(t, got.PolicyVersion)
	assert.Equal(t, userUUID, roles.gotUser)
	assert.Equal(t, int64(7), roles.gotTen, "the user's policies are read in the question's tenant")

	got = ask("doc:read", "secret")
	assert.False(t, got.Allowed, "deny wins for users as for services")
	assert.Equal(t, []string{"Guard"}, got.MatchedStatements)

	assert.False(t, ask("doc:write", "x").Allowed, "an inactive policy grants nothing")

	bad := svc.Authorize(context.Background(), AuthzRequest{Principal: "not-a-uuid", PrincipalType: PrincipalTypeUser, Action: "a", Resource: "r", TenantID: 7})
	assert.False(t, bad.Allowed)
	assert.False(t, bad.Unavailable)

	unknown := svc.Authorize(context.Background(), AuthzRequest{Principal: "x", PrincipalType: "group", Action: "a", Resource: "r", TenantID: 7})
	assert.False(t, unknown.Allowed)
}

func TestAuthorizationHandler_UserPrincipal(t *testing.T) {
	userUUID := uuid.New()
	req := func(body string) *http.Request {
		return middleware.WithJWTClaims(httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(body)),
			&middleware.JWTClaims{Service: "storage", TenantID: 7, ProviderID: "acme"})
	}

	t.Run("asking about a user needs policy:decision:query on the user's MRN", func(t *testing.T) {
		var asked []AuthzRequest
		h := NewAuthorizationHandler(&mockAuthorizationService{authorizeFn: func(r AuthzRequest) Decision {
			asked = append(asked, r)
			return Decision{}
		}})
		w := httptest.NewRecorder()
		h.Authorize(w, req(`{"principal":"`+userUUID.String()+`","principal_type":"user","action":"a","resource":"r"}`))
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		require.Len(t, asked, 1)
		assert.Equal(t, "storage", asked[0].Principal)
		assert.Equal(t, "mrn:auth:acme::user/"+userUUID.String(), asked[0].Resource)
	})

	t.Run("an authorized query is evaluated for the user and reports the detail", func(t *testing.T) {
		var got AuthzRequest
		h := NewAuthorizationHandler(&mockAuthorizationService{authorizeFn: func(r AuthzRequest) Decision {
			if r.Action == permDecisionQuery {
				return Decision{Allowed: true}
			}
			got = r
			return Decision{Allowed: true, MatchedStatements: []string{"Read"}, PolicyVersion: "vabc"}
		}})
		w := httptest.NewRecorder()
		h.Authorize(w, req(`{"principal":"`+userUUID.String()+`","principal_type":"user","action":"doc:read","resource":"r"}`))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, userUUID.String(), got.Principal)
		assert.Equal(t, PrincipalTypeUser, got.PrincipalType)
		var body struct {
			Data Decision `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, []string{"Read"}, body.Data.MatchedStatements)
		assert.Equal(t, "vabc", body.Data.PolicyVersion)
	})

	for name, body := range map[string]string{
		"a user principal must be a uuid": `{"principal":"bob","principal_type":"user","action":"a","resource":"r"}`,
		"an unknown principal type":       `{"principal":"bob","principal_type":"group","action":"a","resource":"r"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := NewAuthorizationHandler(&mockAuthorizationService{authorizeFn: func(AuthzRequest) Decision {
				t.Fatal("must not be evaluated")
				return Decision{}
			}})
			w := httptest.NewRecorder()
			h.Authorize(w, req(body))
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

func TestValidatePolicyDocument_Sid(t *testing.T) {
	ok := PolicyStatement{Sid: "Read.All-1", Effect: "allow", Action: []string{"a:b"}, Resource: []string{"r"}}
	assert.NoError(t, ok.Validate())
	bad := ok
	bad.Sid = "has space"
	assert.Error(t, bad.Validate())
}
