package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-021: the back-channel logout sender existed but nothing called it. A
// session's end now notifies the relying parties that session authenticated
// to, each with its own aud and per-client sub.
func TestBackchannelLogout_SessionEndedNotifiesItsRelyingParties(t *testing.T) {
	initTestJWTKeysService(t)
	got := make(chan string, 1)
	rp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got <- r.PostFormValue("logout_token")
	}))
	defer rp.Close()

	sid := uuid.New()
	db, mock := newMockDB(t)
	mock.ExpectQuery(`FROM oauth_refresh_tokens WHERE user_session_uuid`).
		WillReturnRows(sqlmock.NewRows([]string{"client_id", "user_id", "user_session_uuid", "identifier", "backchannel_logout_uri"}).
			AddRow(int64(10), int64(1), sid, "rp-client", rp.URL+"/logout"))
	n := NewBackchannelLogoutNotifier(db, reachableIdentity())

	n.SessionEnded(context.Background(), sid)

	select {
	case token := <-got:
		claims, err := jwt.ValidateTokenWithContext(context.Background(), token)
		require.NoError(t, err)
		assert.Equal(t, "sub-1", claims["sub"])
		assert.Equal(t, sid.String(), claims["sid"])
		aud, _ := claims["aud"].(string)
		if aud == "" {
			auds, _ := claims["aud"].([]any)
			require.Len(t, auds, 1)
			aud, _ = auds[0].(string)
		}
		assert.Equal(t, "rp-client", aud)
	case <-time.After(5 * time.Second):
		t.Fatal("the relying party was never notified")
	}
}
