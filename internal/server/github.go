package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"golang.org/x/oauth2"
	oauthgithub "golang.org/x/oauth2/github"
)

func (a *App) githubOAuthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     a.cfg.Connectors.GitHub.ClientID,
		ClientSecret: a.cfg.Connectors.GitHub.ClientSecret,
		RedirectURL:  a.cfg.Connectors.GitHub.RedirectURL,
		// Webhooks deliver repo events; OAuth only needs identity.
		Scopes:   []string{"read:user"},
		Endpoint: oauthgithub.Endpoint,
	}
}

func (a *App) handleGitHubStart(c fiber.Ctx) error {
	if !a.cfg.Connectors.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	state := uuid.NewString()
	c.Cookie(&fiber.Cookie{Name: "lynx_oauth_state", Value: state, HTTPOnly: true, SameSite: "Lax", Path: "/"})
	u := a.githubOAuthConfig().AuthCodeURL(state)
	return c.Redirect().To(u)
}

func (a *App) handleGitHubCallback(c fiber.Ctx) error {
	if !a.cfg.Connectors.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	if c.Query("state") != c.Cookies("lynx_oauth_state") {
		return fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	tok, err := a.githubOAuthConfig().Exchange(c.Context(), c.Query("code"))
	if err != nil {
		flog.Module("github").Warn().Err(err).Msg("oauth token exchange failed")
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(a.master) == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "master key missing")
	}
	access, err := auth.Seal(a.master, tok.AccessToken)
	if err != nil {
		return err
	}
	refresh := ""
	if tok.RefreshToken != "" {
		refresh, err = auth.Seal(a.master, tok.RefreshToken)
		if err != nil {
			return err
		}
	}
	if err := a.store.UpsertOAuth(c.Context(), "github", access, refresh, []byte(`{}`)); err != nil {
		return err
	}
	flog.Module("github").Info().Msg("oauth account linked")
	return c.Redirect().To("/app/oauth")
}

func (a *App) handleGitHubWebhook(c fiber.Ctx) error {
	if !a.cfg.Connectors.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	sig := c.Get("X-Hub-Signature-256")
	body := c.Body()
	if a.cfg.Connectors.GitHub.WebhookSecret != "" {
		mac := hmac.New(sha256.New, []byte(a.cfg.Connectors.GitHub.WebhookSecret))
		if _, err := mac.Write(body); err != nil {
			return err
		}
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(want), []byte(sig)) {
			flog.Module("github").Warn().Str("ip", c.IP()).Msg("webhook signature invalid")
			return fiber.NewError(fiber.StatusUnauthorized, "bad signature")
		}
	}
	eventName := c.Get("X-GitHub-Event")
	var payload map[string]any
	if err := sonic.Unmarshal(body, &payload); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	typ, ext, title, ok := githubWebhookEvent(eventName, payload)
	if !ok {
		// Webhook events outside the mapped set are acknowledged, not ingested.
		flog.Module("github").Debug().Str("event", eventName).Msg("webhook event not mapped; acknowledged")
		return c.SendStatus(http.StatusNoContent)
	}
	raw, err := sonic.Marshal(payload)
	if err != nil {
		return err
	}
	res, err := a.events.WriteRawEvent(c.Context(), event.IngestItem{
		Source:     "github",
		ExternalID: ext,
		Type:       typ,
		Payload:    raw,
		Title:      title,
	})
	if err != nil {
		return err
	}
	flog.Module("github").Info().
		Str("event", eventName).Str("type", typ).Str("external_id", ext).
		Str("raw_event_id", res.RawEventID).Bool("created", res.Created).
		Msg("webhook event stored")
	return c.SendStatus(http.StatusNoContent)
}

// githubWebhookEvent maps a webhook delivery to a three-segment type
// and a native external ID, so a future GitHub poll deduplicates
// against webhook deliveries of the same fact.
func githubWebhookEvent(eventName string, payload map[string]any) (typ, ext, title string, ok bool) {
	switch eventName {
	case "issues":
		action, _ := payload["action"].(string)
		switch action {
		case "opened", "closed", "reopened":
		default:
			return "", "", "", false
		}
		issue, _ := payload["issue"].(map[string]any)
		id := githubID(issue["id"])
		if id == "" {
			return "", "", "", false
		}
		title, _ = issue["title"].(string)
		return "github.issue." + action, fmt.Sprintf("issue:%s:%s", id, action), title, true
	case "push":
		repo, _ := payload["repository"].(map[string]any)
		id := githubID(repo["id"])
		after, _ := payload["after"].(string)
		if id == "" || after == "" {
			return "", "", "", false
		}
		ref, _ := payload["ref"].(string)
		return "github.repo.pushed", fmt.Sprintf("push:%s:%s", id, after), "Push to " + ref, true
	default:
		return "", "", "", false
	}
}

func githubID(v any) string {
	switch id := v.(type) {
	case float64:
		return fmt.Sprintf("%d", int64(id))
	case string:
		return id
	default:
		return ""
	}
}
