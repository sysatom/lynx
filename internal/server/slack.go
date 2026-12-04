package server

import (
	"context"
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
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/httpx"
)

const (
	slackOAuthStateCookie = "lynx_oauth_state_slack"
	slackOAuthProvider    = "slack"
)

var (
	slackAuthorizeURL   = "https://slack.com/oauth/v2/authorize"
	slackOAuthAccessURL = "https://slack.com/api/oauth.v2.access"
	slackAuthTestURL    = "https://slack.com/api/auth.test"
	slackAuthRevokeURL  = "https://slack.com/api/auth.revoke"
	slackHTTPClient     = httpx.Client(10 * time.Second)
)

func (a *App) slackAuthorizeURL(state string) string {
	cfg := a.cfg.Connectors.Slack
	q := url.Values{}
	q.Set("client_id", cfg.ClientID)
	q.Set("scope", strings.Join(cfg.BotScopes(), ","))
	if cfg.RedirectURL != "" {
		q.Set("redirect_uri", cfg.RedirectURL)
	}
	q.Set("state", state)
	return slackAuthorizeURL + "?" + q.Encode()
}

func (a *App) handleSlackStart(c fiber.Ctx) error {
	if !a.cfg.Connectors.Slack.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "slack disabled")
	}
	state := uuid.NewString()
	c.Cookie(&fiber.Cookie{Name: slackOAuthStateCookie, Value: state, HTTPOnly: true, SameSite: "Lax", Path: "/"})
	return c.Redirect().To(a.slackAuthorizeURL(state))
}

func (a *App) handleSlackCallback(c fiber.Ctx) error {
	if !a.cfg.Connectors.Slack.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "slack disabled")
	}
	if c.Query("state") != c.Cookies(slackOAuthStateCookie) {
		return fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	tok, ident, err := slackExchangeAccess(c.Context(), slackHTTPClient, a.cfg.Connectors.Slack, c.Query("code"), slackOAuthAccessURL)
	if err != nil {
		flog.Module("slack").Warn().Err(err).Msg("oauth token exchange failed")
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(a.master) == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "master key missing")
	}
	access, err := auth.Seal(a.master, tok)
	if err != nil {
		return err
	}
	if err := a.store.UpsertOAuth(c.Context(), slackOAuthProvider, access, "", []byte(`{}`)); err != nil {
		return err
	}
	if refreshed, err := slackAuthTest(c.Context(), slackHTTPClient, tok, slackAuthTestURL); err != nil {
		flog.Module("slack").Warn().Msg("oauth linked; slack workspace could not be confirmed")
	} else {
		ident = refreshed
	}
	if err := a.store.UpdateOAuthMeta(c.Context(), slackOAuthProvider, ident.Meta()); err != nil {
		flog.Module("slack").Warn().Msg("oauth linked; failed to store slack workspace identity")
	}
	flog.Module("slack").Info().Str("team_id", ident.TeamID).Str("team", ident.TeamName).Msg("oauth workspace linked")
	return c.Redirect().To("/app/apps")
}

func (a *App) handleSlackOAuthStatus(c fiber.Ctx) error {
	d, err := a.slackConnectionData(c.Context())
	if err != nil {
		return err
	}
	body := fiber.Map{
		"enabled":   d.Enabled,
		"linked":    d.Linked,
		"team_id":   d.TeamID,
		"team_name": d.TeamName,
		"team_url":  d.TeamURL,
	}
	if !d.LinkedAt.IsZero() {
		body["updated_at"] = d.LinkedAt.UTC().Format(time.RFC3339)
	}
	if d.IdentityError != "" {
		body["identity_error"] = d.IdentityError
	}
	return c.JSON(body)
}

