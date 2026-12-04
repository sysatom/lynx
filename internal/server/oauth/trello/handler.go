// Package trello implements Trello OAuth 1.0a and webhook ingest for Lynx Apps.
package trello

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
	oauth "github.com/sysatom/lynx/internal/server/oauth"
	"github.com/sysatom/lynx/internal/store"
	views "github.com/sysatom/lynx/internal/views/pages"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/event"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/pkg/httpx"
)

// Handler serves Trello OAuth 1.0a and webhook routes for the Lynx Apps page.
type Handler struct {
	cfg    config.TrelloConfig
	store  *store.Store
	events *event.Service
	master []byte
	ingest oauth.IngestHooks
}

// New constructs a Trello OAuth/webhook handler.
func New(cfg config.TrelloConfig, st *store.Store, events *event.Service, master []byte, ingest oauth.IngestHooks) *Handler {
	return &Handler{cfg: cfg, store: st, events: events, master: master, ingest: ingest}
}

const (
	trelloOAuthStateCookie = "lynx_oauth_state_trello"
	trelloOAuthProvider    = "trello"
	trelloHookDescription  = "Lynx"
	trelloAPIBase          = "https://api.trello.com/1"
)

var (
	trelloMemberURL  = trelloAPIBase + "/members/me"
	trelloBoardsURL  = trelloAPIBase + "/members/me/boards"
	trelloHTTPClient = httpx.Client(15 * time.Second)
)

type trelloRequestState struct {
	State  string `json:"state"`
	Token  string `json:"token"`
	Secret string `json:"secret"`
}

func (h *Handler) oauth1() trelloOAuth1 {
	return trelloOAuth1{
		ConsumerKey:    h.cfg.APIKey,
		ConsumerSecret: h.cfg.AppSecret,
		Client:         trelloHTTPClient,
	}
}

func (h *Handler) Start(c fiber.Ctx) error {
	if !h.cfg.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "trello disabled")
	}
	if strings.TrimSpace(h.cfg.APIKey) == "" || strings.TrimSpace(h.cfg.AppSecret) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "trello api_key and app_secret are required")
	}
	if len(h.master) == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "master key missing")
	}
	state := uuid.NewString()
	callback := strings.TrimSpace(h.cfg.RedirectURL)
	reqTok, err := h.oauth1().RequestToken(c.Context(), callback)
	if err != nil {
		flog.Module("trello").Warn().Err(err).Msg("oauth request token failed")
		return fiber.NewError(fiber.StatusBadGateway, "trello request token failed")
	}
	payload, err := sonic.Marshal(trelloRequestState{State: state, Token: reqTok.Token, Secret: reqTok.Secret})
	if err != nil {
		return err
	}
	sealed, err := auth.Seal(h.master, string(payload))
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{Name: trelloOAuthStateCookie, Value: sealed, HTTPOnly: true, SameSite: "Lax", Path: "/"})
	return c.Redirect().To(trelloAuthorizeURL(reqTok.Token, "Lynx", "read", h.cfg.TokenExpiration()))
}

