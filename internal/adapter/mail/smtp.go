// Package mail delivers authentication codes to a trusted SMTP relay.
package mail

import (
	"context"
	"errors"
	"fmt"
	"net"
	stdmail "net/mail"
	"net/smtp"
	"strings"
	"time"

	d "github.com/beastixq/marketplace/internal/model/v2"
)

type SMTP struct {
	addr    string
	from    string
	timeout time.Duration
}

func NewSMTP(addr, from string, timeout time.Duration) *SMTP {
	return &SMTP{addr: addr, from: from, timeout: timeout}
}

func bareAddress(address string) bool {
	parsed, err := stdmail.ParseAddress(address)
	return err == nil && parsed.Address == address && !strings.ContainsAny(address, "\r\n")
}

func (s *SMTP) SendCode(ctx context.Context, to string, purpose d.ChallengePurpose, id, code string, expiresAt time.Time) error {
	if !bareAddress(s.from) || !bareAddress(to) {
		return errors.New("invalid mail address")
	}
	subject := "Marketplace sign-in code"
	if purpose == d.RecoveryChallenge {
		subject = "Marketplace recovery code"
	}
	// The relay is inside the trusted deployment network (Mailpit on the test stand).
	deadline := time.Now().Add(s.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(s.addr)
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.Mail(s.from); err != nil {
		return err
	}
	if err = c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nCode: %s\r\nReference: %s\r\nValid until: %s UTC.\r\n", s.from, to, subject, code, id, expiresAt.UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	// DATA has been accepted by the relay; a failed QUIT cannot undo that.
	_ = c.Quit()
	return nil
}
