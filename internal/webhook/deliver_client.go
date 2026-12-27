package webhook

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// SafeDeliveryClient is the shared HTTP client for outbound webhook delivery,
// hardened against SSRF via DNS-rebinding.
//
// The problem it solves: validating a URL's resolved IP and then letting the
// HTTP client re-resolve and dial independently leaves a TOCTOU window — an
// attacker's DNS can answer with a public IP at validation time and a private /
// metadata IP at dial time. This client closes that window by resolving the host
// exactly ONCE inside DialContext, validating every resolved IP against the
// blocklist, and dialing the pinned IP literal — so the address validated is the
// address connected to. TLS still verifies against the original hostname (the
// Transport sets ServerName from the request host, not the dialed IP), so
// certificate validation is unaffected. Redirects are never followed.
var SafeDeliveryClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           pinnedSafeDialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	},
	// A 301/302/303 would be followed as a GET without the event, and the page
	// behind it answers 200: the event is lost and the delivery looks fine. So the
	// redirect itself is the answer, and it counts as a failure.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var safeDialer = &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}

// lookupIPAddr is the one DNS lookup of a delivery; a var so tests can play a
// rebinding or multi-answer resolver (TST-006).
var lookupIPAddr = net.DefaultResolver.LookupIPAddr

// pinnedSafeDialContext resolves the destination host once, rejects if ANY
// resolved address is unsafe (so an attacker cannot smuggle a private IP in a
// multi-answer response), then dials the pinned safe IP literal.
func pinnedSafeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}

	var ips []net.IP
	if literal := net.ParseIP(host); literal != nil {
		ips = []net.IP{literal}
	} else {
		resolved, rerr := lookupIPAddr(ctx, host)
		if rerr != nil {
			return nil, fmt.Errorf("resolve %s: %w", host, rerr)
		}
		for _, a := range resolved {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no addresses for host %q", host)
	}
	for _, ip := range ips {
		if security.IsDisallowedOutbound(host, ip) {
			return nil, fmt.Errorf("%w: resolves to a disallowed address", errDestinationRejected)
		}
	}
	// All resolved addresses passed; pin the first and dial the IP literal so no
	// second resolution can occur between validation and connect.
	return safeDialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
}
