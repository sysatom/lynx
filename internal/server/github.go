package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/internal/views"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/httpx"
	"golang.org/x/oauth2"
	oauthgithub "golang.org/x/oauth2/github"
)

const githubUserAPIURL = "https://api.github.com/user"

var githubHTTPClient = httpx.Client(10 * time.Second)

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
	if ident, err := fetchGitHubUser(c.Context(), githubHTTPClient, tok.AccessToken, githubUserAPIURL); err != nil {
		// The token is stored; identity can be refreshed from the Apps page.
		flog.Module("github").Warn().Msg("oauth linked; github identity could not be read")
	} else if err := a.store.UpdateOAuthMeta(c.Context(), "github", ident.Meta()); err != nil {
		flog.Module("github").Warn().Msg("oauth linked; failed to store github identity")
	} else {
		flog.Module("github").Info().Str("login", ident.Login).Msg("oauth account linked")
	}
	return c.Redirect().To("/app/apps")
}

func (a *App) handleGitHubOAuthStatus(c fiber.Ctx) error {
	d, err := a.githubConnectionData(c.Context())
	if err != nil {
		return err
	}
	body := fiber.Map{
		"enabled":     d.Enabled,
		"linked":      d.Linked,
		"login":       d.Login,
		"name":        d.Name,
		"profile_url": d.ProfileURL,
	}
	if !d.LinkedAt.IsZero() {
		body["updated_at"] = d.LinkedAt.UTC().Format(time.RFC3339)
	}
	if d.IdentityError != "" {
		body["identity_error"] = d.IdentityError
	}
	return c.JSON(body)
}

func (a *App) handleGitHubUnlink(c fiber.Ctx) error {
	conn, err := a.store.GetOAuth(c.Context(), "github")
	if err != nil {
		return err
	}
	if conn == nil {
		return fiber.NewError(fiber.StatusNotFound, "github connection not found")
	}
	a.revokeGitHubGrantBestEffort(c.Context(), conn)
	deleted, err := a.store.DeleteOAuth(c.Context(), "github")
	if err != nil {
		return err
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, "github connection not found")
	}
	flog.Module("github").Info().Msg("oauth account unlinked")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) revokeGitHubGrantBestEffort(ctx context.Context, conn *store.OAuthConnection) {
	if conn == nil || conn.AccessTokenEnc == "" || len(a.master) == 0 {
		return
	}
	clientID := a.cfg.Connectors.GitHub.ClientID
	clientSecret := a.cfg.Connectors.GitHub.ClientSecret
	if clientID == "" || clientSecret == "" {
		return
	}
	token, err := auth.Open(a.master, conn.AccessTokenEnc)
	if err != nil || token == "" {
		flog.Module("github").Warn().Msg("oauth unlink; access token could not be unsealed for remote revoke")
		return
	}
	if err := revokeGitHubAppAuthorization(ctx, githubHTTPClient, clientID, clientSecret, token, ""); err != nil {
		flog.Module("github").Warn().Msg("oauth unlink; github app authorization could not be revoked")
	}
}

func (a *App) githubConnectionData(ctx context.Context) (views.GitHubConnectionData, error) {
	d := views.GitHubConnectionData{Enabled: a.cfg.Connectors.GitHub.Enabled}
	conn, err := a.store.GetOAuth(ctx, "github")
	if err != nil {
		return d, err
	}
	if conn == nil {
		return d, nil
	}
	d.Linked = true
	d.LinkedAt = conn.UpdatedAt
	ident := githubIdentityFromMeta(conn.Meta)
	d.Login, d.Name, d.ProfileURL = ident.Login, ident.Name, ident.ProfileURL
	if ident, err := a.refreshGitHubIdentity(ctx, conn); err != nil {
		d.IdentityError = "Could not refresh the GitHub profile. Reconnect if this persists."
	} else {
		d.Login, d.Name, d.ProfileURL = ident.Login, ident.Name, ident.ProfileURL
		d.LinkedAt = time.Now().UTC()
	}
	return d, nil
}

func (a *App) refreshGitHubIdentity(ctx context.Context, conn *store.OAuthConnection) (githubIdentity, error) {
	if len(a.master) == 0 || conn == nil || conn.AccessTokenEnc == "" {
		return githubIdentity{}, errors.New("github token unavailable")
	}
	token, err := auth.Open(a.master, conn.AccessTokenEnc)
	if err != nil {
		return githubIdentity{}, err
	}
	ident, err := fetchGitHubUser(ctx, githubHTTPClient, token, githubUserAPIURL)
	if err != nil {
		return githubIdentity{}, err
	}
	if err := a.store.UpdateOAuthMeta(ctx, "github", ident.Meta()); err != nil {
		return ident, err
	}
	return ident, nil
}

