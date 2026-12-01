package auth

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type LogMailer struct{}

func (LogMailer) SendVerification(ctx context.Context, email, link string) error {
	slog.InfoContext(ctx, "verification email (SMTP not configured)", "to", email, "link", link)
	return nil
}

func (LogMailer) SendPasswordReset(ctx context.Context, email, link string) error {
	slog.InfoContext(ctx, "password reset email (SMTP not configured)", "to", email, "link", link)
	return nil
}

type SMTPMailer struct {
	Addr     string
	From     string
	Username string
	Password string
}

func (m SMTPMailer) SendVerification(_ context.Context, email, link string) error {
	body := strings.Join([]string{
		"Вітаємо в Тамагочі!",
		"",
		"Щоб підтвердити адресу електронної пошти, відкрийте посилання:",
		link,
		"",
		"Посилання дійсне 48 годин. Якщо ви не реєструвалися, просто проігноруйте цей лист.",
	}, "\r\n")
	return m.send(email, "Підтвердження адреси електронної пошти", body)
}

func (m SMTPMailer) SendPasswordReset(_ context.Context, email, link string) error {
	body := strings.Join([]string{
		"Вітаємо!",
		"",
		"Хтось (сподіваємося, ви) попросив скинути пароль до Тамагочі. Щоб задати новий пароль, відкрийте посилання:",
		link,
		"",
		"Посилання дійсне 1 годину і спрацює лише один раз. Якщо ви не просили скинути пароль, просто проігноруйте цей лист: старий пароль залишиться.",
	}, "\r\n")
	return m.send(email, "Скидання пароля в Тамагочі", body)
}

func (m SMTPMailer) send(to, subject, body string) error {
	if strings.ContainsAny(to, "\r\n") {
		return fmt.Errorf("invalid recipient %q", to)
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM: %w", err)
	}
	msg := strings.Join([]string{
		"From: " + from.String(),
		"To: " + to,
		"Subject: =?UTF-8?B?" + base64Std(subject) + "?=",
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
		"",
		body,
	}, "\r\n")
	var auth smtp.Auth
	if m.Username != "" {
		host, _, err := net.SplitHostPort(m.Addr)
		if err != nil {
			return fmt.Errorf("smtp address: %w", err)
		}
		auth = smtp.PlainAuth("", m.Username, m.Password, host)
	}
	if err := smtp.SendMail(m.Addr, auth, from.Address, []string{to}, []byte(msg)); err != nil {
		return fmt.Errorf("send mail to %s: %w", to, err)
	}
	return nil
}

func base64Std(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
