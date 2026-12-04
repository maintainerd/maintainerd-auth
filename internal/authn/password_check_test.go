package authn

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// UIX-113: the password checklist asks the server, so it applies the same
// effective policy (strength score, context words) the server enforces.
func TestCheckPassword_UsesTheEnforcedPolicy(t *testing.T) {
	svc := &loginService{
		clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return buildActiveClient(), nil }},
		// No settings row: the seeded defaults (min 12, strength 2) apply.
		securitySettingRepo: &mockSecuritySettingRepo{},
	}

	weak, err := svc.CheckPassword(context.Background(), "test-client", PasswordCheckRequestDTO{Password: "aaaaaaaaaaaa"})
	require.NoError(t, err)
	assert.False(t, weak.Valid)
	assert.Equal(t, 2, weak.MinStrengthScore)
	assert.Less(t, weak.StrengthScore, 2)
	assert.Contains(t, weak.Message, "strength")

	personal, err := svc.CheckPassword(context.Background(), "test-client", PasswordCheckRequestDTO{Password: "alicewonder-Zq9!x", Email: "alicewonder@example.com"})
	require.NoError(t, err)
	assert.False(t, personal.Valid)
	assert.Contains(t, personal.Message, "email address")

	good, err := svc.CheckPassword(context.Background(), "test-client", PasswordCheckRequestDTO{Password: "violet-harbor-7-quantum-lamp"})
	require.NoError(t, err)
	assert.True(t, good.Valid, good.Message)
}

func TestLoginHandler_PasswordCheckPublic(t *testing.T) {
	body := func() *bytes.Reader {
		b, _ := json.Marshal(map[string]string{"password": "candidate"})
		return bytes.NewReader(b)
	}
	t.Run("client_id is required", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewLoginHandler(&mockLoginService{}).PasswordCheckPublic(w, httptest.NewRequest(http.MethodPost, "/password/check", body()))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
	t.Run("returns the verdict", func(t *testing.T) {
		svc := &mockLoginService{checkPasswordFn: func(clientID string, req PasswordCheckRequestDTO) (*PasswordCheckResultDTO, error) {
			assert.Equal(t, "app", clientID)
			assert.Equal(t, "candidate", req.Password)
			return &PasswordCheckResultDTO{Valid: false, Message: "password strength score 1 is below the required minimum of 2", StrengthScore: 1, MinStrengthScore: 2}, nil
		}}
		w := httptest.NewRecorder()
		NewLoginHandler(svc).PasswordCheckPublic(w, httptest.NewRequest(http.MethodPost, "/password/check?client_id=app", body()))
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"min_strength_score":2`)
	})
}
