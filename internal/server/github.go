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
	"golang.org/x/oauth2"
	oauthgithub "golang.org/x/oauth2/github"
)

func (a *App) githubOAuthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     a.cfg.GitHub.ClientID,
		ClientSecret: a.cfg.GitHub.ClientSecret,
		RedirectURL:  a.cfg.GitHub.RedirectURL,
		// Webhooks deliver repo events; OAuth only needs identity.
		Scopes:   []string{"read:user"},
		Endpoint: oauthgithub.Endpoint,
	}
}

func (a *App) handleGitHubStart(c fiber.Ctx) error {
	if !a.cfg.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	state := uuid.NewString()
	c.Cookie(&fiber.Cookie{Name: "lynx_oauth_state", Value: state, HTTPOnly: true, SameSite: "Lax", Path: "/"})
	u := a.githubOAuthConfig().AuthCodeURL(state)
	return c.Redirect().To(u)
}

func (a *App) handleGitHubCallback(c fiber.Ctx) error {
	if !a.cfg.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	if c.Query("state") != c.Cookies("lynx_oauth_state") {
		return fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	tok, err := a.githubOAuthConfig().Exchange(c.Context(), c.Query("code"))
	if err != nil {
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
	return c.Redirect().To("/app/oauth")
}

func (a *App) handleGitHubWebhook(c fiber.Ctx) error {
	if !a.cfg.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	sig := c.Get("X-Hub-Signature-256")
	body := c.Body()
	if a.cfg.GitHub.WebhookSecret != "" {
		mac := hmac.New(sha256.New, []byte(a.cfg.GitHub.WebhookSecret))
		if _, err := mac.Write(body); err != nil {
			return err
		}
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(want), []byte(sig)) {
			return fiber.NewError(fiber.StatusUnauthorized, "bad signature")
		}
	}
	eventName := c.Get("X-GitHub-Event")
	var payload map[string]any
	if err := sonic.Unmarshal(body, &payload); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid json")
	}
	ext := fmt.Sprintf("%s:%s", eventName, c.Get("X-GitHub-Delivery"))
	raw, err := sonic.Marshal(payload)
	if err != nil {
		return err
	}
	title := eventName
	if issue, ok := payload["issue"].(map[string]any); ok {
		title = fmt.Sprintf("%v", issue["title"])
	}
	typ := "github.push"
	if eventName == "issues" {
		typ = "github.issue"
	}
	_, err = a.events.WriteRawEvent(c.Context(), event.IngestItem{
		Source:     "github",
		ExternalID: ext,
		Type:       typ,
		Payload:    raw,
		Title:      title,
	})
	if err != nil {
		return err
	}
	return c.SendStatus(http.StatusNoContent)
}
