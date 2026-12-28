package webhook

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubResolver struct {
	ips []net.IPAddr
	err error
}

func (s *stubResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return s.ips, s.err
}

func publicResolver() *stubResolver {
	return &stubResolver{ips: []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}}
}

func TestValidateWebhookURL(t *testing.T) {
	t.Run("success public ip with resolve", func(t *testing.T) {
		require.NoError(t, validateWebhookURL(context.Background(), "https://93.184.216.34/hook", true, nil))
	})

	t.Run("success hostname without resolve", func(t *testing.T) {
		require.NoError(t, validateWebhookURL(context.Background(), "https://example.com/hook", false, nil))
	})

	t.Run("success hostname with resolve", func(t *testing.T) {
		require.NoError(t, validateWebhookURL(context.Background(), "https://example.com/hook", true, publicResolver()))
	})

	t.Run("invalid url", func(t *testing.T) {
		require.ErrorContains(t, validateWebhookURL(context.Background(), "://bad", false, nil), "valid")
	})

	t.Run("missing host", func(t *testing.T) {
		require.ErrorContains(t, validateWebhookURL(context.Background(), "https:///hook", false, nil), "valid")
	})

	t.Run("empty parsed hostname", func(t *testing.T) {
		require.ErrorContains(t, validateWebhookURL(context.Background(), "https://:443/hook", false, nil), "host is required")
	})

	t.Run("requires https", func(t *testing.T) {
		require.ErrorContains(t, validateWebhookURL(context.Background(), "http://example.com/hook", false, nil), "https")
	})

	t.Run("rejects unsafe ip host", func(t *testing.T) {
		require.ErrorContains(t, validateWebhookURL(context.Background(), "https://127.0.0.1/hook", true, nil), "private or internal")
	})

	t.Run("rejects a username or password", func(t *testing.T) {
		require.ErrorContains(t, validateWebhookURL(context.Background(), "https://u:p@example.com/hook", false, nil), "username or password")
	})

	t.Run("resolve error", func(t *testing.T) {
		stub := &stubResolver{err: fmt.Errorf("no such host")}
		err := validateWebhookURL(context.Background(), "https://nonexistent.invalid/hook", true, stub)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "resolve webhook URL host")
	})

	t.Run("resolved private host rejected", func(t *testing.T) {
		stub := &stubResolver{ips: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}
		err := validateWebhookURL(context.Background(), "https://internal.example.com/hook", true, stub)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "private address")
	})
}
