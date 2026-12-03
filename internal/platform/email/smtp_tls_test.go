package email

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// plaintextSMTPAllowed lets a test talk to the TLS-less mock server.
func plaintextSMTPAllowed(t *testing.T) {
	t.Helper()
	orig := config.AppEnv
	config.AppEnv = "development"
	t.Cleanup(func() { config.AppEnv = orig })
}

// strippedSMTP is a server that advertises no STARTTLS (as an attacker who
// stripped it would) and only AUTH LOGIN. It records any MAIL or AUTH it sees.
func strippedSMTP(t *testing.T) (int, *atomic.Bool) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	leaked := &atomic.Bool{}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = fmt.Fprintf(conn, "220 mock\r\n")
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			cmd := strings.ToUpper(sc.Text())
			switch {
			case strings.HasPrefix(cmd, "EHLO"):
				_, _ = fmt.Fprintf(conn, "250-mock\r\n250 AUTH LOGIN\r\n")
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "AUTH"):
				leaked.Store(true)
				_, _ = fmt.Fprintf(conn, "250 OK\r\n")
			case strings.HasPrefix(cmd, "QUIT"):
				_, _ = fmt.Fprintf(conn, "221 Bye\r\n")
				return
			default:
				_, _ = fmt.Fprintf(conn, "250 OK\r\n")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, leaked
}

// PLT-007: TLS is mandatory unless "none" is chosen in development. A server
// without STARTTLS gets no credentials and no message.
func TestSMTPProvider_RefusesCleartext(t *testing.T) {
	origEnv := config.AppEnv
	t.Cleanup(func() { config.AppEnv = origEnv })
	send := func(encryption string) (error, bool) {
		port, leaked := strippedSMTP(t)
		p, err := NewProvider(context.Background(), ProviderConfig{
			Provider: "smtp", Host: "127.0.0.1", Port: port, Username: "u", Password: "secret", Encryption: encryption,
		})
		require.NoError(t, err)
		err = p.Send(context.Background(), SendParams{To: "a@example.com", From: "b@example.com", Subject: "s", BodyHTML: "x"})
		return err, leaked.Load()
	}

	config.AppEnv = "production"
	for _, enc := range []string{"", "tls"} {
		err, leaked := send(enc)
		assert.ErrorContains(t, err, "STARTTLS", "encryption %q", enc)
		assert.False(t, leaked, "encryption %q: nothing may be sent in cleartext", enc)
	}
	err, leaked := send("none")
	assert.ErrorContains(t, err, "development", "none is refused in production")
	assert.False(t, leaked)
}
