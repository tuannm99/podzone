package mail

import (
	"bufio"
	"context"
	"io"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/config"
	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

// startSMTP accepts one connection and returns what the client sent. It refuses
// the recipient "refused@x.io" and offers no STARTTLS.
func startSMTP(t *testing.T) (port string, received <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	out := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reply := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
		var log strings.Builder
		reply("220 test")
		lines := bufio.NewScanner(conn)
		inData := false
		for lines.Scan() {
			line := lines.Text()
			log.WriteString(line + "\r\n")
			switch {
			case inData && line == ".":
				inData = false
				reply("250 ok")
			case inData:
			case line == "DATA":
				inData = true
				reply("354 go")
			case line == "QUIT":
				reply("221 bye")
				out <- log.String()
				return
			case strings.Contains(line, "refused@x.io"):
				reply("550 no such user")
			default:
				reply("250 ok")
			}
		}
		out <- log.String()
	}()
	_, port, err = net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	return port, out
}

func newMailer(t *testing.T, port, tls string) *SMTPMailer {
	t.Helper()
	mailer, err := NewSMTPMailer(config.AuthConfig{
		AppPublicURL: "https://app.example.com",
		Mail:         config.MailConfig{Host: "127.0.0.1", Port: port, From: "Podzone <no-reply@x.io>", TLS: tls},
	}, pdlog.NopLogger{})
	require.NoError(t, err)
	return mailer
}

func TestSMTPMailer_Send(t *testing.T) {
	port, received := startSMTP(t)
	link := "https://app.example.com/reset-password#new=1&token=" + strings.Repeat("aB3-", 20)
	err := newMailer(t, port, "none").Send(context.Background(), entity.Mail{
		To: "bob@x.io", Subject: "Hello", Body: "Open:\n\n" + link + "\n",
	})
	require.NoError(t, err)

	log := <-received
	require.Contains(t, log, "MAIL FROM:<no-reply@x.io>")
	require.Contains(t, log, "RCPT TO:<bob@x.io>")
	_, data, _ := strings.Cut(log, "DATA\r\n")
	message, err := netmail.ReadMessage(strings.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, "<bob@x.io>", message.Header.Get("To"))
	require.Equal(t, `"Podzone" <no-reply@x.io>`, message.Header.Get("From"))
	require.Equal(t, "Hello", message.Header.Get("Subject"))
	require.NotEmpty(t, message.Header.Get("Date"))
	require.Contains(t, message.Header.Get("Message-ID"), "@x.io>")
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	require.NoError(t, err)
	require.Contains(t, string(body), link)
}

func TestSMTPMailer_SendFails(t *testing.T) {
	t.Run("recipient refused by the server", func(t *testing.T) {
		port, _ := startSMTP(t)
		err := newMailer(t, port, "none").Send(context.Background(), entity.Mail{To: "refused@x.io"})
		require.ErrorContains(t, err, "550")
	})
	t.Run("no unencrypted fallback", func(t *testing.T) {
		port, received := startSMTP(t)
		err := newMailer(t, port, "starttls").Send(context.Background(), entity.Mail{To: "bob@x.io"})
		require.ErrorContains(t, err, "starttls")
		require.NotContains(t, <-received, "MAIL FROM")
	})
	t.Run("recipient is not a plain address", func(t *testing.T) {
		mailer := newMailer(t, "1", "none")
		for _, to := range []string{"", "bob", "Bob <bob@x.io>", "a@x.io, b@x.io", "a@x.io\r\nBcc: b@x.io"} {
			require.ErrorContains(t, mailer.Send(context.Background(), entity.Mail{To: to}), "plain email address", to)
		}
	})
}

func TestNewSMTPMailer_Settings(t *testing.T) {
	valid := config.AuthConfig{
		AppPublicURL: "https://app.example.com",
		Mail:         config.MailConfig{Host: "smtp.x.io", Port: "587", From: "no-reply@x.io", TLS: "starttls"},
	}
	mailer, err := NewSMTPMailer(valid, pdlog.NopLogger{})
	require.NoError(t, err)
	require.True(t, mailer.Enabled())

	for name, change := range map[string]func(*config.AuthConfig){
		"SMTP_FROM":      func(c *config.AuthConfig) { c.Mail.From = "" },
		"SMTP_TLS":       func(c *config.AuthConfig) { c.Mail.TLS = "yes" },
		"APP_PUBLIC_URL": func(c *config.AuthConfig) { c.AppPublicURL = "app.example.com" },
	} {
		cfg := valid
		change(&cfg)
		_, err := NewSMTPMailer(cfg, pdlog.NopLogger{})
		require.ErrorContains(t, err, name)
	}

	off, err := NewSMTPMailer(config.AuthConfig{}, pdlog.NopLogger{})
	require.NoError(t, err)
	require.False(t, off.Enabled())
	require.ErrorIs(t, off.Send(context.Background(), entity.Mail{To: "bob@x.io"}), entity.ErrMailUnavailable)
}
