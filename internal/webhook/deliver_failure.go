package webhook

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"syscall"
)

// errDestinationRejected marks a delivery refused by our own outbound rules.
var errDestinationRejected = errors.New("destination rejected")

// statusSummary is what the delivery list says about an answer.
func statusSummary(status int) string {
	if status >= http.StatusMultipleChoices && status < http.StatusBadRequest {
		return fmt.Sprintf("HTTP %d. Redirects are not followed: use the final address as the webhook URL", status)
	}
	return fmt.Sprintf("HTTP %d", status)
}

// failureSummary says in plain words why no answer came back. The raw error
// stays in error_reason: it can hold resolved addresses, which are not shown.
func failureSummary(err error) string {
	var (
		dnsErr  *net.DNSError
		certErr *tls.CertificateVerificationError
		netErr  net.Error
	)
	switch {
	case errors.As(err, &dnsErr):
		return "The host name of the webhook URL could not be found"
	case errors.Is(err, errDestinationRejected):
		return "The webhook URL leads to an address that is not allowed"
	case errors.As(err, &certErr):
		return "The receiver's certificate is not trusted or is for another name"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "The receiver did not answer in time"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "The receiver refused the connection"
	default:
		return "The receiver could not be reached"
	}
}
