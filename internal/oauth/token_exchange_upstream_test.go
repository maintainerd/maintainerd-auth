package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubUpstreamExchanger struct {
	got UpstreamTokenExchangeInput
	err error
}

func (s *stubUpstreamExchanger) ExchangeUpstreamToken(_ context.Context, in UpstreamTokenExchangeInput) (*UpstreamTokenExchangeResult, error) {
	s.got = in
	if s.err != nil {
		return nil, s.err
	}
	return &UpstreamTokenExchangeResult{AccessToken: "ours", ExpiresIn: 300}, nil
}

// IDP-029: RFC 8693 with subject_issuer hands an authenticated client's
// upstream token to the idp domain, and maps its refusals to OAuth errors.
func TestOAuthTokenExchangeService_SubjectIssuer(t *testing.T) {
	stub := &stubUpstreamExchanger{}
	SetUpstreamTokenExchanger(stub)
	t.Cleanup(func() { SetUpstreamTokenExchanger(nil) })

	exchange := func(t *testing.T, req OAuthTokenExchangeRequestDTO) (*OAuthTokenExchangeResponseDTO, *apperror.OAuthError) {
		t.Helper()
		db, mock := newMockDB(t)
		expectTokenExchangeClientLookup(mock)
		svc := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{})
		req.SubjectIssuer = "google-idp"
		req.SubjectToken = "upstream-at"
		if req.SubjectTokenType == "" {
			req.SubjectTokenType = tokenTypeAccessToken
		}
		return svc.Exchange(context.Background(), req, OAuthClientCredentials{ClientID: "my-client"})
	}

	t.Run("the upstream token is exchanged for our access token", func(t *testing.T) {
		res, oerr := exchange(t, OAuthTokenExchangeRequestDTO{Audience: "https://api.internal"})
		require.Nil(t, oerr)
		assert.Equal(t, "ours", res.AccessToken)
		assert.Equal(t, tokenTypeAccessToken, res.IssuedTokenType)
		assert.Equal(t, "Bearer", res.TokenType)
		assert.Equal(t, UpstreamTokenExchangeInput{
			ProviderIdentifier: "google-idp", SubjectToken: "upstream-at", SubjectTokenType: tokenTypeAccessToken,
			ClientID: "my-client", Audience: "https://api.internal",
		}, stub.got)
	})

	t.Run("refusals map to OAuth errors", func(t *testing.T) {
		for err, code := range map[error]string{
			apperror.NewForbidden("not allowed"):     "unauthorized_client",
			apperror.NewUnauthorized("bad token"):    "invalid_grant",
			apperror.NewNotFound("no such idp"):      "invalid_request",
			apperror.NewInternal("boom", nil):        "server_error",
			apperror.NewConflict("link required"):    "invalid_grant",
			apperror.NewValidation("bad token type"): "invalid_request",
		} {
			stub.err = err
			_, oerr := exchange(t, OAuthTokenExchangeRequestDTO{})
			require.NotNil(t, oerr)
			assert.Equal(t, code, oerr.Code, err.Error())
		}
		stub.err = nil
	})

	t.Run("delegation, other issued types and refresh tokens are refused", func(t *testing.T) {
		for _, req := range []OAuthTokenExchangeRequestDTO{
			{ActorToken: "a", ActorTokenType: tokenTypeAccessToken},
			{RequestedTokenType: tokenTypeIDTokenURI},
			{SubjectTokenType: tokenTypeRefreshTokenURI},
		} {
			_, oerr := exchange(t, req)
			require.NotNil(t, oerr)
			assert.Equal(t, "invalid_request", oerr.Code)
		}
	})

	t.Run("without an exchanger subject_issuer is refused", func(t *testing.T) {
		SetUpstreamTokenExchanger(nil)
		t.Cleanup(func() { SetUpstreamTokenExchanger(stub) })
		_, oerr := exchange(t, OAuthTokenExchangeRequestDTO{})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})
}

// The handler passes subject_issuer through and never routes such a request to
// workload identity federation, even for a JWT subject token.
func TestOAuthTokenExchangeHandler_SubjectIssuer(t *testing.T) {
	prev := workloadIdentityExchanger
	SetWorkloadIdentityExchanger(failingWIF{t})
	t.Cleanup(func() { SetWorkloadIdentityExchanger(prev) })
	var got OAuthTokenExchangeRequestDTO
	svc := &mockOAuthTokenExchangeService{
		exchangeFn: func(_ context.Context, req OAuthTokenExchangeRequestDTO, _ OAuthClientCredentials) (*OAuthTokenExchangeResponseDTO, *apperror.OAuthError) {
			got = req
			return &OAuthTokenExchangeResponseDTO{AccessToken: "ours"}, nil
		},
	}
	r := formPost(t, "/oauth/token", url.Values{
		"client_id": {"app"}, "subject_token": {"a.b.c"}, "subject_token_type": {subjectTokenTypeJWT}, "subject_issuer": {"google-idp"},
	})
	w := httptest.NewRecorder()
	NewOAuthTokenExchangeHandler(svc).Exchange(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "google-idp", got.SubjectIssuer)
}

type failingWIF struct{ t *testing.T }

func (f failingWIF) ExchangeWorkloadToken(context.Context, WorkloadTokenExchangeInput) (*WorkloadTokenExchangeResult, *apperror.OAuthError) {
	f.t.Error("a subject_issuer request must not reach workload identity federation")
	return nil, nil
}
