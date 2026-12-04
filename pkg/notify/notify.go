// Package notify delivers notifications to in-app and external channels.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"resty.dev/v3"
)

// TestTitle and TestBody are the fixed probe sent by a channel test.
const (
	TestTitle = "Lynx test"
	TestBody  = "This is a test notification from Lynx."
)

// ChannelKind identifies a delivery mechanism.
type ChannelKind string

const (
	KindInApp   ChannelKind = "inapp"
	KindWebhook ChannelKind = "webhook"
	KindNtfy    ChannelKind = "ntfy"
	KindEmail   ChannelKind = "email"
)

// InAppStore persists in-app notifications.
type InAppStore interface {
	InsertNotification(ctx context.Context, id, title, body string) error
}

// Channel is a configured destination.
type Channel struct {
	ID      string
	Name    string
	Kind    ChannelKind
	Config  json.RawMessage
	Enabled bool
}

// ListChannelsFunc loads enabled notify channels from storage.
type ListChannelsFunc func(ctx context.Context) ([]Channel, error)

// Service sends notifications with simple per-channel throttling
// and optional quiet-hours / storm governance.
type Service struct {
	inapp    InAppStore
	list     ListChannelsFunc
	client   *resty.Client
	mu       sync.Mutex
	lastSent map[string]time.Time
	minGap   time.Duration
	settings SettingsStore
	holds    HoldStore
	now      func() time.Time
}

// NewService constructs a notify service.
func NewService(inapp InAppStore, list ListChannelsFunc) *Service {
	return &Service{
		inapp:    inapp,
		list:     list,
		client:   resty.New().SetTimeout(10 * time.Second),
		lastSent: map[string]time.Time{},
		minGap:   2 * time.Second,
		now:      time.Now,
	}
}

// Notify implements pipeline.Notifier.
func (s *Service) Notify(ctx context.Context, title, body, channelID string) error {
	if channelID == "" {
		return s.inapp.InsertNotification(ctx, uuid.NewString(), title, body)
	}
	channels, err := s.list(ctx)
	if err != nil {
		return err
	}
	for _, ch := range channels {
		if ch.ID != channelID && ch.Name != channelID {
			continue
		}
		if !ch.Enabled {
			return errors.New("channel disabled")
		}
		now := s.now()
		held, herr := s.maybeHold(ctx, ch, title, body, now)
		if herr != nil {
			return herr
		}
		if held {
			return nil
		}
		if !s.allow(ch.ID) {
			return nil
		}
		if err := s.deliver(ctx, ch, title, body); err != nil {
			return err
		}
		return s.recordDelivery(ctx, ch, title, now)
	}
	return errors.New("channel not found")
}

// Test delivers title and body to ch through the same path as Notify,
// without looking the channel up, checking Enabled, applying the send
// throttle, or quiet-hours / storm governance. The channel does not
// need to be stored.
func (s *Service) Test(ctx context.Context, ch Channel, title, body string) error {
	return s.deliver(ctx, ch, title, body)
}

func (s *Service) allow(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.lastSent[id]; ok && time.Since(t) < s.minGap {
		return false
	}
	s.lastSent[id] = time.Now()
	return true
}

func (s *Service) deliver(ctx context.Context, ch Channel, title, body string) error {
	switch ch.Kind {
	case KindInApp:
		return s.inapp.InsertNotification(ctx, uuid.NewString(), title, body)
	case KindWebhook:
		var cfg struct {
			URL string `json:"url"`
		}
		if err := sonic.Unmarshal(ch.Config, &cfg); err != nil {
			return fmt.Errorf("webhook config: %w", err)
		}
		payload, err := sonic.Marshal(map[string]string{"title": title, "body": body})
		if err != nil {
			return err
		}
		return s.post(ctx, "webhook", cfg.URL,
			map[string]string{"Content-Type": "application/json"}, payload)
	case KindNtfy:
		var cfg struct {
			URL   string `json:"url"`
			Topic string `json:"topic"`
		}
		if err := sonic.Unmarshal(ch.Config, &cfg); err != nil {
			return fmt.Errorf("ntfy config: %w", err)
		}
		endpoint := strings.TrimRight(cfg.URL, "/") + "/" + cfg.Topic
		return s.post(ctx, "ntfy", endpoint, map[string]string{"Title": title}, body)
	case KindEmail:
		var cfg struct {
			SMTP     string `json:"smtp"`
			From     string `json:"from"`
			To       string `json:"to"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := sonic.Unmarshal(ch.Config, &cfg); err != nil {
			return fmt.Errorf("email config: %w", err)
		}
		host := cfg.SMTP
		if i := strings.IndexByte(cfg.SMTP, ':'); i >= 0 {
			host = cfg.SMTP[:i]
		}
		msg := []byte("To: " + cfg.To + "\r\nSubject: " + title + "\r\n\r\n" + body)
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, host)
		return smtp.SendMail(cfg.SMTP, auth, cfg.From, []string{cfg.To}, msg)
	default:
		return fmt.Errorf("unknown channel kind %q", ch.Kind)
	}
}

// post sends one delivery request; any 3xx+ status is a delivery failure.
// No retries: a retried webhook would duplicate the notification.
func (s *Service) post(ctx context.Context, kind, url string, headers map[string]string, body any) error {
	resp, err := s.client.R().
		SetContext(ctx).
		SetHeaders(headers).
		SetBody(body).
		Post(url)
	if err != nil {
		return err
	}
	if resp.StatusCode() >= 300 {
		return fmt.Errorf("%s status %d", kind, resp.StatusCode())
	}
	return nil
}
