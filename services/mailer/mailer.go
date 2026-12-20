package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"html"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"app/services/backupconfig"
)

type Message struct {
	To       string
	Subject  string
	TextBody string
	HTMLBody string
}

// BuildLoginTokenEmail builds a passwordless sign-in email with an 8-character
// alphanumeric token placed strictly in the email body (never in the subject).
func BuildLoginTokenEmail(appName, toEmail, userName, token string, ttlMinutes int) Message {
	if strings.TrimSpace(appName) == "" {
		appName = "DB Dumper"
	}
	if ttlMinutes < 1 {
		ttlMinutes = 10
	}
	greeting := "Hello,"
	if strings.TrimSpace(userName) != "" {
		greeting = fmt.Sprintf("Hello %s,", strings.TrimSpace(userName))
	}

	subject := fmt.Sprintf("Your %s sign-in code", appName)

	textBody := fmt.Sprintf(
		"%s\n\nUse the following 8-character sign-in code to access %s:\n\n    %s\n\nThis code expires in %d minutes and can only be used once.\n\nIf you did not request this code, you can safely ignore this email.\n",
		greeting, appName, token, ttlMinutes,
	)

	htmlBody := fmt.Sprintf(`<!doctype html>
<html lang="en">
<body style="margin:0;padding:24px;background-color:#f8fafc;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;color:#0f172a;">
  <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="max-width:520px;margin:0 auto;background:#ffffff;border:1px solid #e2e8f0;border-radius:12px;overflow:hidden;">
    <tr>
      <td style="padding:28px 32px;">
        <p style="margin:0 0 8px;font-size:13px;font-weight:600;letter-spacing:0.04em;text-transform:uppercase;color:#2563eb;">%s</p>
        <h1 style="margin:0 0 16px;font-size:20px;font-weight:600;color:#0f172a;">Sign in to your account</h1>
        <p style="margin:0 0 20px;font-size:14px;line-height:1.6;color:#334155;">%s<br>Enter the 8-character code below on the login screen to continue:</p>
        <div style="margin:0 0 20px;padding:18px 24px;background:#0f172a;border-radius:10px;text-align:center;">
          <span style="font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace;font-size:28px;font-weight:700;letter-spacing:0.22em;color:#f8fafc;">%s</span>
        </div>
        <p style="margin:0 0 12px;font-size:13px;line-height:1.5;color:#475569;">This code expires in <strong>%d minutes</strong> and can only be used once.</p>
        <p style="margin:0;font-size:12px;line-height:1.5;color:#64748b;">If you did not request a sign-in code, you can safely ignore this email.</p>
      </td>
    </tr>
  </table>
</body>
</html>`,
		html.EscapeString(appName),
		html.EscapeString(greeting),
		html.EscapeString(token),
		ttlMinutes,
	)

	return Message{
		To:       strings.TrimSpace(toEmail),
		Subject:  subject,
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

// Send delivers a multipart plain+HTML email using the configured SMTP server.
func Send(ctx context.Context, cfg backupconfig.MailConfig, msg Message) error {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return fmt.Errorf("SMTP host is not configured — configure mail.host under System Settings")
	}
	fromAddr := strings.TrimSpace(cfg.FromAddress)
	if fromAddr == "" {
		fromAddr = strings.TrimSpace(cfg.Username)
	}
	if fromAddr == "" {
		return fmt.Errorf("mail.from_address is not configured under System Settings")
	}

	port := cfg.Port
	if port <= 0 {
		port = 587
	}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	enc := strings.ToLower(strings.TrimSpace(cfg.Encryption))

	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error

	tlsCfg := &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}

	if enc == "ssl" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect to SMTP %s: %w", addr, err)
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("initialize SMTP client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if enc == "tls" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("SMTP STARTTLS failed: %w", err)
			}
		}
	}

	if strings.TrimSpace(cfg.Username) != "" {
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}

	if err := client.Mail(fromAddr); err != nil {
		return fmt.Errorf("SMTP MAIL FROM failed: %w", err)
	}
	if err := client.Rcpt(msg.To); err != nil {
		return fmt.Errorf("SMTP RCPT TO failed: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA failed: %w", err)
	}
	raw := formatMIME(fromAddr, cfg.FromName, msg)
	if _, err := w.Write(raw); err != nil {
		_ = w.Close()
		return fmt.Errorf("write email body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("finalize SMTP DATA: %w", err)
	}
	_ = client.Quit()
	return nil
}

func formatMIME(fromAddr, fromName string, msg Message) []byte {
	var randBytes [12]byte
	_, _ = rand.Read(randBytes[:])
	boundary := "dbd-" + hex.EncodeToString(randBytes[:])

	fromHeader := fromAddr
	if strings.TrimSpace(fromName) != "" {
		fromHeader = fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("utf-8", strings.TrimSpace(fromName)), fromAddr)
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "From: %s\r\n", fromHeader)
	fmt.Fprintf(&buf, "To: %s\r\n", sanitizeHeader(msg.To))
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", sanitizeHeader(msg.Subject)))
	fmt.Fprintf(&buf, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)

	fmt.Fprintf(&buf, "--%s\r\n", boundary)
	fmt.Fprintf(&buf, "Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	buf.WriteString(strings.ReplaceAll(msg.TextBody, "\n", "\r\n"))
	buf.WriteString("\r\n\r\n")

	fmt.Fprintf(&buf, "--%s\r\n", boundary)
	fmt.Fprintf(&buf, "Content-Type: text/html; charset=UTF-8\r\n\r\n")
	buf.WriteString(strings.ReplaceAll(msg.HTMLBody, "\n", "\r\n"))
	buf.WriteString("\r\n\r\n")

	fmt.Fprintf(&buf, "--%s--\r\n", boundary)
	return buf.Bytes()
}

func sanitizeHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}