func (h *Handler) readRequestState(c fiber.Ctx) (trelloRequestState, error) {
	var empty trelloRequestState
	if strings.TrimSpace(c.Cookies(trelloOAuthStateCookie)) == "" {
		return empty, fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	if len(h.master) == 0 {
		return empty, fiber.NewError(fiber.StatusInternalServerError, "master key missing")
	}
	raw, err := auth.Open(h.master, c.Cookies(trelloOAuthStateCookie))
	if err != nil || raw == "" {
		return empty, fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	var st trelloRequestState
	if err := sonic.Unmarshal([]byte(raw), &st); err != nil || st.State == "" || st.Token == "" {
		return empty, fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	return st, nil
}

func (h *Handler) Callback(c fiber.Ctx) error {
	if !h.cfg.Enabled {
		return fiber.NewError(fiber.StatusNotFound, "trello disabled")
	}
	st, err := h.readRequestState(c)
	if err != nil {
		return err
	}
	// CSRF: the sealed cookie is the state. The request token in the
	// callback must match the one we started with.
	if c.Query("oauth_token") != st.Token {
		return fiber.NewError(fiber.StatusBadRequest, "state mismatch")
	}
	verifier := c.Query("oauth_verifier")
	if verifier == "" {
		return fiber.NewError(fiber.StatusBadRequest, "missing oauth verifier")
	}
	access, err := h.oauth1().AccessToken(c.Context(), oauth1Token{Token: st.Token, Secret: st.Secret}, verifier)
	if err != nil {
		flog.Module("trello").Warn().Err(err).Msg("oauth access token failed")
		return fiber.NewError(fiber.StatusBadRequest, "trello access token failed")
	}
	if len(h.master) == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "master key missing")
	}
	encTok, err := auth.Seal(h.master, access.Token)
	if err != nil {
		return err
	}
	encSecret := ""
	if access.Secret != "" {
		encSecret, err = auth.Seal(h.master, access.Secret)
		if err != nil {
			return err
		}
	}
	if err := h.store.UpsertOAuth(c.Context(), trelloOAuthProvider, encTok, encSecret, []byte(`{}`)); err != nil {
		return err
	}
	ident, identErr := trelloFetchMember(c.Context(), trelloHTTPClient, h.cfg.APIKey, access.Token, trelloMemberURL)
	if identErr != nil {
		flog.Module("trello").Warn().Msg("oauth linked; trello member could not be read")
	} else {
		hookIDs, hookErr := h.syncWebhooks(c.Context(), access.Token, ident)
		ident.WebhookIDs = hookIDs
		if hookErr != nil {
			ident.HookError = "Could not register Trello webhooks. Reconnect if this persists."
			flog.Module("trello").Warn().Err(hookErr).Msg("oauth linked; webhook registration failed")
		}
		if err := h.store.UpdateOAuthMeta(c.Context(), trelloOAuthProvider, ident.Meta()); err != nil {
			flog.Module("trello").Warn().Msg("oauth linked; failed to store trello identity")
		}
	}
	flog.Module("trello").Info().Str("username", ident.Username).Str("member_id", ident.MemberID).Msg("oauth account linked")
	return c.Redirect().To("/app/apps")
}

func (h *Handler) Status(c fiber.Ctx) error {
	d, err := h.ConnectionData(c.Context())
	if err != nil {
		return err
	}
	body := fiber.Map{
		"enabled":     d.Enabled,
		"linked":      d.Linked,
		"username":    d.Username,
		"full_name":   d.FullName,
		"member_id":   d.MemberID,
		"board_hooks": d.BoardHooks,
	}
	if !d.LinkedAt.IsZero() {
		body["updated_at"] = d.LinkedAt.UTC().Format(time.RFC3339)
	}
	if d.IdentityError != "" {
		body["identity_error"] = d.IdentityError
	}
	return c.JSON(body)
}

func (h *Handler) Unlink(c fiber.Ctx) error {
	conn, err := h.store.GetOAuth(c.Context(), trelloOAuthProvider)
	if err != nil {
		return err
	}
	if conn == nil {
		return fiber.NewError(fiber.StatusNotFound, "trello connection not found")
	}
	h.revokeGrantBestEffort(c.Context(), conn)
	deleted, err := h.store.DeleteOAuth(c.Context(), trelloOAuthProvider)
	if err != nil {
		return err
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, "trello connection not found")
	}
	flog.Module("trello").Info().Msg("oauth account unlinked")
	return c.JSON(fiber.Map{"ok": true})
}

func (h *Handler) revokeGrantBestEffort(ctx context.Context, conn *store.OAuthConnection) {
	if conn == nil || conn.AccessTokenEnc == "" || len(h.master) == 0 {
		return
	}
	token, err := auth.Open(h.master, conn.AccessTokenEnc)
	if err != nil || token == "" {
		flog.Module("trello").Warn().Msg("oauth unlink; access token could not be unsealed for remote revoke")
		return
	}
	h.deleteWebhooksBestEffort(ctx, token, trelloIdentityFromMeta(conn.Meta).WebhookIDs)
	if err := trelloDeleteToken(ctx, trelloHTTPClient, h.cfg.APIKey, token); err != nil {
		flog.Module("trello").Warn().Msg("oauth unlink; trello token could not be revoked")
	}
}

