package webhook

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFailureSummary(t *testing.T) {
	wrap := func(err error) error { return &url.Error{Op: "Post", URL: "https://x", Err: err} }
	for want, err := range map[string]error{
		"The host name of the webhook URL could not be found":              fmt.Errorf("%w: %w", errDestinationRejected, &net.DNSError{Err: "no such host"}),
		"The webhook URL leads to an address that is not allowed":          wrap(fmt.Errorf("%w: resolves to a disallowed address", errDestinationRejected)),
		"The receiver's certificate is not trusted or is for another name": wrap(&tls.CertificateVerificationError{Err: errors.New("x509")}),
		"The receiver did not answer in time":                              wrap(context.DeadlineExceeded),
		"The receiver refused the connection":                              wrap(&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}),
		"The receiver could not be reached":                                errors.New("dial tcp 203.0.113.7:443: broken"),
	} {
		assert.Equal(t, want, failureSummary(err))
	}
}

// A redirect must not count as a delivery: the event would be lost.
func TestAttemptOnce_RedirectIsAFailure(t *testing.T) {
	rcv := newReceiver(t, http.StatusFound)
	ep := &WebhookEndpoint{WebhookEndpointID: 42, TenantID: testTenantID, URL: rcv.URL, MaxRetries: 3, TimeoutSeconds: 5,
		SecretEncrypted: encryptedTestSecret(t, "s", testTenantID)}
	hist := &fakeHistoryRepo{}

	attemptOnce(context.Background(), ep, uuid.New(), "user.created", []byte(`{}`), &DeliveryHistory{DeliveryHistoryID: 7}, hist, (&endpointCalls{}).repo(0, nil, nil))

	require.Len(t, hist.attempts, 1)
	assert.Equal(t, "pending", hist.attempts[0].finalStatus)
	assert.Contains(t, hist.attempts[0].summary, "HTTP 302. Redirects are not followed")
	assert.Len(t, rcv.received(), 1)
}

func TestStatusSummary_NamesRedirectsOnly(t *testing.T) {
	for status, isRedirect := range map[int]bool{299: false, 300: true, 399: true, 400: false} {
		assert.Equal(t, isRedirect, strings.Contains(statusSummary(status), "Redirects are not followed"), "HTTP %d", status)
	}
}
