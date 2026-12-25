package authn

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// recordLoginThreatSuccess updates the device and last-login signals after a
// successful login and records each one it raised as an auth event of the
// tenant.
func recordLoginThreatSuccess(ctx context.Context, events authevent.AuthEventService, tenantID, userID int64, policy *security.ThreatConfig) {
	ip, userAgent := middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx)
	signals := security.RecordLoginThreatSuccess(ctx, tenantID, userID, ip, userAgent, policy)
	if events == nil {
		return
	}
	log := func(eventType, severity, description string) {
		events.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &userID,
			IPAddress:   ip,
			UserAgent:   ptr.PtrOrNil(userAgent),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   eventType,
			Severity:    severity,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr(description),
		})
	}
	if signals.NewDevice {
		log(authevent.AuthEventTypeNewDevice, authevent.AuthEventSeverityInfo, "Sign-in from a new device")
	}
	if signals.ImpossibleTravel {
		log(authevent.AuthEventTypeImpossibleTravel, authevent.AuthEventSeverityWarn, "Rapid sign-in from a different location")
	}
}