func (h *Handler) ConnectionData(ctx context.Context) (views.TrelloConnectionData, error) {
	d := views.TrelloConnectionData{Enabled: h.cfg.Enabled}
	conn, err := h.store.GetOAuth(ctx, trelloOAuthProvider)
	if err != nil {
		return d, err
	}
	if conn == nil {
		return d, nil
	}
	d.Linked = true
	d.LinkedAt = conn.UpdatedAt
	ident := trelloIdentityFromMeta(conn.Meta)
	d.Username, d.FullName, d.MemberID, d.ProfileURL = ident.Username, ident.FullName, ident.MemberID, ident.ProfileURL
	d.BoardHooks = len(ident.WebhookIDs)
	if ident.HookError != "" {
		d.IdentityError = ident.HookError
	}
	if ident, err := h.refreshIdentity(ctx, conn); err != nil {
		if d.IdentityError == "" {
			d.IdentityError = "Could not refresh the Trello account. Reconnect if this persists."
		}
	} else {
		d.Username, d.FullName, d.MemberID, d.ProfileURL = ident.Username, ident.FullName, ident.MemberID, ident.ProfileURL
		d.BoardHooks = len(ident.WebhookIDs)
		if ident.HookError != "" {
			d.IdentityError = ident.HookError
		} else {
			d.IdentityError = ""
		}
		d.LinkedAt = time.Now().UTC()
	}
	return d, nil
}

func (h *Handler) refreshIdentity(ctx context.Context, conn *store.OAuthConnection) (trelloIdentity, error) {
	if len(h.master) == 0 || conn == nil || conn.AccessTokenEnc == "" {
		return trelloIdentity{}, errors.New("trello token unavailable")
	}
	token, err := auth.Open(h.master, conn.AccessTokenEnc)
	if err != nil {
		return trelloIdentity{}, err
	}
	ident, err := trelloFetchMember(ctx, trelloHTTPClient, h.cfg.APIKey, token, trelloMemberURL)
	if err != nil {
		return trelloIdentity{}, err
	}
	prev := trelloIdentityFromMeta(conn.Meta)
	ident.WebhookIDs = prev.WebhookIDs
	ident.HookError = prev.HookError
	if err := h.store.UpdateOAuthMeta(ctx, trelloOAuthProvider, ident.Meta()); err != nil {
		return ident, err
	}
	return ident, nil
}

type trelloIdentity struct {
	MemberID   string
	Username   string
	FullName   string
	ProfileURL string
	WebhookIDs []string
	HookError  string
}

func (id trelloIdentity) Meta() map[string]any {
	meta := map[string]any{}
	if id.MemberID != "" {
		meta["member_id"] = id.MemberID
	}
	if id.Username != "" {
		meta["username"] = id.Username
	}
	if id.FullName != "" {
		meta["full_name"] = id.FullName
	}
	if id.ProfileURL != "" {
		meta["url"] = id.ProfileURL
	}
	if len(id.WebhookIDs) > 0 {
		ids := make([]any, 0, len(id.WebhookIDs))
		for _, idw := range id.WebhookIDs {
			ids = append(ids, idw)
		}
		meta["webhook_ids"] = ids
	}
	if id.HookError != "" {
		meta["hook_error"] = id.HookError
	}
	return meta
}

func trelloIdentityFromMeta(meta map[string]any) trelloIdentity {
	var id trelloIdentity
	if meta == nil {
		return id
	}
	id.MemberID = trelloString(meta["member_id"])
	id.Username = trelloString(meta["username"])
	id.FullName = trelloString(meta["full_name"])
	id.ProfileURL = trelloString(meta["url"])
	id.HookError = trelloString(meta["hook_error"])
	switch raw := meta["webhook_ids"].(type) {
	case []any:
		for _, v := range raw {
			if s := trelloString(v); s != "" {
				id.WebhookIDs = append(id.WebhookIDs, s)
			}
		}
	case []string:
		id.WebhookIDs = append(id.WebhookIDs, raw...)
	}
	return id
}

