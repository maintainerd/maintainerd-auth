package mfa

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// errPasskeysNeedDomain answers every passkey step on an installation that is
// reached by an IP address or a bare host name (PLT-071).
var errPasskeysNeedDomain = apperror.NewValidation("Passkeys need a domain name. This installation is reached by an address where browsers do not offer them.")

const webAuthnSessionPrefix = "webauthn:session:"
const webAuthnSessionTTL = 5 * time.Minute

var (
	beginWebAuthnRegistration = func(wa *webauthn.WebAuthn, user webauthn.User) (*protocol.CredentialCreation, *webauthn.SessionData, error) {
		return wa.BeginRegistration(user)
	}
	createWebAuthnCredential = func(wa *webauthn.WebAuthn, user webauthn.User, session webauthn.SessionData, response *protocol.ParsedCredentialCreationData) (*webauthn.Credential, error) {
		return wa.CreateCredential(user, session, response)
	}
	beginWebAuthnLogin = func(wa *webauthn.WebAuthn, user webauthn.User) (*protocol.CredentialAssertion, *webauthn.SessionData, error) {
		return wa.BeginLogin(user)
	}
	validateWebAuthnLogin = func(wa *webauthn.WebAuthn, user webauthn.User, session webauthn.SessionData, response *protocol.ParsedCredentialAssertionData) (*webauthn.Credential, error) {
		return wa.ValidateLogin(user, session, response)
	}
)

// WebAuthnService handles FIDO2 / WebAuthn passkey registration and authentication.
type WebAuthnService interface {
	// BeginRegistration initiates a credential registration ceremony.
	BeginRegistration(ctx context.Context, userID int64) (*protocol.CredentialCreation, error)
	// FinishRegistration completes registration, persists the credential, and
	// enables WebAuthn on the user.
	FinishRegistration(ctx context.Context, userID int64, credName string, response *protocol.ParsedCredentialCreationData) (*UserMFAWebAuthnCredential, error)
	// BeginAuthentication initiates a credential assertion ceremony.
	BeginAuthentication(ctx context.Context, userID int64) (*protocol.CredentialAssertion, error)
	// FinishAuthentication verifies the assertion and updates the sign counter.
	FinishAuthentication(ctx context.Context, userID int64, response *protocol.ParsedCredentialAssertionData) (*UserMFAWebAuthnCredential, error)
	// DeleteCredential removes a single registered credential.
	DeleteCredential(ctx context.Context, credentialUUIDStr string, userID int64) error
	// DownloadCredential returns a downloadable representation of a credential.
	DownloadCredential(ctx context.Context, credentialUUIDStr string, userID int64) (*WebAuthnCredentialDownloadDTO, error)
}

type webAuthnService struct {
	db                  *gorm.DB
	wa                  *webauthn.WebAuthn
	passkeysOff         bool // the address has no domain name (PLT-071)
	rpID                string
	users               UserAccounts
	mfaWebAuthnCredRepo UserMFAWebAuthnCredentialRepository
	sessionStore        cache.WebAuthnSessionStore
	challengeRepo       WebAuthnChallengeRepository
	authEventService    authevent.AuthEventService
	mailer              *email.Mailer // nil → notice template read from the database
}

