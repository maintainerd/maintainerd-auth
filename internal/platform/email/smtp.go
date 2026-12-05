package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gopkg.in/gomail.v2"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

const smtpDialTimeout = 15 * time.Second

type smtpProvider struct {
	host       string
	port       int
	user       string
	pass       string
	from       string
	replyTo    string
	encryption string // "ssl" (implicit TLS), "tls" (mandatory STARTTLS), "none"; "" picks by port
}

func newSMTPProvider(cfg ProviderConfig) Provider {
	return &smtpProvider{
		host:       cfg.Host,
		port:       cfg.Port,
		user:       cfg.Username,
		pass:       cfg.Password,
		from:       cfg.ResolveFrom(""),
		replyTo:    cfg.ReplyTo,
		encryption: cfg.Encryption,
	}
}

func (p *smtpProvider) Send(ctx context.Context, params SendParams) error {
	ctx, span := otel.Tracer("email").Start(ctx, "smtp.send")
	defer span.End()
	span.SetAttributes(
		attribute.String("smtp.host", p.host),
		attribute.Int("smtp.port", p.port),
		attribute.String("email.subject", params.Subject),
	)

	from := params.From
	if from == "" {
		from = p.from
	}

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", params.To)
	m.SetHeader("Subject", params.Subject)
	if p.replyTo != "" {
		m.SetHeader("Reply-To", p.replyTo)
	}
	if params.BodyPlain != "" {
		m.SetBody("text/plain", params.BodyPlain)
		m.AddAlternative("text/html", params.BodyHTML)
	} else {
		m.SetBody("text/html", params.BodyHTML)
	}

	if err := p.deliver(ctx, from, params.To, m); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "smtp send failed")
		return fmt.Errorf("smtp: %w", err)
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

// deliver sends m over a connection whose TLS is mandatory unless the tenant
// set encryption "none" (development only). gomail's dialer upgraded only when
// the server advertised STARTTLS, so an on-path attacker could strip it, read
// every reset link and, via AUTH LOGIN, the SMTP password (PLT-007).
func (p *smtpProvider) deliver(ctx context.Context, from, to string, m *gomail.Message) error {
	mode := p.encryption
	if mode == "" {
		mode = "tls"
		if p.port == 465 {
			mode = "ssl"
		}
	}
	if mode == "none" && config.AppEnv != "development" {
		return errors.New(`encryption "none" is only allowed when APP_ENV=development`)
	}
	envelopeFrom, err := mail.ParseAddress(from)
	if err != nil {
		return fmt.Errorf("invalid From address: %w", err)
	}
	envelopeTo, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("invalid To address: %w", err)
	}

	addr := net.JoinHostPort(p.host, strconv.Itoa(p.port))
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: p.host}
	// The SMTP host is tenant-configured, so it goes through the deployment's
	// outbound policy like every other server-side fetch (D4); an internal relay
	// is opened with OUTBOUND_ALLOWED_HOSTS / OUTBOUND_ALLOWED_CIDRS.
	conn, err := security.DialOutbound(ctx, &net.Dialer{Timeout: smtpDialTimeout}, "tcp", addr)
	if err != nil {
		return err
	}
	if mode == "ssl" {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return err
		}
		conn = tlsConn
	}
	c, err := smtp.NewClient(conn, p.host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()

	if mode == "tls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("server does not offer STARTTLS; refusing to send in cleartext")
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if p.user != "" {
		if err := c.Auth(p.auth()); err != nil {
			return err
		}
	}
	if err := c.Mail(envelopeFrom.Address); err != nil {
		return err
	}
	if err := c.Rcpt(envelopeTo.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := m.WriteTo(w); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// auth picks PLAIN, or LOGIN when the server offers only that. Both refuse to
// send credentials over a connection that is not TLS (outside loopback).
func (p *smtpProvider) auth() smtp.Auth {
	return &credentialAuth{user: p.user, pass: p.pass, host: p.host}
}

type credentialAuth struct {
	user, pass, host string
	login            bool
}

func (a *credentialAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !isLoopback(server.Name) {
		return "", nil, errors.New("refusing to send SMTP credentials over an unencrypted connection")
	}
	for _, mech := range server.Auth {
		if mech == "PLAIN" {
			return smtp.PlainAuth("", a.user, a.pass, a.host).Start(server)
		}
	}
	for _, mech := range server.Auth {
		if mech == "LOGIN" {
			a.login = true
			return "LOGIN", nil, nil
		}
	}
	return "", nil, errors.New("server offers neither PLAIN nor LOGIN authentication")
}

func (a *credentialAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if !a.login {
		return nil, errors.New("unexpected server challenge")
	}
	switch string(fromServer) {
	case "Username:":
		return []byte(a.user), nil
	case "Password:":
		return []byte(a.pass), nil
	default:
		return nil, fmt.Errorf("unexpected LOGIN challenge %q", fromServer)
	}
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
