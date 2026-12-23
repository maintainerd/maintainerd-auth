package authn

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The reset-email send is dispatched off the request path in production. Run it
// inline for the rest of the suite so the existing assertions on email.SendEmail
// stay deterministic (a goroutine that outlives the test would race the
// assertion, or worse, call t.Errorf after the test finished). The timing tests
// below restore the real dispatcher for the cases that are actually about it.
func init() {
	forgotPasswordDispatch = func(fn func()) { fn() }
	// The floor is asserted by the timing tests, which set it themselves; the
	// rest of the suite (forgot password and magic link) should not sleep.
	forgotPasswordMinDuration = 0
}

func withRealForgotPasswordDispatch(t *testing.T) {
	t.Helper()
	orig := forgotPasswordDispatch
	t.Cleanup(func() { forgotPasswordDispatch = orig })
	forgotPasswordDispatch = func(fn func()) { go fn() }
}

func withForgotPasswordFloor(t *testing.T, d time.Duration) {
	t.Helper()
	orig := forgotPasswordMinDuration
	t.Cleanup(func() { forgotPasswordMinDuration = orig })
	forgotPasswordMinDuration = d
}

// A generic response body is worthless if the response TIME still says whether
// the address exists. An unknown address used to return the moment the lookup
// missed; a known one first revoked tokens, inserted a row, rendered a template
// and blocked on SMTP.
func TestForgotPasswordService_SendPasswordResetEmail_TimingDoesNotRevealExistence(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")

	origAppPublicHostname := config.AppPublicHostname
	origConsoleHostname := config.AppFrontendConsoleHostname
	t.Cleanup(func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origConsoleHostname
	})
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	withRealForgotPasswordDispatch(t)
	withForgotPasswordFloor(t, 200*time.Millisecond)

	// The floor's clock is faked (TST-027 case 2): every request "took" 30 ms of
	// work, so each path must sleep exactly the rest of the floor. No wall time
	// is measured, so the test cannot flake under -race or a busy runner.
	const worked = 30 * time.Millisecond
	var mu sync.Mutex
	var slept []time.Duration
	origSince, origSleep := forgotPasswordSince, forgotPasswordSleep
	t.Cleanup(func() { forgotPasswordSince, forgotPasswordSleep = origSince, origSleep })
	forgotPasswordSince = func(time.Time) time.Duration { return worked }
	forgotPasswordSleep = func(d time.Duration) { mu.Lock(); slept = append(slept, d); mu.Unlock() }

	// SMTP blocks until released: the known-address path must answer while the
	// send is still in flight (blocking on it was the enumeration oracle).
	release, sent := make(chan struct{}), make(chan struct{})
	origSendEmail := email.SendEmail
	t.Cleanup(func() { email.SendEmail = origSendEmail })
	email.SendEmail = func(_ context.Context, _ *email.Mailer, _ email.SendEmailParams) error {
		<-release
		close(sent)
		return nil
	}

	newService := func(t *testing.T, user *User) ForgotPasswordService {
		t.Helper()
		gormDB, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		return NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: &mockUserRepo{findByEmailFn: func(string) (*User, error) { return user, nil }}, UserTokenRepo: &mockUserTokenRepo{findByUserIDAndTokenTypeFn: func(int64, string) ([]UserToken, error) { return nil, nil }}, ClientRepo: &mockClientRepo{findSystemFn: func() (*Client, error) { return buildActiveClient(), nil }}, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{findByNameFn: func(string) (*branding.EmailTemplate, error) {
			return &branding.EmailTemplate{Subject: "Reset", BodyHTML: `<a href="{{.ResetURL}}">R</a>`}, nil
		}}, Mailer: nil})
	}

	_, err := newService(t, nil).SendPasswordResetEmail(context.Background(), "nobody@example.com", nil, nil, true)
	require.NoError(t, err)
	assert.Equal(t, []time.Duration{forgotPasswordMinDuration - worked}, slept,
		"the unknown-address path is padded to the floor, not returned early")

	slept = nil
	hit := &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}
	answered := make(chan error, 1)
	go func() {
		_, err := newService(t, hit).SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
		answered <- err
	}()
	select {
	case err := <-answered:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the known-address path blocked on SMTP: that delay is the enumeration oracle")
	}
	select {
	case <-sent:
		t.Fatal("the response must not wait for the send")
	default:
	}
	mu.Lock()
	assert.Equal(t, []time.Duration{forgotPasswordMinDuration - worked}, slept,
		"the known-address path is padded to the same floor: the two paths are not separable by time")
	mu.Unlock()
	close(release)
	<-sent // let the detached send finish before the SendEmail stub is restored
}

// Delivery failures are logged, never surfaced — moving the send off the request
// path must not change that.
func TestForgotPasswordService_SendPasswordResetEmail_AsyncSendFailureStillSucceeds(t *testing.T) {
	_ = os.Setenv("HMAC_SECRET_KEY", "test-secret-key-for-hmac")

	origAppPublicHostname := config.AppPublicHostname
	origConsoleHostname := config.AppFrontendConsoleHostname
	t.Cleanup(func() {
		config.AppPublicHostname = origAppPublicHostname
		config.AppFrontendConsoleHostname = origConsoleHostname
	})
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendConsoleHostname = "https://auth.example.com"

	withForgotPasswordFloor(t, 0)

	origSendEmail := email.SendEmail
	t.Cleanup(func() { email.SendEmail = origSendEmail })
	email.SendEmail = func(context.Context, *email.Mailer, email.SendEmailParams) error {
		return errors.New("smtp failure")
	}

	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	svc := NewForgotPasswordService(ForgotPasswordServiceDeps{DB: gormDB, UserRepo: &mockUserRepo{findByEmailFn: func(string) (*User, error) {
		return &User{UserID: 1, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
	}}, UserTokenRepo: &mockUserTokenRepo{findByUserIDAndTokenTypeFn: func(int64, string) ([]UserToken, error) { return nil, nil }}, ClientRepo: &mockClientRepo{findSystemFn: func() (*Client, error) { return buildActiveClient(), nil }}, Tenants: nil, EmailTemplateRepo: &mockEmailTemplateRepo{findByNameFn: func(string) (*branding.EmailTemplate, error) {
		return &branding.EmailTemplate{Subject: "Reset", BodyHTML: `<a href="{{.ResetURL}}">R</a>`}, nil
	}}, Mailer: nil})

	resp, err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", nil, nil, true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Success)
}