// NewWebAuthnService constructs a WebAuthnService.
func NewWebAuthnService(
	db *gorm.DB,
	users UserAccounts,
	mfaWebAuthnCredRepo UserMFAWebAuthnCredentialRepository,
	sessionStore cache.WebAuthnSessionStore,
	authEventService authevent.AuthEventService,
	challengeRepo WebAuthnChallengeRepository,
	mailer *email.Mailer,
) (WebAuthnService, error) {
	rpID := rpIDFromHostname(config.AppPublicHostname)
	if overrideID := config.GetEnvOrDefault("WEBAUTHN_RP_ID", ""); overrideID != "" {
		rpID = overrideID
	}
	// This instance is used ONLY to start ceremonies (BeginRegistration/BeginLogin),
	// which don't validate origins. Real origin validation happens per-request in
	// waForOrigin (any origin under the RP ID — see there), so no static origin list is
	// needed; RPOrigins just needs one entry for webauthn.New to initialize. (This is
	// why WEBAUTHN_EXTRA_ORIGINS was removed — it was no longer consulted.)
	rpOrigins := []string{config.AppPublicHostname}

	if challengeRepo == nil {
		return nil, fmt.Errorf("webauthn service requires a non-nil challenge repository")
	}

	// Browsers offer passkeys only under a domain name (or localhost). Under an IP
	// address or a bare host name the rest of the product works, so start without them.
	var wa *webauthn.WebAuthn
	passkeysOff := lacksDomain(rpID)
	if passkeysOff {
		slog.WarnContext(context.Background(), "passkeys are off: they need a domain name or localhost; set WEBAUTHN_RP_ID", "rp_id", rpID)
	} else {
		var err error
		if wa, err = webauthn.New(&webauthn.Config{
			RPDisplayName: "maintainerd",
			RPID:          rpID,
			RPOrigins:     rpOrigins,
		}); err != nil {
			return nil, fmt.Errorf("webauthn init: %w", err)
		}
	}

	return &webAuthnService{
		db:                  db,
		wa:                  wa,
		passkeysOff:         passkeysOff,
		rpID:                rpID,
		users:               users,
		mfaWebAuthnCredRepo: mfaWebAuthnCredRepo,
		sessionStore:        sessionStore,
		challengeRepo:       challengeRepo,
		authEventService:    authEventService,
		mailer:              mailer,
	}, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// webauthn.User adapter
// ──────────────────────────────────────────────────────────────────────────────

// webAuthnUser wraps User + its stored credentials to satisfy the
// webauthn.User interface.
type webAuthnUser struct {
	user  *shared.UserAccount
	creds []webauthn.Credential
}

func (u *webAuthnUser) WebAuthnID() []byte                         { return []byte(fmt.Sprintf("%d", u.user.UserID)) }
func (u *webAuthnUser) WebAuthnName() string                       { return u.user.Email }
func (u *webAuthnUser) WebAuthnDisplayName() string                { return u.user.Email }
func (u *webAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// ──────────────────────────────────────────────────────────────────────────────
// Registration
// ──────────────────────────────────────────────────────────────────────────────

func (s *webAuthnService) BeginRegistration(ctx context.Context, userID int64) (*protocol.CredentialCreation, error) {
	ctx, span := tracer.Start(ctx, "webauthn.begin_registration")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	wu, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	if s.passkeysOff {
		return nil, errPasskeysNeedDomain
	}
	creation, session, err := beginWebAuthnRegistration(s.wa, wu)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "begin registration failed")
		return nil, apperror.NewInternal("WebAuthn registration initiation failed", err)
	}

	if err := s.storeSession(ctx, userID, "reg", session); err != nil {
		return nil, err
	}

	uidCopy := userID
	if err := s.challengeRepo.Store(ctx, &WebAuthnChallenge{
		TenantID:  wu.user.TenantID,
		UserID:    &uidCopy,
		Challenge: session.Challenge,
		Operation: "registration",
		RPID:      s.rpID,
		ExpiresAt: time.Now().Add(webAuthnSessionTTL),
	}); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to store challenge", err)
	}

	span.SetStatus(codes.Ok, "")
	return creation, nil
}