func trelloFetchMember(ctx context.Context, client *http.Client, apiKey, token, memberURL string) (trelloIdentity, error) {
	if token == "" || apiKey == "" {
		return trelloIdentity{}, errors.New("missing trello credentials")
	}
	if memberURL == "" {
		memberURL = trelloMemberURL
	}
	if client == nil {
		client = trelloHTTPClient
	}
	u, err := url.Parse(memberURL)
	if err != nil {
		return trelloIdentity{}, err
	}
	q := u.Query()
	q.Set("key", apiKey)
	q.Set("token", token)
	q.Set("fields", "id,username,fullName,url")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return trelloIdentity{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return trelloIdentity{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return trelloIdentity{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return trelloIdentity{}, fmt.Errorf("trello members/me status %d", resp.StatusCode)
	}
	var parsed struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		FullName string `json:"fullName"`
		URL      string `json:"url"`
	}
	if err := sonic.Unmarshal(body, &parsed); err != nil {
		return trelloIdentity{}, errors.New("invalid trello member response")
	}
	if parsed.ID == "" {
		return trelloIdentity{}, errors.New("trello member missing id")
	}
	ident := trelloIdentity{MemberID: parsed.ID, Username: parsed.Username, FullName: parsed.FullName, ProfileURL: parsed.URL}
	if ident.ProfileURL == "" && ident.Username != "" {
		ident.ProfileURL = "https://trello.com/u/" + ident.Username
	}
	return ident, nil
}

type trelloBoard struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ShortLink string `json:"shortLink"`
	Closed    bool   `json:"closed"`
}

type trelloWebhook struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	IDModel     string `json:"idModel"`
	CallbackURL string `json:"callbackURL"`
	Active      bool   `json:"active"`
}

