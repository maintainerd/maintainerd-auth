package idp

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rfc7636Verifier is the RFC 7636 Appendix B verifier for acsTestCodeChallenge.
const rfc7636Verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

// TestHandleSAMLResponse_SuccessIssuesABoundOneTimeCode (TST-003 success path
// and case 15): a valid signed Response for a known identity is accepted, the
// ACS redirects to the client's registered redirect URI with a one-time code,
// and that code is redeemed once, only by the client and PKCE verifier the
// flow started with. The user resolved is the identity's own user.
func TestHandleSAMLResponse_SuccessIssuesABoundOneTimeCode(t *testing.T) {
	initTestJWTKeysService(t)
	f := newACSFixture(t)
	var lookedUp []string
	f.svc.userIdentityRepo = &mockFederationUserIdentityRepo{
		findByIDPAndSubFn: func(tid, idpID int64, sub string) (*UserIdentity, error) {
			assert.Equal(t, tenantID, tid)
			assert.Equal(t, int64(9), idpID)
			lookedUp = append(lookedUp, sub)
			return &UserIdentity{UserIdentityID: 3, UserID: 42, TenantID: tenantID, Sub: sub}, nil
		},
	}
	var usersRead []any
	f.svc.userRepo = &mockUserRepo{findByIDFn: func(id any, _ ...string) (*User, error) {
		usersRead = append(usersRead, id)
		return &User{UserID: 42, UserUUID: uuid.New(), TenantID: tenantID, Status: "active"}, nil
	}}
	f.svc.minter = testMinter
	f.dbMock.ExpectBegin()
	f.dbMock.ExpectExec(`UPDATE "user_identities"`).WillReturnResult(sqlmock.NewResult(0, 1))
	f.dbMock.ExpectCommit()

	rs, err := newSAMLRelayState(acsTestProviderID, "app", acsTestRedirect, acsTestRequestID, acsTestCodeChallenge)
	require.NoError(t, err)
	form := url.Values{"SAMLResponse": {base64.StdEncoding.EncodeToString(f.signedResponse(t, f.validOpts()))}, "RelayState": {rs}}
	req := httptest.NewRequest(http.MethodPost, f.acsURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, req.ParseForm())

	res, err := f.svc.HandleSAMLResponse(context.Background(), postedSAMLResponse(t, req), rs)
	require.NoError(t, err)
	require.NotEmpty(t, res.Code)
	assert.Equal(t, acsTestRedirect+"?code="+res.Code, res.RedirectURI)
	assert.False(t, res.IsNew)
	assert.Equal(t, []string{acsTestNameID}, lookedUp)
	assert.NoError(t, f.dbMock.ExpectationsWereMet())

	acsClients := f.svc.clientRepo.(*mockClientRepo)
	f.svc.clientRepo = &mockClientRepo{
		findRedirectURIsFn: acsClients.findRedirectURIsFn,
		findByClientIDAndIdentityProviderFn: func(clientID, provider string) (*Client, error) {
			assert.Equal(t, "app", clientID)
			assert.Equal(t, acsTestProviderID, provider)
			return federationClient(), nil
		},
	}
	exchange := func(clientID, verifier string) error {
		_, err := f.svc.ExchangeSAMLCode(context.Background(), SAMLExchangeInput{Code: res.Code, ClientID: clientID, CodeVerifier: verifier})
		return err
	}
	tokens, err := f.svc.ExchangeSAMLCode(context.Background(), SAMLExchangeInput{Code: res.Code, ClientID: "app", CodeVerifier: rfc7636Verifier})
	require.NoError(t, err)
	assert.NotEmpty(t, tokens.AccessToken)
	assert.Equal(t, int64(42), usersRead[len(usersRead)-1], "the code redeems the identity's own user")
	assert.Error(t, exchange("app", rfc7636Verifier), "the code is single-use")

	res2, err := f.svc.HandleSAMLResponse(context.Background(), postedSAMLResponse(t, req), rs)
	require.Error(t, err, "the RelayState is single-use too")
	assert.Nil(t, res2)

	// A second sign-in's code cannot be taken by another client or without the
	// verifier, and a refused attempt burns it.
	f.dbMock.ExpectBegin()
	f.dbMock.ExpectExec(`UPDATE "user_identities"`).WillReturnResult(sqlmock.NewResult(0, 1))
	f.dbMock.ExpectCommit()
	rs3, err := newSAMLRelayState(acsTestProviderID, "app", acsTestRedirect, acsTestRequestID, acsTestCodeChallenge)
	require.NoError(t, err)
	form.Set("RelayState", rs3)
	req3 := httptest.NewRequest(http.MethodPost, f.acsURL, strings.NewReader(form.Encode()))
	req3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, req3.ParseForm())
	res3, err := f.svc.HandleSAMLResponse(context.Background(), postedSAMLResponse(t, req3), rs3)
	require.NoError(t, err)
	res.Code = res3.Code
	assert.Error(t, exchange("other-app", rfc7636Verifier), "issued to another client")
	assert.Error(t, exchange("app", rfc7636Verifier), "the refused attempt burned the code")
}
