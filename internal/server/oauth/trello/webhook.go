package trello

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
)

func (h *Handler) Webhook(c fiber.Ctx) error {
	if !h.cfg.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "trello disabled")
	}
	secret := strings.TrimSpace(h.cfg.AppSecret)
	callback := strings.TrimSpace(h.cfg.WebhookURL)
	if secret == "" || callback == "" {
		flog.Module("trello").Warn().Str("ip", c.IP()).Msg("webhook rejected: app_secret or webhook_url is not configured")
		return fiber.NewError(fiber.StatusUnauthorized, "webhook secret not configured")
	}
	if c.Method() == http.MethodHead || c.Method() == http.MethodGet {
		// Trello sends HTTP HEAD to callbackURL when creating a webhook
		// and requires a 200 before the hook is registered.
		return c.SendStatus(http.StatusOK)
	}
	body := c.Body()
	if !trelloSignatureValid(secret, callback, c.Get("X-Trello-Webhook"), body) {
		flog.Module("trello").Warn().Str("ip", c.IP()).Msg("webhook signature invalid")
		return fiber.NewError(fiber.StatusUnauthorized, "bad signature")
	}
	if len(body) == 0 {
		return c.SendStatus(http.StatusOK)
	}
	var payload map[string]any
	if err := sonic.Unmarshal(body, &payload); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	return h.storeMappedEvent(c, payload)
}

func (h *Handler) storeMappedEvent(c fiber.Ctx, payload map[string]any) error {
	mapped, ok := trelloMapEvent(payload)
	if !ok {
		flog.Module("trello").Debug().Msg("webhook event not mapped; acknowledged")
		return c.SendStatus(http.StatusOK)
	}
	key := mapped.ExternalID
	if len(key) > oauth.MaxIdempotencyKeyLen {
		key = ""
	}
	if key != "" {
		if replay, hit, err := h.ingest.Lookup(c, "trello", key); err != nil {
			return err
		} else if hit {
			created, dup := oauth.WriteResultCounts(replay)
			h.ingest.Observe(len(replay), created, dup)
			flog.Module("trello").Info().Str("type", mapped.Type).Str("external_id", mapped.ExternalID).Msg("webhook idempotency replay")
			return c.SendStatus(http.StatusOK)
		}
	}
	raw, err := sonic.Marshal(payload)
	if err != nil {
		return err
	}
	res, err := h.events.WriteRawEvent(c.Context(), event.IngestItem{
		Source:     "trello",
		ExternalID: mapped.ExternalID,
		Type:       mapped.Type,
		Payload:    raw,
		Title:      mapped.Title,
		OccurredAt: mapped.OccurredAt,
	})
	if err != nil {
		return h.ingest.OnWriteError(c, err)
	}
	dup := 0
	if !res.Created {
		dup = 1
	}
	h.ingest.Observe(1, oauth.Bool01(res.Created), dup)
	if key != "" {
		h.ingest.Store(c, "trello", key, []event.WriteResult{res})
	}
	if mapped.Type == "trello.board.created" {
		if token := h.accessToken(c.Context()); token != "" {
			boardID, boardName := trelloBoardID(payload)
			h.ensureBoardWebhook(c.Context(), token, boardID, boardName)
		}
	}
	flog.Module("trello").Info().
		Str("type", mapped.Type).Str("external_id", mapped.ExternalID).
		Str("raw_event_id", res.RawEventID).Bool("created", res.Created).
		Msg("webhook event stored")
	return c.SendStatus(http.StatusOK)
}

func trelloSignatureValid(secret, callbackURL, header string, body []byte) bool {
	if secret == "" || callbackURL == "" || header == "" {
		return false
	}
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write(body)
	_, _ = mac.Write([]byte(callbackURL))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(want), []byte(header))
}
