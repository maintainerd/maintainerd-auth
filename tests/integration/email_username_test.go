//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestEmailAsUsername (IDP-051): an account may use its own email as its
// username, never somebody else's, and the username follows the email.
func TestEmailAsUsername(t *testing.T) {
	admin, op := operator(t)
	users := env.Internal.URL + "/api/v1/users"
	stamp := time.Now().UnixNano()
	addr := func(name string) string { return fmt.Sprintf("%s-%d@integration.test", name, stamp) }
	put := func(id string, body map[string]any) (int, string) {
		status, raw, err := harness.Do(http.MethodPut, users+"/"+id, op, body)
		require.NoError(t, err)
		return status, string(raw)
	}
	username := func(id string) string {
		var s string
		require.NoError(t, env.DB.Raw(`SELECT username FROM users WHERE user_uuid = ?`, id).Scan(&s).Error)
		return s
	}

	adaName, eveName := fmt.Sprintf("ada-%d", stamp), fmt.Sprintf("eve-%d", stamp)
	ada, password := createUser(t, op, adaName) // email <name>@integration.test
	eve, _ := createUser(t, op, eveName)
	adaMail := adaName + "@integration.test"

	status, raw := put(eve, map[string]any{"username": adaMail, "status": "active"})
	require.Equal(t, http.StatusBadRequest, status, raw)
	assert.Contains(t, raw, "own email")
	require.Error(t, env.DB.Exec(`UPDATE users SET username = ? WHERE user_uuid = ?`, adaMail, eve).Error, "the database refuses it too")
	require.Error(t, env.DB.Exec(`UPDATE users SET username = ?, email = NULL WHERE user_uuid = ?`, addr("nobody"), eve).Error, "no email is not a pass")

	status, raw = put(ada, map[string]any{"username": adaMail, "status": "active"})
	require.Equal(t, http.StatusOK, status, raw)
	_, err := env.Login(admin.ConsoleClientID, adaMail, password)
	require.NoError(t, err)

	// The console sends the old username along with the new email.
	status, raw = put(ada, map[string]any{"username": adaMail, "email": addr("ada2"), "status": "active"})
	require.Equal(t, http.StatusOK, status, raw)
	assert.Equal(t, addr("ada2"), username(ada))
	status, raw = put(ada, map[string]any{"username": addr("ada2"), "email": "", "status": "active"})
	require.Equal(t, http.StatusBadRequest, status, raw)

	// The self-service email change moves it as well, and leaves a plain name.
	repo := user.NewUserRepository(env.DB)
	require.NoError(t, repo.UpdateEmail(context.Background(), uuid.MustParse(ada), addr("ada3")))
	assert.Equal(t, addr("ada3"), username(ada))
	require.NoError(t, repo.UpdateEmail(context.Background(), uuid.MustParse(eve), addr("eve2")))
	assert.Equal(t, eveName, username(eve))
}
