package authn

import (
	"context"
	"strings"
)

type requestContextKey string

const (
	registrationCaptchaTokenKey requestContextKey = "registration_captcha_token"
	loginTrustedDeviceTokenKey  requestContextKey = "login_trusted_device_token" // #nosec G101 -- a context key name, not a credential
	loginRememberDeviceKey      requestContextKey = "login_remember_device"
	loginDeviceIDKey            requestContextKey = "login_device_id"
	publicAuthSurfaceKey        requestContextKey = "public_auth_surface"
	resetLinkRequestIDKey       requestContextKey = "reset_link_request_id"
)

// contextWithResetLinkRequestID carries the pending authorize request_id into
// the emailed reset link (UIX-106).
func contextWithResetLinkRequestID(ctx context.Context, requestID string) context.Context {
	if strings.TrimSpace(requestID) == "" {
		return ctx
	}
	return context.WithValue(ctx, resetLinkRequestIDKey, strings.TrimSpace(requestID))
}

func resetLinkRequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(resetLinkRequestIDKey).(string)
	return id
}

func contextWithRegistrationCaptchaToken(ctx context.Context, token string) context.Context {
	if strings.TrimSpace(token) == "" {
		return ctx
	}
	return context.WithValue(ctx, registrationCaptchaTokenKey, strings.TrimSpace(token))
}

func registrationCaptchaTokenFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if token, ok := ctx.Value(registrationCaptchaTokenKey).(string); ok {
		return token
	}
	return ""
}

func contextWithTrustedDeviceToken(ctx context.Context, token string) context.Context {
	if strings.TrimSpace(token) == "" {
		return ctx
	}
	return context.WithValue(ctx, loginTrustedDeviceTokenKey, strings.TrimSpace(token))
}

func trustedDeviceTokenFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if token, ok := ctx.Value(loginTrustedDeviceTokenKey).(string); ok {
		return token
	}
	return ""
}

func contextWithDeviceID(ctx context.Context, deviceID string) context.Context {
	if strings.TrimSpace(deviceID) == "" {
		return ctx
	}
	return context.WithValue(ctx, loginDeviceIDKey, strings.TrimSpace(deviceID))
}

func deviceIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(loginDeviceIDKey).(string); ok {
		return id
	}
	return ""
}

func contextWithRememberDevice(ctx context.Context, remember bool) context.Context {
	if !remember {
		return ctx
	}
	return context.WithValue(ctx, loginRememberDeviceKey, true)
}

func rememberDeviceFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	remember, _ := ctx.Value(loginRememberDeviceKey).(bool)
	return remember
}

func contextWithPublicAuthSurface(ctx context.Context) context.Context {
	return context.WithValue(ctx, publicAuthSurfaceKey, true)
}

func publicAuthSurfaceFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(publicAuthSurfaceKey).(bool)
	return v
}
