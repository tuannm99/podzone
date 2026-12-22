// Package mail sends mail through an SMTP server.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/tuannm99/podzone/internal/auth/config"
	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

const (
	tlsNone     = "none"
	tlsStartTLS = "starttls"
	tlsImplicit = "tls"

	sendTimeout = 20 * time.Second
)

var _ outputport.Mailer = (*SMTPMailer)(nil)

type SMTPMailer struct {
	cfg  config.MailConfig
	from *netmail.Address
}

// NewSMTPMailer returns a mailer that is off when no SMTP host is set. It fails
// on incomplete settings, which would otherwise show only as mails that never
// arrive.
func NewSMTPMailer(cfg config.AuthConfig, logger pdlog.Logger) (*SMTPMailer, error) {
	if cfg.Mail.Host == "" {
		logger.Warn("Mail is off: SMTP_HOST is not set, so nobody can verify an email or reset a password")
		return &SMTPMailer{}, nil
	}
	from, err := netmail.ParseAddress(cfg.Mail.From)
	if err != nil {
		return nil, fmt.Errorf("SMTP_FROM: %w", err)
	}
	switch cfg.Mail.TLS {
	case tlsNone, tlsStartTLS, tlsImplicit:
	default:
		return nil, fmt.Errorf("SMTP_TLS must be %q, %q or %q", tlsStartTLS, tlsImplicit, tlsNone)
	}
	appURL, err := url.Parse(cfg.AppPublicURL)
	if err != nil || appURL.Host == "" || (appURL.Scheme != "http" && appURL.Scheme != "https") {
		return nil, errors.New("APP_PUBLIC_URL must be the http(s) address of the web app when SMTP_HOST is set")
	}
	return &SMTPMailer{cfg: cfg.Mail, from: from}, nil
}

func (m *SMTPMailer) Enabled() bool {
	return m.from != nil
}

func (m *SMTPMailer) Send(ctx context.Context, mail entity.Mail) (err error) {
	if !m.Enabled() {
		return entity.ErrMailUnavailable
	}
	// Only a bare address: anything else would send to an address that differs
	// from the email of the account.
	to, err := netmail.ParseAddress(mail.To)
	if err != nil || to.Address != mail.To {
		return errors.New("recipient is not a plain email address")
	}
	message, err := m.compose(to, mail)
	if err != nil {
		return err
	}

	client, err := m.connect(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	if m.cfg.Username != "" {
		auth := smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(m.from.Address); err != nil {
		return fmt.Errorf("smtp sender: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("smtp recipient: %w", err)
	}
	body, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := body.Write(message); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	// The server accepts or refuses the mail here.
	if err := body.Close(); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	_ = client.Quit()
	return nil
}

func (m *SMTPMailer) connect(ctx context.Context) (*smtp.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	address := net.JoinHostPort(m.cfg.Host, m.cfg.Port)
	tlsConfig := &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	var err error
	if m.cfg.TLS == tlsImplicit {
		conn, err = (&tls.Dialer{Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, fmt.Errorf("smtp connect: %w", err)
	}
	if err := conn.SetDeadline(time.Now().Add(sendTimeout)); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("smtp connect: %w", err)
	}
	client, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("smtp connect: %w", err)
	}
	if m.cfg.TLS == tlsStartTLS {
		if err := client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return nil, fmt.Errorf("smtp starttls: %w", err)
		}
	}
	return client, nil
}

func (m *SMTPMailer) compose(to *netmail.Address, mail entity.Mail) ([]byte, error) {
	_, domain, _ := strings.Cut(m.from.Address, "@")
	var out bytes.Buffer
	for _, header := range [][2]string{
		{"From", m.from.String()},
		{"To", to.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", mail.Subject)},
		{"Date", time.Now().UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + uuid.NewString() + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		out.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	out.WriteString("\r\n")
	body := quotedprintable.NewWriter(&out)
	if _, err := body.Write([]byte(mail.Body)); err != nil {
		return nil, err
	}
	if err := body.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
