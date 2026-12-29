package oauth

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// errTokenSubjectEnded says that the person a token speaks for may not use it
// any more: the account is not active or gone, or the login session is over.
var errTokenSubjectEnded = errors.New("the user behind the token is signed out or not active")

// isMachineSubject reports a token of a client or service itself. Every other
// token speaks for a person.
func isMachineSubject(claims map[string]any) bool {
	subjectType, _ := claims["sub_type"].(string)
	return subjectType == subjectTypeClient || subjectType == subjectTypeService
}

// liveTokenSubject returns the user a valid access token speaks for, or nil for
// a machine's token. A signature outlives an account and a session, so whoever
// vouches for a token (introspection) or trades it (token exchange) asks here
// first (OAU-052). It fails with errTokenSubjectEnded, or with another error
// when the answer could not be read, which is not a "no" (PLT-054).
func liveTokenSubject(ctx context.Context, users UserRepository, sessions SessionValidator, claims map[string]any, tenantID int64) (*User, error) {
	if isMachineSubject(claims) {
		return nil, nil
	}
	user, err := tokenUser(ctx, users, claims, tenantID)
	if err != nil {
		return nil, err
	}
	if !userMayGetTokens(user) {
		return nil, errTokenSubjectEnded
	}
	sid, _ := claims["sid"].(string)
	if strings.TrimSpace(sid) == "" || sessions == nil {
		return user, nil
	}
	sessionUUID, err := uuid.Parse(sid)
	if err != nil {
		return nil, errTokenSubjectEnded
	}
	if err := sessions.ValidateAndTouch(ctx, sessionUUID, user.UserID); err != nil {
		if apperror.Classify(err).Kind == apperror.KindUnauthorized {
			return nil, errTokenSubjectEnded
		}
		return nil, err
	}
	return user, nil
}

// tokenUser finds the user a token names. `sub` is the identity the user has at
// the token's client, except in a delegated token (`act`), which names the user
// by UUID (IAM-019), and in what is exchanged from one.
func tokenUser(ctx context.Context, users UserRepository, claims map[string]any, tenantID int64) (*User, error) {
	sub, _ := claims["sub"].(string)
	clientID, _ := claims["client_id"].(string)
	subjectType, _ := claims["sub_type"].(string)
	_, delegated := claims["act"]
	if !delegated {
		user, err := users.FindBySubAndClientID(ctx, sub, clientID)
		if err != nil || user != nil || subjectType != subjectTypeExchange {
			return user, err
		}
	}
	userUUID, _ := uuid.Parse(sub) // what is no UUID names nobody
	if userUUID == uuid.Nil {
		return nil, nil
	}
	return users.FindByUUIDAndTenantID(ctx, userUUID, tenantID)
}
