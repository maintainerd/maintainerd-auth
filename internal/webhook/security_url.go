package webhook

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// ipLookup abstracts DNS resolution so tests can inject a stub.
type ipLookup interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// ValidateDeliveryURL validates a webhook destination URL at delivery time:
// it resolves DNS and rejects loopback/private/link-local/metadata addresses.
// Use this on every outbound request (and on each redirect hop) to close the
// DNS-rebinding / TOCTOU SSRF window left by registration-time validation.
func ValidateDeliveryURL(ctx context.Context, raw string) error {
	return validateWebhookURL(ctx, raw, true, net.DefaultResolver)
}

func validateWebhookURL(ctx context.Context, raw string, resolve bool, resolver ipLookup) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("webhook URL must be valid")
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("webhook URL must use https")
	}
	// They would be stored and shown in clear; the signature proves the sender.
	if parsed.User != nil {
		return fmt.Errorf("webhook URL must not contain a username or password")
	}

	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("webhook URL host is required")
	}
	if ip := net.ParseIP(host); ip != nil {
		if security.IsDisallowedOutbound(host, ip) {
			return fmt.Errorf("webhook URL must not lead to a private or internal address")
		}
		return nil
	}
	if !resolve {
		return nil
	}

	addrs, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("resolve webhook URL host: %w", err)
	}
	for _, addr := range addrs {
		if security.IsDisallowedOutbound(host, addr.IP) {
			return fmt.Errorf("webhook URL host resolves to a private address")
		}
	}
	return nil
}

// ValidateResolvedHostSafe resolves the URL's host best-effort and rejects only
// when a resolved address is unsafe. A resolution FAILURE returns nil (not a
// rejection): transient DNS must never block a valid registration, and
// delivery-time pinned dialing is the authoritative guard. Literal-IP hosts are
// already covered by validateWebhookURL, so they short-circuit here.
func ValidateResolvedHostSafe(ctx context.Context, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return nil //nolint:nilerr // best-effort: an unparsable URL is rejected by validateWebhookURL
	}
	host := parsed.Hostname()
	if net.ParseIP(host) != nil {
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil //nolint:nilerr // best-effort: transient DNS must not block registration; delivery dialing is the guard
	}
	for _, a := range addrs {
		if security.IsDisallowedOutbound(host, a.IP) {
			return fmt.Errorf("webhook URL resolves to a disallowed address")
		}
	}
	return nil
}
