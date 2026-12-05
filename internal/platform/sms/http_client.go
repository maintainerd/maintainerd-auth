package sms

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// httpClient is the shared client for outbound SMS-provider API calls (Twilio,
// Vonage, SNS). It carries an explicit client-level timeout so a stalled provider
// cannot pin a goroutine indefinitely even when the caller passes a context
// without a deadline. http.DefaultClient has no timeout of its own, which is why
// these callers must not use it. Its dial goes through the deployment's outbound
// policy like every other server-side fetch (D4).
var httpClient = &http.Client{Timeout: 15 * time.Second, Transport: smsTransport()}

func smsTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = smsDialOutbound
	return t
}

// smsDialOutbound is the pinned, policy-checked dial of every provider call.
func smsDialOutbound(ctx context.Context, network, addr string) (net.Conn, error) {
	return security.DialOutbound(ctx, &net.Dialer{Timeout: 10 * time.Second}, network, addr)
}
