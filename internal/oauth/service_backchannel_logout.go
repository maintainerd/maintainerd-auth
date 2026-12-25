package oauth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
)

// BackchannelLogoutNotifier tells every relying party in a session that the
// session has ended (OpenID Connect Back-Channel Logout 1.0).
//
// This is what makes "log out of one app, log out of all of them in this
// browser" work. Cookies cannot do it: every auth cookie is __Host- prefixed
// and therefore host-only, so no logout response can clear another app's
// cookie. The authorization server has to tell each RP out-of-band instead.
//
// Scope is per-SESSION: the relying parties notified are the ones that session
// actually authenticated to (they hold a code or refresh token minted from it),
// never every client in the tenant. Other browsers and devices are untouched
// unless the caller ends all of the user's sessions.
//
// Best-effort and non-blocking for the caller: a slow or dead RP must not stall
// the user's logout.
type BackchannelLogoutNotifier interface {
	// SessionEnded notifies the relying parties of one browser session.
	SessionEnded(ctx context.Context, sessionUUID uuid.UUID)
	// UserSessionsEnded notifies the relying parties of every session of the
	// user ("sign out everywhere", a credential change, an account disable).
	UserSessionsEnded(ctx context.Context, userID int64)
}

type backchannelLogoutNotifier struct {
	participants SessionParticipantRepository
	clients      LogoutClientReader
	identities   UserIdentityRepository
	client       *http.Client
}

// LogoutClientReader answers which of a session's clients can be told it ended.
// client.ClientService satisfies it.
type LogoutClientReader interface {
	// BackchannelLogoutTargets keeps, of clientIDs, the live active clients that
	// registered a back-channel logout URI.
	BackchannelLogoutTargets(ctx context.Context, clientIDs []int64) ([]shared.ClientLogoutTarget, error)
}

// NewBackchannelLogoutNotifier builds a notifier with a short per-RP timeout.
// participants lists the clients a session minted credentials for, clients
// says which of them registered a logout URI, and identities resolves the
// per-client `sub` each RP knows the user by.
func NewBackchannelLogoutNotifier(participants SessionParticipantRepository, clients LogoutClientReader, identities UserIdentityRepository) BackchannelLogoutNotifier {
	transport := security.NewTransport()
	// The same SSRF guard as client jwks_uri fetches: dial only a validated,
	// non-internal address, and never through an environment proxy.
	transport.DialContext = clientJWKSResolveAndValidate
	transport.Proxy = nil
	return &backchannelLogoutNotifier{
		participants: participants,
		clients:      clients,
		identities:   identities,
		client: &http.Client{
			Timeout:   5 * time.Second,
			Transport: transport,
			// A redirect could bounce the POST to an internal host; RPs get one hop.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// backchannelTarget is one relying party to notify about one session.
type backchannelTarget struct {
	ClientID             int64     `gorm:"column:client_id"`
	UserID               int64     `gorm:"column:user_id"`
	SessionUUID          uuid.UUID `gorm:"column:user_session_uuid"`
	Identifier           string    `gorm:"column:identifier"`
	BackchannelLogoutURI string    `gorm:"column:backchannel_logout_uri"`
}

func (n *backchannelLogoutNotifier) SessionEnded(ctx context.Context, sessionUUID uuid.UUID) {
	n.notify(ctx, func(ctx context.Context) ([]SessionParticipant, error) {
		return n.participants.FindBySession(ctx, sessionUUID)
	})
}

func (n *backchannelLogoutNotifier) UserSessionsEnded(ctx context.Context, userID int64) {
	n.notify(ctx, func(ctx context.Context) ([]SessionParticipant, error) {
		return n.participants.FindByUser(ctx, userID)
	})
}

// targets pairs each participant with its client's logout registration: the
// relying parties a session authenticated to that have a registered back-channel
// logout URI and are still active.
func (n *backchannelLogoutNotifier) targets(ctx context.Context, participants []SessionParticipant) ([]backchannelTarget, error) {
	if len(participants) == 0 || n.clients == nil {
		return nil, nil
	}
	ids := make([]int64, 0, len(participants))
	seen := map[int64]struct{}{}
	for _, p := range participants {
		if _, ok := seen[p.ClientID]; !ok {
			seen[p.ClientID] = struct{}{}
			ids = append(ids, p.ClientID)
		}
	}
	clients, err := n.clients.BackchannelLogoutTargets(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]shared.ClientLogoutTarget, len(clients))
	for _, c := range clients {
		byID[c.ClientID] = c
	}
	var out []backchannelTarget
	for _, p := range participants {
		if c, ok := byID[p.ClientID]; ok {
			out = append(out, backchannelTarget{
				ClientID: p.ClientID, UserID: p.UserID, SessionUUID: p.SessionUUID,
				Identifier: c.Identifier, BackchannelLogoutURI: c.LogoutURI,
			})
		}
	}
	return out, nil
}

func (n *backchannelLogoutNotifier) notify(ctx context.Context, find func(context.Context) ([]SessionParticipant, error)) {
	ctx, span := tracer.Start(ctx, "oauth.backchannel_logout.notify")
	defer span.End()

	if n == nil || n.participants == nil {
		return
	}
	participants, err := find(ctx)
	var targets []backchannelTarget
	if err == nil {
		targets, err = n.targets(ctx, participants)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "backchannel target lookup failed")
		return
	}
	if len(targets) == 0 {
		return
	}

	issuer := strings.TrimRight(config.AppPublicHostname, "/")

	// Detached from the request context on purpose: the user's logout response
	// should not wait on third-party endpoints, and cancelling it when the
	// response is written would abort deliveries mid-flight. The subject lookup
	// below keeps the trace parent but not the request's cancellation.
	// A caller's transaction is gone by then too, so it is dropped as well.
	ctx = database.WithoutTx(context.WithoutCancel(ctx))
	go func() {
		var wg sync.WaitGroup
		for _, target := range targets {
			if !isDeliverableLogoutURI(target.BackchannelLogoutURI) {
				slog.WarnContext(ctx, "backchannel logout: skipping non-deliverable uri",
					"client_id", target.Identifier, "uri", target.BackchannelLogoutURI)
				continue
			}

			wg.Add(1)
			go func(t backchannelTarget) {
				defer wg.Done()

				token, err := n.logoutToken(ctx, issuer, t)
				if err != nil {
					slog.ErrorContext(ctx, "backchannel logout: token minting failed",
						"client_id", t.Identifier, "error", err)
					return
				}
				n.deliverWithRetry(t, token)
			}(target)
		}
		wg.Wait()
	}()
}

// logoutToken mints one token per RP: `aud` is that client and `sub` is the
// per-client subject it knows the user by, so tokens are not interchangeable
// between relying parties and match the sub in their ID tokens.
func (n *backchannelLogoutNotifier) logoutToken(ctx context.Context, issuer string, t backchannelTarget) (string, error) {
	if n.identities == nil {
		return "", errors.New("no identity repository to resolve the subject")
	}
	sub, err := resolveUserSub(ctx, n.identities, t.UserID, t.ClientID)
	if err != nil {
		return "", err
	}
	return jwt.GenerateLogoutToken(issuer, t.Identifier, sub, t.SessionUUID.String())
}

// backchannelRetryDelays is the wait before each retry of a delivery that
// failed transiently (network error, 5xx, 429). Back-Channel Logout §2.8 lets
// the OP retry; three tries over ~40 s ride out an RP restart or a blip while
// the logout token is still valid. Package var so tests can shorten it.
var backchannelRetryDelays = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}

