package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// replaceURIsHarness wires ReplaceURIs over in-memory URI rows and records the
// writes it makes.
type replaceURIsHarness struct {
	rows    []ClientURI
	deleted []string
	created []ClientURI
}

func (h *replaceURIsHarness) service(t *testing.T, c *Client, commit bool) ClientService {
	t.Helper()
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	if commit {
		mock.ExpectCommit()
	} else {
		mock.ExpectRollback()
	}
	tenantID := int64(1)
	clientRepo := &mockClientRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return c, nil }}
	userRepo := &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return actorUser(tenantID), nil }}
	uriRepo := &mockClientURIRepo{
		findByClientIDAndTypeFn: func(_ int64, uriType string, _ int64) ([]ClientURI, error) {
			var out []ClientURI
			for _, r := range h.rows {
				if r.Type == uriType {
					out = append(out, r)
				}
			}
			return out, nil
		},
		deleteByUUIDAndTenantIDFn: func(id string, _ int64) error { h.deleted = append(h.deleted, id); return nil },
		createOrUpdateFn:          func(u *ClientURI) (*ClientURI, error) { h.created = append(h.created, *u); return u, nil },
	}
	return NewClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
		&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
		&mockAPIRepo{}, userRepo, &mockTenantRepo{}, nil, nil)
}

func TestClientService_ReplaceURIs(t *testing.T) {
	ctx := context.Background()
	spa := func() *Client { return &Client{ClientID: 7, TenantID: 1, Name: "spa", ClientType: "spa"} }
	keepUUID, dropUUID, legacyUUID, logoutUUID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	t.Run("keeps listed rows, creates new ones, deletes the rest; unlisted types untouched", func(t *testing.T) {
		h := &replaceURIsHarness{rows: []ClientURI{
			{ClientURIUUID: keepUUID, URI: "https://app.example/cb", Type: shared.ClientURITypeRedirect},
			{ClientURIUUID: dropUUID, URI: "https://old.example/cb", Type: shared.ClientURITypeRedirect},
			{ClientURIUUID: legacyUUID, URI: "https://app.example", Type: shared.ClientURITypeOrigin},
			{ClientURIUUID: logoutUUID, URI: "https://app.example/bye", Type: shared.ClientURITypeLogout},
		}}
		_, err := h.service(t, spa(), true).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{
			shared.ClientURITypeRedirect:   {"https://app.example/cb", "https://app.example/cb2", "https://app.example/cb2"},
			shared.ClientURITypeCORSOrigin: {"https://app.example"},
		}, uuid.New())
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{dropUUID.String(), legacyUUID.String()}, h.deleted, "legacy origin_uri goes with a cors_origin_uri replace; logout_uri is untouched")
		require.Len(t, h.created, 2, "a duplicate in the request is written once")
		assert.Equal(t, "https://app.example/cb2", h.created[0].URI)
		assert.Equal(t, shared.ClientURITypeCORSOrigin, h.created[1].Type)
	})

	t.Run("an empty list clears the type", func(t *testing.T) {
		h := &replaceURIsHarness{rows: []ClientURI{{ClientURIUUID: logoutUUID, URI: "https://app.example/bye", Type: shared.ClientURITypeLogout}}}
		_, err := h.service(t, spa(), true).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{shared.ClientURITypeLogout: {}}, uuid.New())
		require.NoError(t, err)
		assert.Equal(t, []string{logoutUUID.String()}, h.deleted)
	})

	t.Run("one invalid URI rolls back the whole write", func(t *testing.T) {
		h := &replaceURIsHarness{rows: []ClientURI{{ClientURIUUID: dropUUID, URI: "https://old.example/cb", Type: shared.ClientURITypeRedirect}}}
		_, err := h.service(t, spa(), false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{
			shared.ClientURITypeRedirect: {"https://app.example/cb", "javascript:alert(1)"},
		}, uuid.New())
		require.Error(t, err)
		assert.Empty(t, h.deleted)
		assert.Empty(t, h.created)
	})

	t.Run("refuses an unknown type", func(t *testing.T) {
		h := &replaceURIsHarness{}
		_, err := h.service(t, spa(), false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{shared.ClientURITypeLogin: {"https://x"}}, uuid.New())
		require.Error(t, err)
	})

	t.Run("refuses a system client", func(t *testing.T) {
		c := spa()
		c.IsSystem = true
		h := &replaceURIsHarness{}
		_, err := h.service(t, c, false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{shared.ClientURITypeRedirect: {}}, uuid.New())
		require.ErrorContains(t, err, errSystemClientURIs)
	})

	t.Run("client in another tenant is not found", func(t *testing.T) {
		c := spa()
		c.TenantID = 2
		h := &replaceURIsHarness{}
		_, err := h.service(t, c, false).ReplaceURIs(ctx, uuid.New(), 1, map[string][]string{}, uuid.New())
		require.ErrorContains(t, err, "not found")
	})
}