func (h *Handler) syncWebhooks(ctx context.Context, token string, ident trelloIdentity) ([]string, error) {
	callback := strings.TrimSpace(h.cfg.WebhookURL)
	if callback == "" {
		return nil, errors.New("webhook_url is not configured")
	}
	key := h.cfg.APIKey
	existing, err := trelloListWebhooks(ctx, trelloHTTPClient, key, token)
	if err != nil {
		return nil, err
	}
	for _, hook := range existing {
		if !strings.HasPrefix(hook.Description, trelloHookDescription) {
			continue
		}
		if err := trelloDeleteWebhook(ctx, trelloHTTPClient, key, token, hook.ID); err != nil {
			flog.Module("trello").Warn().Str("webhook_id", hook.ID).Msg("failed to delete stale trello webhook")
		}
	}
	boards, err := trelloListOpenBoards(ctx, trelloHTTPClient, key, token, h.cfg.BoardIDs)
	if err != nil {
		return nil, err
	}
	var ids []string
	if ident.MemberID != "" {
		id, err := trelloCreateWebhook(ctx, trelloHTTPClient, key, token, ident.MemberID, callback, trelloHookDescription+" member")
		if err != nil {
			return ids, fmt.Errorf("member webhook: %w", err)
		}
		ids = append(ids, id)
	}
	for _, b := range boards {
		desc := trelloHookDescription + " board"
		if b.Name != "" {
			desc = desc + " " + b.Name
		}
		id, err := trelloCreateWebhook(ctx, trelloHTTPClient, key, token, b.ID, callback, desc)
		if err != nil {
			return ids, fmt.Errorf("board %s webhook: %w", b.ID, err)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New("no trello models to watch")
	}
	return ids, nil
}

func (h *Handler) deleteWebhooksBestEffort(ctx context.Context, token string, ids []string) {
	key := h.cfg.APIKey
	if key == "" || token == "" {
		return
	}
	if len(ids) == 0 {
		hooks, err := trelloListWebhooks(ctx, trelloHTTPClient, key, token)
		if err != nil {
			return
		}
		for _, h := range hooks {
			if strings.HasPrefix(h.Description, trelloHookDescription) {
				ids = append(ids, h.ID)
			}
		}
	}
	for _, id := range ids {
		if err := trelloDeleteWebhook(ctx, trelloHTTPClient, key, token, id); err != nil {
			flog.Module("trello").Warn().Str("webhook_id", id).Msg("failed to delete trello webhook")
		}
	}
}

func (h *Handler) ensureBoardWebhook(ctx context.Context, token string, boardID, boardName string) {
	if strings.TrimSpace(boardID) == "" || strings.TrimSpace(h.cfg.WebhookURL) == "" {
		return
	}
	desc := trelloHookDescription + " board"
	if boardName != "" {
		desc = desc + " " + boardName
	}
	id, err := trelloCreateWebhook(ctx, trelloHTTPClient, h.cfg.APIKey, token, boardID, strings.TrimSpace(h.cfg.WebhookURL), desc)
	if err != nil {
		flog.Module("trello").Warn().Str("board_id", boardID).Msg("failed to register webhook for new board")
		return
	}
	conn, err := h.store.GetOAuth(ctx, trelloOAuthProvider)
	if err != nil || conn == nil {
		return
	}
	ident := trelloIdentityFromMeta(conn.Meta)
	ident.WebhookIDs = append(ident.WebhookIDs, id)
	_ = h.store.UpdateOAuthMeta(ctx, trelloOAuthProvider, ident.Meta())
}

func trelloAuthQuery(rawURL, apiKey, token string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("key", apiKey)
	q.Set("token", token)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func trelloListOpenBoards(ctx context.Context, client *http.Client, apiKey, token string, only []string) ([]trelloBoard, error) {
	raw, err := trelloAuthQuery(trelloBoardsURL, apiKey, token)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	q.Set("filter", "open")
	q.Set("fields", "id,name,shortLink,closed")
	u.RawQuery = q.Encode()
	var boards []trelloBoard
	if err := trelloAPIGet(ctx, client, u.String(), &boards); err != nil {
		return nil, err
	}
	allow := map[string]bool{}
	for _, id := range only {
		id = strings.TrimSpace(id)
		if id != "" {
			allow[id] = true
		}
	}
	out := boards[:0]
	for _, b := range boards {
		if b.Closed || b.ID == "" {
			continue
		}
		if len(allow) > 0 && !allow[b.ID] {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

func trelloListWebhooks(ctx context.Context, client *http.Client, apiKey, token string) ([]trelloWebhook, error) {
	raw, err := trelloAuthQuery(trelloAPIBase+"/tokens/"+url.PathEscape(token)+"/webhooks", apiKey, token)
	if err != nil {
		return nil, err
	}
	var hooks []trelloWebhook
	if err := trelloAPIGet(ctx, client, raw, &hooks); err != nil {
		return nil, err
	}
	return hooks, nil
}

func trelloCreateWebhook(ctx context.Context, client *http.Client, apiKey, token, idModel, callbackURL, description string) (string, error) {
	raw, err := trelloAuthQuery(trelloAPIBase+"/tokens/"+url.PathEscape(token)+"/webhooks", apiKey, token)
	if err != nil {
		return "", err
	}
	payload, err := sonic.Marshal(map[string]string{
		"callbackURL": callbackURL,
		"idModel":     idModel,
		"description": description,
	})
	if err != nil {
		return "", err
	}
	if client == nil {
		client = trelloHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, raw, strings.NewReader(string(payload)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("trello create webhook status %d", resp.StatusCode)
	}
	var hook trelloWebhook
	if err := sonic.Unmarshal(body, &hook); err != nil || hook.ID == "" {
		return "", errors.New("invalid trello webhook response")
	}
	return hook.ID, nil
}

func trelloDeleteWebhook(ctx context.Context, client *http.Client, apiKey, token, id string) error {
	if id == "" {
		return nil
	}
	raw, err := trelloAuthQuery(trelloAPIBase+"/tokens/"+url.PathEscape(token)+"/webhooks/"+url.PathEscape(id), apiKey, token)
	if err != nil {
		return err
	}
	return trelloAPIDo(ctx, client, http.MethodDelete, raw, nil, http.StatusOK)
}

func trelloDeleteToken(ctx context.Context, client *http.Client, apiKey, token string) error {
	raw, err := trelloAuthQuery(trelloAPIBase+"/tokens/"+url.PathEscape(token), apiKey, token)
	if err != nil {
		return err
	}
	return trelloAPIDo(ctx, client, http.MethodDelete, raw, nil, http.StatusOK)
}

func trelloAPIGet(ctx context.Context, client *http.Client, rawURL string, dest any) error {
	if client == nil {
		client = trelloHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("trello api status %d", resp.StatusCode)
	}
	if dest == nil {
		return nil
	}
	return sonic.Unmarshal(body, dest)
}

func trelloAPIDo(ctx context.Context, client *http.Client, method, rawURL string, body []byte, want int) error {
	if client == nil {
		client = trelloHTTPClient
	}
	var rdr io.Reader
	if len(body) > 0 {
		rdr = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return err
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != want && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("trello api %s status %d", method, resp.StatusCode)
	}
	return nil
}

func (h *Handler) accessToken(ctx context.Context) string {
	if len(h.master) == 0 {
		return ""
	}
	conn, err := h.store.GetOAuth(ctx, trelloOAuthProvider)
	if err != nil || conn == nil || conn.AccessTokenEnc == "" {
		return ""
	}
	token, err := auth.Open(h.master, conn.AccessTokenEnc)
	if err != nil {
		return ""
	}
	return token
}
