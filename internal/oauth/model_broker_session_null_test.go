package oauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

// DAT-002 item 6: chk_oauth_broker_sessions_purpose_shape requires
// app_redirect_uri IS NULL on link rows, so the model must write NULL, not an empty string.
func TestBrokerSessionLinkRow_WritesNullAppRedirectURI(t *testing.T) {
	db, _ := newMockDB(t)
	sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return tx.Create(&OAuthBrokerSession{Purpose: BrokerPurposeLink, IdpState: "s", IdpPKCEVerifier: "v", IdentityProviderIdentifier: "idp"})
	})
	assert.Contains(t, sql, "app_redirect_uri")
	assert.NotContains(t, sql, "''", "link rows must write NULL, not an empty string: %s", sql)
}