func (s *webAuthnService) FinishRegistration(ctx context.Context, userID int64, credName string, response *protocol.ParsedCredentialCreationData) (*UserMFAWebAuthnCredential, error) {
	ctx, span := tracer.Start(ctx, "webauthn.finish_registration")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	wu, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	session, err := s.loadSession(ctx, userID, "reg")
	if err != nil {
		return nil, err
	}

	if err := s.challengeRepo.Consume(ctx, session.Challenge, "registration"); err != nil {
		return nil, apperror.NewValidation("WebAuthn challenge invalid, expired, or already used")
	}

	// Validate against the ceremony's actual origin (tenant subdomains are dynamic).
	wa, err := s.waForOrigin(response.Response.CollectedClientData.Origin)
	if err != nil {
		return nil, err
	}
	cred, err := createWebAuthnCredential(wa, wu, *session, response)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "credential creation failed")
		return nil, apperror.NewValidation(fmt.Sprintf("WebAuthn registration failed: %s", err.Error()))
	}

	name := credName
	if strings.TrimSpace(name) == "" {
		name = "Security Key"
	}

	storedCred := &UserMFAWebAuthnCredential{
		UserID:                   userID,
		CredentialKeyID:          base64.RawURLEncoding.EncodeToString(cred.ID),
		PublicKey:                cred.PublicKey,
		SignCount:                int64(cred.Authenticator.SignCount),
		Transport:                transportArray(cred.Transport),
		IsBackupEligible:         cred.Flags.BackupEligible,
		IsBackupActive:           cred.Flags.BackupState,
		IsDiscoverableCredential: cred.Flags.BackupEligible,
		Name:                     name,
	}

	if err := s.mfaWebAuthnCredRepo.CreateCredential(ctx, storedCred); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to persist WebAuthn credential", err)
	}

	// The sync_webauthn_flag trigger also maintains these on the credential
	// INSERT above; this explicit write is a belt-and-suspenders on the same values.
	now := time.Now()
	if err := s.users.UpdateByID(ctx, userID, map[string]any{
		"is_webauthn_enabled":   true,
		"first_mfa_enrolled_at": now,
	}); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to update user WebAuthn state", err)
	}

	if err := s.deleteSession(ctx, userID, "reg"); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to clear WebAuthn registration session", err)
	}

	var tenantID int64
	if wu != nil && wu.user != nil {
		tenantID = wu.user.TenantID
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeMFAEnrolled,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("WebAuthn credential registered"),
	})
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFAEnabled)

	span.SetStatus(codes.Ok, "")
	return storedCred, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Authentication
// ──────────────────────────────────────────────────────────────────────────────

func (s *webAuthnService) BeginAuthentication(ctx context.Context, userID int64) (*protocol.CredentialAssertion, error) {
	ctx, span := tracer.Start(ctx, "webauthn.begin_authentication")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	wu, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	// The library refuses an assertion with no credentials; that is the account's
	// own state (a client error), not a server fault.
	if len(wu.creds) == 0 {
		return nil, apperror.NewValidation("No passkey is registered for this account")
	}

	if s.passkeysOff {
		return nil, errPasskeysNeedDomain
	}
	assertion, session, err := beginWebAuthnLogin(s.wa, wu)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "begin login failed")
		return nil, apperror.NewInternal("WebAuthn authentication initiation failed", err)
	}

	if err := s.storeSession(ctx, userID, "auth", session); err != nil {
		return nil, err
	}

	uidCopy := userID
	if err := s.challengeRepo.Store(ctx, &WebAuthnChallenge{
		TenantID:  wu.user.TenantID,
		UserID:    &uidCopy,
		Challenge: session.Challenge,
		Operation: "authentication",
		RPID:      s.rpID,
		ExpiresAt: time.Now().Add(webAuthnSessionTTL),
	}); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to store challenge", err)
	}

	span.SetStatus(codes.Ok, "")
	return assertion, nil
}

func (s *webAuthnService) FinishAuthentication(ctx context.Context, userID int64, response *protocol.ParsedCredentialAssertionData) (*UserMFAWebAuthnCredential, error) {
	ctx, span := tracer.Start(ctx, "webauthn.finish_authentication")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	wu, err := s.loadWebAuthnUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	session, err := s.loadSession(ctx, userID, "auth")
	if err != nil {
		return nil, err
	}

	if err := s.challengeRepo.Consume(ctx, session.Challenge, "authentication"); err != nil {
		return nil, apperror.NewUnauthorized("WebAuthn challenge invalid, expired, or already used")
	}

	// Validate against the ceremony's actual origin (tenant subdomains are dynamic).
	wa, err := s.waForOrigin(response.Response.CollectedClientData.Origin)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewUnauthorized("WebAuthn authentication failed")
	}
	cred, err := validateWebAuthnLogin(wa, wu, *session, response)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "login validation failed")
		return nil, apperror.NewUnauthorized("WebAuthn authentication failed")
	}

	// Update sign counter and last used timestamp.
	credKeyID := base64.RawURLEncoding.EncodeToString(cred.ID)
	stored, err := s.mfaWebAuthnCredRepo.FindByCredentialKeyID(ctx, credKeyID)
	if err != nil || stored == nil {
		return nil, apperror.NewInternal("credential not found after validation", err)
	}
	newSignCount := int64(cred.Authenticator.SignCount)
	if stored.SignCount > 0 && newSignCount <= stored.SignCount {
		span.SetStatus(codes.Error, "sign count regression")
		return nil, apperror.NewUnauthorized("WebAuthn authentication failed: sign count regression detected")
	}
	if err := s.mfaWebAuthnCredRepo.UpdateSignCount(ctx, stored.CredentialID, newSignCount); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to update WebAuthn sign count", err)
	}
	if err := s.mfaWebAuthnCredRepo.UpdateLastUsed(ctx, stored.CredentialID); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to update WebAuthn last-used timestamp", err)
	}

	if err := s.deleteSession(ctx, userID, "auth"); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to clear WebAuthn authentication session", err)
	}

	var tenantID int64
	if wu != nil && wu.user != nil {
		tenantID = wu.user.TenantID
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeLoginSuccess,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("WebAuthn authentication succeeded"),
	})

	span.SetStatus(codes.Ok, "")
	return stored, nil
}