func (a *App) handleGitHubWebhook(c fiber.Ctx) error {
	if !a.cfg.Connectors.GitHub.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "github disabled")
	}
	sig := c.Get("X-Hub-Signature-256")
	body := c.Body()
	secret := strings.TrimSpace(a.cfg.Connectors.GitHub.WebhookSecret)
	if secret == "" {
		flog.Module("github").Warn().Str("ip", c.IP()).Msg("webhook rejected: webhook_secret is not configured")
		return fiber.NewError(fiber.StatusUnauthorized, "webhook secret not configured")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	if _, err := mac.Write(body); err != nil {
		return err
	}
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(sig)) {
		flog.Module("github").Warn().Str("ip", c.IP()).Msg("webhook signature invalid")
		return fiber.NewError(fiber.StatusUnauthorized, "bad signature")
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
	key, keyErr := ingestIdempotencyHeader(c, "X-GitHub-Delivery")
	if keyErr != nil {
		return keyErr
	}
	if key != "" {
		if replay, ok, err := a.lookupIngestIdempotency(c, "github", key); err != nil {
			return err
		} else if ok {
			created, dup := writeResultCounts(replay)
			observeIngest(len(replay), created, dup)
			flog.Module("github").Info().Str("event", eventName).Str("type", typ).Str("external_id", ext).Msg("webhook idempotency replay")
			return c.SendStatus(http.StatusNoContent)
		}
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
		return ingestStoreError(c, err)
	}
	dup := 0
	if !res.Created {
		dup = 1
	}
	observeIngest(1, bool01(res.Created), dup)
	if key != "" {
		a.storeIngestIdempotency(c, "github", key, []event.WriteResult{res})
	}
	flog.Module("github").Info().
		Str("event", eventName).Str("type", typ).Str("external_id", ext).
		Str("raw_event_id", res.RawEventID).Bool("created", res.Created).
		Msg("webhook event stored")
	return c.SendStatus(http.StatusNoContent)
}

type githubIdentity struct {
	Login      string
	Name       string
	ProfileURL string
	ID         int64
}

func (id githubIdentity) Meta() map[string]any {
	meta := map[string]any{}
	if id.Login != "" {
		meta["login"] = id.Login
	}
	if id.Name != "" {
		meta["name"] = id.Name
	}
	if id.ProfileURL != "" {
		meta["html_url"] = id.ProfileURL
	}
	if id.ID != 0 {
		meta["id"] = id.ID
	}
	return meta
}

func githubIdentityFromMeta(meta map[string]any) githubIdentity {
	var id githubIdentity
	if meta == nil {
		return id
	}
	id.Login, _ = meta["login"].(string)
	id.Name, _ = meta["name"].(string)
	id.ProfileURL, _ = meta["html_url"].(string)
	switch v := meta["id"].(type) {
	case float64:
		id.ID = int64(v)
	case int64:
		id.ID = v
	case int:
		id.ID = int64(v)
	}
	return id
}

func fetchGitHubUser(ctx context.Context, client *http.Client, accessToken, userURL string) (githubIdentity, error) {
	if userURL == "" {
		userURL = githubUserAPIURL
	}
	if client == nil {
		client = githubHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userURL, nil)
	if err != nil {
		return githubIdentity{}, errors.New("github user request failed")
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "lynx")
	resp, err := client.Do(req)
	if err != nil {
		return githubIdentity{}, errors.New("github user request failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return githubIdentity{}, errors.New("github user request failed")
	}
	if resp.StatusCode != http.StatusOK {
		return githubIdentity{}, fmt.Errorf("github user status %d", resp.StatusCode)
	}
	var body struct {
		Login   string `json:"login"`
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		HTMLURL string `json:"html_url"`
	}
	if err := sonic.Unmarshal(raw, &body); err != nil {
		return githubIdentity{}, errors.New("github user response invalid")
	}
	if body.Login == "" {
		return githubIdentity{}, errors.New("github user response missing login")
	}
	return githubIdentity{Login: body.Login, Name: body.Name, ProfileURL: body.HTMLURL, ID: body.ID}, nil
}

const githubAppGrantURLFmt = "https://api.github.com/applications/%s/grant"

// revokeGitHubAppAuthorization deletes the OAuth app grant for this
// access token. It uses the OAuth app's client credentials, not extra
// user scopes. 204 and 404 are success (already revoked). An empty
// client id, secret, or token is a no-op.
func revokeGitHubAppAuthorization(ctx context.Context, client *http.Client, clientID, clientSecret, accessToken, grantURL string) error {
	if clientID == "" || clientSecret == "" || accessToken == "" {
		return nil
	}
	if grantURL == "" {
		grantURL = fmt.Sprintf(githubAppGrantURLFmt, url.PathEscape(clientID))
	}
	if client == nil {
		client = githubHTTPClient
	}
	body, err := sonic.Marshal(map[string]string{"access_token": accessToken})
	if err != nil {
		return errors.New("github revoke request failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, grantURL, bytes.NewReader(body))
	if err != nil {
		return errors.New("github revoke request failed")
	}
	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "lynx")
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("github revoke request failed")
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("github revoke status %d", resp.StatusCode)
}