func (a *App) handleSlackUnlink(c fiber.Ctx) error {
	conn, err := a.store.GetOAuth(c.Context(), slackOAuthProvider)
	if err != nil {
		return err
	}
	if conn == nil {
		return fiber.NewError(fiber.StatusNotFound, "slack connection not found")
	}
	a.revokeSlackGrantBestEffort(c.Context(), conn)
	deleted, err := a.store.DeleteOAuth(c.Context(), slackOAuthProvider)
	if err != nil {
		return err
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, "slack connection not found")
	}
	flog.Module("slack").Info().Msg("oauth workspace unlinked")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) revokeSlackGrantBestEffort(ctx context.Context, conn *store.OAuthConnection) {
	if conn == nil || conn.AccessTokenEnc == "" || len(a.master) == 0 {
		return
	}
	token, err := auth.Open(a.master, conn.AccessTokenEnc)
	if err != nil || token == "" {
		flog.Module("slack").Warn().Msg("oauth unlink; access token could not be unsealed for remote revoke")
		return
	}
	if err := slackRevokeToken(ctx, slackHTTPClient, token, slackAuthRevokeURL); err != nil {
		flog.Module("slack").Warn().Msg("oauth unlink; slack token could not be revoked")
	}
}

func (a *App) slackConnectionData(ctx context.Context) (views.SlackConnectionData, error) {
	d := views.SlackConnectionData{Enabled: a.cfg.Connectors.Slack.Enabled}
	conn, err := a.store.GetOAuth(ctx, slackOAuthProvider)
	if err != nil {
		return d, err
	}
	if conn == nil {
		return d, nil
	}
	d.Linked = true
	d.LinkedAt = conn.UpdatedAt
	ident := slackIdentityFromMeta(conn.Meta)
	d.TeamID, d.TeamName, d.TeamURL = ident.TeamID, ident.TeamName, ident.TeamURL
	if ident, err := a.refreshSlackIdentity(ctx, conn); err != nil {
		d.IdentityError = "Could not refresh the Slack workspace. Reconnect if this persists."
	} else {
		d.TeamID, d.TeamName, d.TeamURL = ident.TeamID, ident.TeamName, ident.TeamURL
		d.LinkedAt = time.Now().UTC()
	}
	return d, nil
}

func (a *App) refreshSlackIdentity(ctx context.Context, conn *store.OAuthConnection) (slackIdentity, error) {
	if len(a.master) == 0 || conn == nil || conn.AccessTokenEnc == "" {
		return slackIdentity{}, errors.New("slack token unavailable")
	}
	token, err := auth.Open(a.master, conn.AccessTokenEnc)
	if err != nil {
		return slackIdentity{}, err
	}
	ident, err := slackAuthTest(ctx, slackHTTPClient, token, slackAuthTestURL)
	if err != nil {
		return slackIdentity{}, err
	}
	if err := a.store.UpdateOAuthMeta(ctx, slackOAuthProvider, ident.Meta()); err != nil {
		return ident, err
	}
	return ident, nil
}

type slackIdentity struct {
	TeamID    string
	TeamName  string
	TeamURL   string
	BotUserID string
	AppID     string
}

func (id slackIdentity) Meta() map[string]any {
	meta := map[string]any{}
	if id.TeamID != "" {
		meta["team_id"] = id.TeamID
	}
	if id.TeamName != "" {
		meta["team_name"] = id.TeamName
	}
	if id.TeamURL != "" {
		meta["team_url"] = id.TeamURL
	}
	if id.BotUserID != "" {
		meta["bot_user_id"] = id.BotUserID
	}
	if id.AppID != "" {
		meta["app_id"] = id.AppID
	}
	return meta
}

func slackIdentityFromMeta(meta map[string]any) slackIdentity {
	var id slackIdentity
	if meta == nil {
		return id
	}
	id.TeamID = slackString(meta["team_id"])
	id.TeamName = slackString(meta["team_name"])
	id.TeamURL = slackString(meta["team_url"])
	id.BotUserID = slackString(meta["bot_user_id"])
	id.AppID = slackString(meta["app_id"])
	return id
}