func TestClientHandler_ReplaceURIs(t *testing.T) {
	req := func(body string, clientUUID string) *http.Request {
		return withChiParam(httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(body)), "client_uuid", clientUUID)
	}

	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withUser(req(`{}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("no user returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withTenant(req(`{}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
	t.Run("invalid client uuid returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withTenantAndUser(req(`{}`, "bad")))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("bad body returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewClientHandler(&mockClientService{}).ReplaceURIs(w, withTenantAndUser(req(`{bad`, testResourceUUID.String())))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("service validation error returns 400", func(t *testing.T) {
		svc := &mockClientService{replaceURIsFn: func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error) {
			return nil, apperror.NewValidation("redirect URI must be https")
		}}
		w := httptest.NewRecorder()
		NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(`{"redirect_uri":["http://app.example/cb"]}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	for name, body := range map[string]string{
		"empty uri":     `{"redirect_uri":[""]}`,
		"too short uri": `{"logout_uri":["x"]}`,
		"too long uri":  `{"cors_origin_uri":["https://` + strings.Repeat("a", 2048) + `"]}`,
		"too many uris": `{"redirect_uri":[` + strings.TrimSuffix(strings.Repeat(`"https://a.example",`, 101), ",") + `]}`,
	} {
		t.Run("request validation: "+name+" returns 400 before the service", func(t *testing.T) {
			called := false
			svc := &mockClientService{replaceURIsFn: func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error) {
				called = true
				return &ClientServiceDataResult{}, nil
			}}
			w := httptest.NewRecorder()
			NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(body, testResourceUUID.String())))
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.False(t, called)
		})
	}
	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockClientService{replaceURIsFn: func(uuid.UUID, int64, map[string][]string, uuid.UUID) (*ClientServiceDataResult, error) {
			return nil, errors.New("db error")
		}}
		w := httptest.NewRecorder()
		NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(`{}`, testResourceUUID.String())))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
	t.Run("absent types stay absent, empty lists are sent as clears", func(t *testing.T) {
		var got map[string][]string
		svc := &mockClientService{replaceURIsFn: func(_ uuid.UUID, _ int64, uris map[string][]string, _ uuid.UUID) (*ClientServiceDataResult, error) {
			got = uris
			list := []ClientURIServiceDataResult{{URI: "https://app.example/cb", Type: shared.ClientURITypeRedirect}}
			return &ClientServiceDataResult{ClientURIs: &list}, nil
		}}
		w := httptest.NewRecorder()
		NewClientHandler(svc).ReplaceURIs(w, withTenantAndUser(req(`{"redirect_uri":["https://app.example/cb"],"logout_uri":[]}`, testResourceUUID.String())))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, map[string][]string{shared.ClientURITypeRedirect: {"https://app.example/cb"}, shared.ClientURITypeLogout: {}}, got)
		var body struct {
			Data ClientURIsResponseDTO `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Len(t, body.Data.URIs, 1)
	})
}