// deliverWithRetry delivers, retrying transient failures. A 4xx other than 429
// is the RP rejecting the token, which a retry cannot fix.
//
// shortcut: retries live in this goroutine, so a process restart drops a
// pending retry; move to a durable outbox if RPs need delivery across restarts.
func (n *backchannelLogoutNotifier) deliverWithRetry(target backchannelTarget, token string) {
	for attempt := 0; ; attempt++ {
		if !n.deliver(target, token) {
			return
		}
		if attempt >= len(backchannelRetryDelays) {
			slog.Error("backchannel logout: giving up after retries", "client_id", target.Identifier)
			return
		}
		time.Sleep(backchannelRetryDelays[attempt])
	}
}

// deliver POSTs the logout token as application/x-www-form-urlencoded, per
// §2.5, and reports whether the failure is worth a retry.
func (n *backchannelLogoutNotifier) deliver(target backchannelTarget, token string) (retry bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	form := url.Values{}
	form.Set("logout_token", token)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.BackchannelLogoutURI,
		strings.NewReader(form.Encode()))
	if err != nil {
		slog.Error("backchannel logout: request build failed",
			"client_id", target.Identifier, "error", err)
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cache-Control", "no-store")

	resp, err := n.client.Do(req)
	if err != nil {
		slog.Warn("backchannel logout: delivery failed",
			"client_id", target.Identifier, "error", err)
		return true
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.Warn("backchannel logout: relying party rejected the token",
			"client_id", target.Identifier, "status", resp.StatusCode)
		return resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
	}
	slog.Info("backchannel logout delivered", "client_id", target.Identifier)
	return false
}

// isDeliverableLogoutURI keeps the fan-out from being used as an SSRF primitive.
// The URI is operator-configured, but it is still attacker-influenced if the
// console is compromised, so require an absolute https URL with a host.
func isDeliverableLogoutURI(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Host == "" {
		return false
	}
	// http is permitted only for loopback, so local development still works.
	switch u.Scheme {
	case "https":
		return true
	case "http":
		host := u.Hostname()
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	default:
		return false
	}
}