func slackExchangeAccess(ctx context.Context, client *http.Client, cfg config.SlackConfig, code, tokenURL string) (string, slackIdentity, error) {
	if strings.TrimSpace(code) == "" {
		return "", slackIdentity{}, errors.New("missing oauth code")
	}
	if tokenURL == "" {
		tokenURL = slackOAuthAccessURL
	}
	if client == nil {
		client = slackHTTPClient
	}
	form := url.Values{}
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)
	form.Set("code", code)
	if cfg.RedirectURL != "" {
		form.Set("redirect_uri", cfg.RedirectURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", slackIdentity{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return "", slackIdentity{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", slackIdentity{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", slackIdentity{}, fmt.Errorf("slack oauth exchange status %d", resp.StatusCode)
	}
	var parsed struct {
		OK          bool   `json:"ok"`
		Error       string `json:"error"`
		AccessToken string `json:"access_token"`
		BotUserID   string `json:"bot_user_id"`
		AppID       string `json:"app_id"`
		Team        struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"team"`
	}
	if err := sonic.Unmarshal(body, &parsed); err != nil {
		return "", slackIdentity{}, errors.New("invalid slack oauth response")
	}
	if !parsed.OK || parsed.AccessToken == "" {
		if parsed.Error != "" {
			return "", slackIdentity{}, fmt.Errorf("slack oauth exchange: %s", parsed.Error)
		}
		return "", slackIdentity{}, errors.New("slack oauth exchange failed")
	}
	ident := slackIdentity{
		TeamID:    parsed.Team.ID,
		TeamName:  parsed.Team.Name,
		BotUserID: parsed.BotUserID,
		AppID:     parsed.AppID,
	}
	return parsed.AccessToken, ident, nil
}

func slackAuthTest(ctx context.Context, client *http.Client, token, testURL string) (slackIdentity, error) {
	if token == "" {
		return slackIdentity{}, errors.New("missing slack token")
	}
	if testURL == "" {
		testURL = slackAuthTestURL
	}
	if client == nil {
		client = slackHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, testURL, nil)
	if err != nil {
		return slackIdentity{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return slackIdentity{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return slackIdentity{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return slackIdentity{}, fmt.Errorf("slack auth.test status %d", resp.StatusCode)
	}
	var parsed struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		URL    string `json:"url"`
		Team   string `json:"team"`
		TeamID string `json:"team_id"`
		UserID string `json:"user_id"`
		BotID  string `json:"bot_id"`
	}
	if err := sonic.Unmarshal(body, &parsed); err != nil {
		return slackIdentity{}, errors.New("invalid slack auth.test response")
	}
	if !parsed.OK {
		if parsed.Error != "" {
			return slackIdentity{}, fmt.Errorf("slack auth.test: %s", parsed.Error)
		}
		return slackIdentity{}, errors.New("slack auth.test failed")
	}
	return slackIdentity{
		TeamID:    parsed.TeamID,
		TeamName:  parsed.Team,
		TeamURL:   parsed.URL,
		BotUserID: parsed.UserID,
	}, nil
}

func slackRevokeToken(ctx context.Context, client *http.Client, token, revokeURL string) error {
	if token == "" {
		return nil
	}
	if revokeURL == "" {
		revokeURL = slackAuthRevokeURL
	}
	if client == nil {
		client = slackHTTPClient
	}
	form := url.Values{}
	form.Set("token", token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, revokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("slack auth.revoke status %d", resp.StatusCode)
	}
	var parsed struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := sonic.Unmarshal(body, &parsed); err != nil {
		return errors.New("invalid slack auth.revoke response")
	}
	if !parsed.OK && parsed.Error != "token_revoked" && parsed.Error != "invalid_auth" {
		if parsed.Error != "" {
			return fmt.Errorf("slack auth.revoke: %s", parsed.Error)
		}
		return errors.New("slack auth.revoke failed")
	}
	return nil
}