func (s *webAuthnService) DeleteCredential(ctx context.Context, credentialUUIDStr string, userID int64) error {
	ctx, span := tracer.Start(ctx, "webauthn.delete_credential")
	defer span.End()

	creds, err := s.mfaWebAuthnCredRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("credential lookup failed", err)
	}

	var target *UserMFAWebAuthnCredential
	for i := range creds {
		if creds[i].CredentialUUID.String() == credentialUUIDStr {
			target = &creds[i]
			break
		}
	}
	if target == nil {
		return apperror.NewNotFound("credential")
	}

	if err := s.mfaWebAuthnCredRepo.DeleteCredentialByID(ctx, target.CredentialID, userID); err != nil {
		return apperror.NewInternal("failed to delete credential", err)
	}

	// Disable WebAuthn on user if no credentials remain.
	remaining, err := s.mfaWebAuthnCredRepo.FindByUserID(ctx, userID)
	if err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to list remaining WebAuthn credentials", err)
	}
	if len(remaining) == 0 {
		if err := s.users.UpdateByID(ctx, userID, map[string]any{"is_webauthn_enabled": false}); err != nil {
			span.RecordError(err)
			return apperror.NewInternal("failed to update user WebAuthn state", err)
		}
	}
	logMFAChange(ctx, s.authEventService, s.users, userID, authevent.AuthEventTypeMFARemoved, authevent.AuthEventSeverityWarn, "WebAuthn credential removed by user")
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFARemoved)

	span.SetStatus(codes.Ok, "")
	return nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Internal helpers
// ──────────────────────────────────────────────────────────────────────────────

func (s *webAuthnService) loadWebAuthnUser(ctx context.Context, userID int64) (*webAuthnUser, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	storedCreds, err := s.mfaWebAuthnCredRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal("credential lookup failed", err)
	}

	waCreds := make([]webauthn.Credential, 0, len(storedCreds))
	for _, sc := range storedCreds {
		id, err := base64.RawURLEncoding.DecodeString(sc.CredentialKeyID)
		if err != nil {
			continue
		}
		waCreds = append(waCreds, webauthn.Credential{
			ID:        id,
			PublicKey: sc.PublicKey,
			Authenticator: webauthn.Authenticator{
				// #nosec G115 -- sign count from webauthn library fits uint32
				SignCount: uint32(sc.SignCount),
			},
			Flags: webauthn.CredentialFlags{
				BackupEligible: sc.IsBackupEligible,
				BackupState:    sc.IsBackupActive,
			},
		})
	}

	return &webAuthnUser{user: user, creds: waCreds}, nil
}

func (s *webAuthnService) sessionKey(userID int64, kind string) string {
	return fmt.Sprintf("%s%d:%s", webAuthnSessionPrefix, userID, kind)
}

func (s *webAuthnService) storeSession(ctx context.Context, userID int64, kind string, session *webauthn.SessionData) error {
	return s.sessionStore.SetSession(ctx, s.sessionKey(userID, kind), session, webAuthnSessionTTL)
}

func (s *webAuthnService) loadSession(ctx context.Context, userID int64, kind string) (*webauthn.SessionData, error) {
	var session webauthn.SessionData
	if err := s.sessionStore.GetSession(ctx, s.sessionKey(userID, kind), &session); err != nil {
		return nil, apperror.NewValidation("WebAuthn session expired or not found; please restart the ceremony")
	}
	return &session, nil
}

