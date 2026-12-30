package authn

import (
	"context"
	"fmt"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// securityNotifier emails an account holder a security notice.
type securityNotifier = func(ctx context.Context, tenantID int64, to, change string)

// recordLoginThreatSuccess updates the device and last-login signals after a
// completed sign-in and records each one it raised as an auth event of the
// tenant. A new device is also told to the account holder by email, except the
// first one: there is nothing to compare it with (AUN-040).
func recordLoginThreatSuccess(ctx context.Context, events authevent.AuthEventService, notify securityNotifier, tenantID int64, user *User, policy *security.ThreatConfig) {
	ip, userAgent := middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx)
	signals := security.RecordLoginThreatSuccess(ctx, tenantID, user.UserID, ip, userAgent, policy)
	if signals.NewDevice && !signals.FirstDevice && user.IsEmailVerified && notify != nil {
		// Beside the answer: a sign-in does not wait for the mail server.
		go notify(context.WithoutCancel(ctx), tenantID, user.Email, fmt.Sprintf(email.NoticeNewDevice, deviceName(userAgent), ip))
	}
	if events == nil {
		return
	}
	log := func(eventType, severity, description string) {
		events.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &user.UserID,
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

// deviceName says a user agent in words, such as "Chrome on Windows". The order
// matters: Edge and Opera also say Chrome, and Chrome also says Safari.
func deviceName(userAgent string) string {
	find := func(names [][2]string, otherwise string) string {
		for _, name := range names {
			if strings.Contains(userAgent, name[0]) {
				return name[1]
			}
		}
		return otherwise
	}
	browser := find([][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}}, "an unknown browser")
	system := find([][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Mac OS X", "Mac"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}}, "an unknown system")
	return browser + " on " + system
}
