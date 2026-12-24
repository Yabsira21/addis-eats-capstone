// Package notify handles asynchronous order notifications behind a Notifier interface.
package notify

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"sync"
)

// Notification represents a single outbound message.
type Notification struct {
	Key       string
	Recipient string
	Template  string
	Subject   string
	Data      map[string]any
}

// Notifier delivers a Notification.
type Notifier interface {
	Send(ctx context.Context, n Notification) error
}

// LogNotifier writes notifications to structured logs (default offline adapter).
type LogNotifier struct {
	logger *slog.Logger
}

func NewLogNotifier(logger *slog.Logger) *LogNotifier {
	return &LogNotifier{logger: logger}
}

func (l *LogNotifier) Send(_ context.Context, n Notification) error {
	l.logger.Info("notification dispatched",
		"key", n.Key,
		"recipient", n.Recipient,
		"template", n.Template,
		"subject", n.Subject,
	)
	return nil
}

// SMTPNotifier sends plain-text emails to a configured SMTP relay.
type SMTPNotifier struct {
	addr string
	from string
}

func NewSMTPNotifier(host string, port int, from string) *SMTPNotifier {
	return &SMTPNotifier{
		addr: fmt.Sprintf("%s:%d", host, port),
		from: from,
	}
}

func (s *SMTPNotifier) Send(_ context.Context, n Notification) error {
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\nTemplate: %s\r\nData: %v\r\n",
		s.from, n.Recipient, n.Subject, n.Template, n.Data)
	return smtp.SendMail(s.addr, nil, s.from, []string{n.Recipient}, []byte(msg))
}

// Outbox buffers notifications with idempotency keys and drains them asynchronously.
type Outbox struct {
	mu       sync.Mutex
	notifier Notifier
	pending  []Notification
	sentKeys map[string]struct{}
	maxSize  int
}

// NewOutbox creates a bounded idempotent Outbox.
func NewOutbox(n Notifier, maxSize int) *Outbox {
	if maxSize <= 0 {
		maxSize = 500
	}
	return &Outbox{
		notifier: n,
		sentKeys: make(map[string]struct{}),
		maxSize:  maxSize,
	}
}

// Enqueue adds n if its key has not been seen and the outbox is below capacity.
func (o *Outbox) Enqueue(n Notification) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if n.Key != "" {
		if _, exists := o.sentKeys[n.Key]; exists {
			return false
		}
	}
	if len(o.pending) >= o.maxSize {
		return false
	}
	if n.Key != "" {
		o.sentKeys[n.Key] = struct{}{}
	}
	o.pending = append(o.pending, n)
	return true
}

// Drain delivers all currently queued notifications.
func (o *Outbox) Drain(ctx context.Context) int {
	o.mu.Lock()
	batch := o.pending
	o.pending = nil
	o.mu.Unlock()

	delivered := 0
	for _, n := range batch {
		if err := o.notifier.Send(ctx, n); err == nil {
			delivered++
		}
	}
	return delivered
}
