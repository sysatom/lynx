// Package slack implements Slack OAuth and Events API ingest for Lynx Apps.
package slack

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
)

const slackSignatureMaxSkew = 5 * time.Minute

func (h *Handler) Events(c fiber.Ctx) error {
	if !h.cfg.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "slack disabled")
	}
	secret := strings.TrimSpace(h.cfg.SigningSecret)
	if secret == "" {
		flog.Module("slack").Warn().Str("ip", c.IP()).Msg("events rejected: signing_secret is not configured")
		return fiber.NewError(fiber.StatusUnauthorized, "signing secret not configured")
	}
	body := c.Body()
	if !slackSignatureValid(secret, c.Get("X-Slack-Request-Timestamp"), c.Get("X-Slack-Signature"), body, time.Now()) {
		flog.Module("slack").Warn().Str("ip", c.IP()).Msg("events signature invalid")
		return fiber.NewError(fiber.StatusUnauthorized, "bad signature")
	}
	var payload map[string]any
	if err := sonic.Unmarshal(body, &payload); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	if slackString(payload["type"]) == "url_verification" {
		challenge := slackString(payload["challenge"])
		if challenge == "" {
			return fiber.NewError(fiber.StatusBadRequest, "missing challenge")
		}
		return c.Status(http.StatusOK).JSON(fiber.Map{"challenge": challenge})
	}
	return h.storeMappedEvent(c, payload)
}

func (h *Handler) storeMappedEvent(c fiber.Ctx, payload map[string]any) error {
	mapped, ok := slackMapEvent(payload)
	if !ok {
		flog.Module("slack").Debug().Str("type", slackString(payload["type"])).Msg("events event not mapped; acknowledged")
		return c.SendStatus(http.StatusNoContent)
	}
	key := slackString(payload["event_id"])
	if len(key) > oauth.MaxIdempotencyKeyLen {
		key = ""
	}
	if key != "" {
		if replay, hit, err := h.ingest.Lookup(c, "slack", key); err != nil {
			return err
		} else if hit {
			created, dup := oauth.WriteResultCounts(replay)
			h.ingest.Observe(len(replay), created, dup)
			flog.Module("slack").Info().Str("type", mapped.Type).Str("external_id", mapped.ExternalID).Msg("events idempotency replay")
			return c.SendStatus(http.StatusNoContent)
		}
	}
	raw, err := sonic.Marshal(payload)
	if err != nil {
		return err
	}
	res, err := h.events.WriteRawEvent(c.Context(), event.IngestItem{
		Source:     "slack",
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
		h.ingest.Store(c, "slack", key, []event.WriteResult{res})
	}
	flog.Module("slack").Info().
		Str("type", mapped.Type).Str("external_id", mapped.ExternalID).
		Str("raw_event_id", res.RawEventID).Bool("created", res.Created).
		Msg("events event stored")
	return c.SendStatus(http.StatusNoContent)
}

func slackSignatureValid(secret, timestamp, signature string, body []byte, now time.Time) bool {
	if secret == "" || timestamp == "" || signature == "" {
		return false
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	t := time.Unix(ts, 0)
	if now.Sub(t) > slackSignatureMaxSkew || t.Sub(now) > slackSignatureMaxSkew {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("v0:" + timestamp + ":"))
	_, _ = mac.Write(body)
	want := "v0=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(want), []byte(signature))
}