func (s *webAuthnService) deleteSession(ctx context.Context, userID int64, kind string) error {
	return s.sessionStore.DeleteSession(ctx, s.sessionKey(userID, kind))
}

// ──────────────────────────────────────────────────────────────────────────────
// Download
// ──────────────────────────────────────────────────────────────────────────────

func (s *webAuthnService) DownloadCredential(ctx context.Context, credentialUUIDStr string, userID int64) (*WebAuthnCredentialDownloadDTO, error) {
	credUUID, err := uuid.Parse(credentialUUIDStr)
	if err != nil {
		return nil, apperror.NewValidation("invalid credential UUID")
	}
	cred, err := s.mfaWebAuthnCredRepo.FindByUUID(ctx, credUUID)
	if err != nil || cred == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("credential"))
	}
	if cred.UserID != userID {
		return nil, apperror.NewNotFound("credential")
	}

	dto := &WebAuthnCredentialDownloadDTO{
		CredentialUUID:   cred.CredentialUUID.String(),
		Name:             cred.Name,
		CredentialKeyID:  cred.CredentialKeyID,
		PublicKeyBase64:  base64.RawStdEncoding.EncodeToString(cred.PublicKey),
		Transport:        strings.Join([]string(cred.Transport), ","),
		IsBackupEligible: cred.IsBackupEligible,
		IsBackupActive:   cred.IsBackupActive,
		CreatedAt:        cred.CreatedAt.Format(time.RFC3339),
	}
	if cred.AAGUID != nil {
		dto.AAGUID = cred.AAGUID.String()
	}
	return dto, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Utility helpers
// ──────────────────────────────────────────────────────────────────────────────

func rpIDFromHostname(hostname string) string {
	host := strings.TrimPrefix(hostname, "https://")
	host = strings.TrimPrefix(host, "http://")
	if idx := strings.IndexByte(host, ':'); idx >= 0 {
		host = host[:idx]
	}
	return host
}

// lacksDomain reports whether host is an IP address or a bare host name such as
// "auth-server". A malformed name is neither: that is a mistake to stop at.
func lacksDomain(host string) bool {
	if net.ParseIP(host) != nil || strings.HasPrefix(host, "[") {
		return true
	}
	return host != "localhost" && !strings.ContainsAny(host, ". ") && host != ""
}

// waForOrigin builds a per-request WebAuthn verifier whose single allowed origin is
// the ceremony's actual origin (taken from the signed clientData). maintainerd is
// multi-tenant: every regular tenant is served from its own subdomain
// ({tenant}.console.auth… and {tenant}.identity.auth…), so the set of valid origins is
// open-ended and cannot be a static list — and go-webauthn matches origins exactly, with
// no wildcard support. The RP ID stays constant (a registrable suffix such as
// auth.maintainerd.dev that covers every surface and tenant), and we accept the request
// origin ONLY when its host is that RP ID or a subdomain of it, so only pages served
// under our own domain are ever honored. This is safe: the browser already constrains
// WebAuthn ceremonies to origins under rp.id, the signature covers the clientData origin,
// and the challenge is single-use and server-issued.
func (s *webAuthnService) waForOrigin(origin string) (*webauthn.WebAuthn, error) {
	if s.passkeysOff {
		return nil, errPasskeysNeedDomain
	}
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return nil, apperror.NewValidation("WebAuthn origin missing")
	}
	host := rpIDFromHostname(origin)
	if host != s.rpID && !strings.HasSuffix(host, "."+s.rpID) {
		return nil, apperror.NewValidation(fmt.Sprintf("WebAuthn origin %q is not under relying party %q", origin, s.rpID))
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "maintainerd",
		RPID:          s.rpID,
		RPOrigins:     []string{origin},
	})
	if err != nil {
		return nil, apperror.NewInternal("webauthn init for origin", err)
	}
	return wa, nil
}

func transportArray(ts []protocol.AuthenticatorTransport) pq.StringArray {
	arr := make(pq.StringArray, len(ts))
	for i, t := range ts {
		arr[i] = string(t)
	}
	return arr
}
