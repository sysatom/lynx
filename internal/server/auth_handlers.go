package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/sysatom/lynx/internal/store"
	"github.com/sysatom/lynx/pkg/auth"
	"github.com/sysatom/lynx/pkg/flog"
)

type setupBody struct {
	Password string `json:"password"`
}

type loginBody struct {
	Password string `json:"password"`
}

type totpBody struct {
	PendingID string `json:"pending_id"`
	Code      string `json:"code"`
}

type setupVerifyBody struct {
	VerificationID string `json:"verification_id"`
	Code           string `json:"code"`
}

type pendingEntry struct {
	UserID    string
	ExpiresAt time.Time
	Attempts  int
}

// The setup verification ID is an unauthenticated TOTP oracle for the new
// owner secret, so it is short-lived and capped at a few attempts.
const (
	setupVerificationTTL         = 10 * time.Minute
	setupVerificationMaxAttempts = 5
)

var pendingMu sync.Mutex
var pendingLogins = map[string]pendingEntry{}
var pendingSetups = map[string]pendingEntry{}

func registerSetupVerification(userID string) string {
	id := uuid.NewString()
	pendingMu.Lock()
	pendingSetups[id] = pendingEntry{UserID: userID, ExpiresAt: time.Now().Add(setupVerificationTTL)}
	pendingMu.Unlock()
	return id
}

func lookupSetupVerification(id string) (pendingEntry, bool) {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	ent, ok := pendingSetups[id]
	if !ok {
		return pendingEntry{}, false
	}
	if time.Now().After(ent.ExpiresAt) {
		delete(pendingSetups, id)
		return pendingEntry{}, false
	}
	return ent, true
}

// failSetupVerification records a wrong code and reports whether the
// verification ID is still usable.
func failSetupVerification(id string) bool {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	ent, ok := pendingSetups[id]
	if !ok {
		return false
	}
	ent.Attempts++
	if ent.Attempts >= setupVerificationMaxAttempts {
		delete(pendingSetups, id)
		return false
	}
	pendingSetups[id] = ent
	return true
}

func completeSetupVerification(id string) {
	pendingMu.Lock()
	delete(pendingSetups, id)
	pendingMu.Unlock()
}

func (a *App) handleSetup(c fiber.Ctx) error {
	u, err := a.store.GetUser(c.Context())
	if err != nil {
		return err
	}
	if u != nil {
		return fiber.NewError(fiber.StatusConflict, "already set up")
	}
	var body setupBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil || len(body.Password) < 8 {
		return fiber.NewError(fiber.StatusBadRequest, "password min 8 chars")
	}
	if len(a.master) == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "LYNX_MASTER_KEY env required")
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		return err
	}
	secret, otpauthURL, err := auth.GenerateTOTPSecret("Lynx", "owner")
	if err != nil {
		return err
	}
	enc, err := auth.Seal(a.master, secret)
	if err != nil {
		return err
	}
	codes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		return err
	}
	var hashes []string
	for _, code := range codes {
		sum := sha256.Sum256([]byte(code))
		hashes = append(hashes, hex.EncodeToString(sum[:]))
	}
	user := store.User{
		ID:             uuid.NewString(),
		PasswordHash:   hash,
		TOTPSecretEnc:  enc,
		TOTPEnabled:    true,
		RecoveryHashes: hashes,
		CreatedAt:      time.Now().UTC(),
	}
	if err := a.store.CreateUser(c.Context(), user); err != nil {
		return err
	}
	plain, thash, err := auth.NewAPIToken()
	if err != nil {
		return err
	}
	tid := uuid.NewString()
	if err := a.store.CreateAPIToken(c.Context(), tid, "bootstrap", "", thash, store.APITokenScopeIngest, nil); err != nil {
		return err
	}
	flog.Module("auth").Info().Str("user_id", user.ID).Str("token_id", tid).Msg("initial setup completed")
	return c.JSON(fiber.Map{
		"totp_secret":     secret,
		"otpauth_url":     otpauthURL,
		"recovery_codes":  codes,
		"ingest_token":    plain,
		"verification_id": registerSetupVerification(user.ID),
		"note":            "Store recovery codes offline. Use lynx reset-auth for break-glass.",
	})
}

// handleSetupVerifyTOTP confirms the owner enrolled the setup TOTP secret in
// an authenticator. Recovery codes are not accepted: enrollment, not sign-in,
// is being proven.
func (a *App) handleSetupVerifyTOTP(c fiber.Ctx) error {
	var body setupVerifyBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil || body.VerificationID == "" || strings.TrimSpace(body.Code) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "verification_id and code required")
	}
	ent, ok := lookupSetupVerification(body.VerificationID)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "verification expired; sign in to check the code")
	}
	u, err := a.store.GetUser(c.Context())
	if err != nil {
		return err
	}
	if u == nil || u.ID != ent.UserID {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid verification")
	}
	secret, err := auth.Open(a.master, u.TOTPSecretEnc)
	if err != nil {
		return err
	}
	if !auth.ValidateTOTP(secret, strings.TrimSpace(body.Code)) {
		stillUsable := failSetupVerification(body.VerificationID)
		flog.Module("auth").Warn().Str("user_id", u.ID).Bool("verification_still_usable", stillUsable).Msg("setup totp verification failed")
		a.recordAudit(c, store.AuditEvent{Action: "totp.setup", Result: store.AuditResultFailure, ActorID: u.ID, TargetType: "user", TargetID: u.ID})
		return fiber.NewError(fiber.StatusUnauthorized, "invalid totp code")
	}
	completeSetupVerification(body.VerificationID)
	a.recordAudit(c, store.AuditEvent{Action: "totp.setup", Result: store.AuditResultSuccess, ActorID: u.ID, TargetType: "user", TargetID: u.ID})
	return c.JSON(fiber.Map{"ok": true, "verified": true})
}

func (a *App) handleLogin(c fiber.Ctx) error {
	if err := checkLoginLock(c); err != nil {
		a.recordAudit(c, store.AuditEvent{Action: "login", Result: store.AuditResultFailure, Context: map[string]any{"reason": "locked"}})
		return err
	}
	u, err := a.store.GetUser(c.Context())
	if err != nil {
		return err
	}
	if u == nil {
		return fiber.NewError(fiber.StatusBadRequest, "run setup first")
	}
	var body loginBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	ok, err := auth.VerifyPassword(body.Password, u.PasswordHash)
	if err != nil || !ok {
		recordLoginFailure(c)
		flog.Module("auth").Warn().Str("ip", loginKey(c)).Msg("login failed: invalid credentials")
		a.recordAudit(c, store.AuditEvent{Action: "login", Result: store.AuditResultFailure})
		time.Sleep(200 * time.Millisecond)
		return fiber.NewError(fiber.StatusUnauthorized, "invalid credentials")
	}
	pendingID := uuid.NewString()
	pendingMu.Lock()
	pendingLogins[pendingID] = pendingEntry{UserID: u.ID, ExpiresAt: time.Now().Add(5 * time.Minute)}
	pendingMu.Unlock()
	return c.JSON(fiber.Map{"pending_id": pendingID, "totp_required": true})
}

func (a *App) handleLoginTOTP(c fiber.Ctx) error {
	var body totpBody
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	pendingMu.Lock()
	ent, ok := pendingLogins[body.PendingID]
	if ok {
		delete(pendingLogins, body.PendingID)
	}
	pendingMu.Unlock()
	if !ok || time.Now().After(ent.ExpiresAt) {
		a.recordAudit(c, store.AuditEvent{Action: "totp.verify", Result: store.AuditResultFailure, Context: map[string]any{"reason": "pending_expired"}})
		return fiber.NewError(fiber.StatusUnauthorized, "pending expired")
	}
	u, err := a.store.GetUser(c.Context())
	if err != nil || u == nil || u.ID != ent.UserID {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid user")
	}
	secret, err := auth.Open(a.master, u.TOTPSecretEnc)
	if err != nil {
		return err
	}
	usedRecovery := false
	if !auth.ValidateTOTP(secret, body.Code) {
		if !a.consumeRecovery(c, u, body.Code) {
			recordLoginFailure(c)
			flog.Module("auth").Warn().Str("ip", loginKey(c)).Msg("login failed: invalid totp")
			a.recordAudit(c, store.AuditEvent{Action: "totp.verify", Result: store.AuditResultFailure, ActorID: u.ID, TargetType: "user", TargetID: u.ID})
			return fiber.NewError(fiber.StatusUnauthorized, "invalid totp")
		}
		usedRecovery = true
		flog.Module("auth").Warn().Str("ip", loginKey(c)).Str("user_id", u.ID).Msg("login succeeded with recovery code; code consumed")
	}
	clearLoginFailures(c)
	sid := uuid.NewString()
	if err := a.store.CreateSession(c.Context(), sid, u.ID, time.Now().Add(12*time.Hour)); err != nil {
		return err
	}
	flog.Module("auth").Info().Str("ip", loginKey(c)).Str("user_id", u.ID).Msg("login succeeded")
	method := "totp"
	if usedRecovery {
		method = "recovery"
	}
	a.recordAudit(c, store.AuditEvent{Action: "totp.verify", Result: store.AuditResultSuccess, ActorID: u.ID, TargetType: "user", TargetID: u.ID, Context: map[string]any{"method": method}})
	a.recordAudit(c, store.AuditEvent{Action: "login", Result: store.AuditResultSuccess, ActorID: u.ID, TargetType: "user", TargetID: u.ID, Context: map[string]any{"method": method}})
	csrf := a.ensureCSRF(sid)
	secure := c.Protocol() == "https"
	c.Cookie(&fiber.Cookie{
		Name:     "lynx_session",
		Value:    sid,
		HTTPOnly: true,
		SameSite: "Lax",
		Secure:   secure,
		Path:     "/",
		MaxAge:   int((12 * time.Hour).Seconds()),
	})
	return c.JSON(fiber.Map{"ok": true, "csrf_token": csrf})
}

func (a *App) consumeRecovery(c fiber.Ctx, u *store.User, code string) bool {
	sum := sha256.Sum256([]byte(code))
	want := hex.EncodeToString(sum[:])
	found := -1
	for i, h := range u.RecoveryHashes {
		if h == want {
			found = i
			break
		}
	}
	if found < 0 {
		return false
	}
	rest := append([]string{}, u.RecoveryHashes[:found]...)
	rest = append(rest, u.RecoveryHashes[found+1:]...)
	if err := a.store.UpdateUserTOTP(c.Context(), u.ID, u.TOTPSecretEnc, u.TOTPEnabled, rest); err != nil {
		return false
	}
	return true
}

func (a *App) handleLogout(c fiber.Ctx) error {
	sid, _ := c.Locals("session_id").(string)
	if sid != "" {
		if err := a.store.DeleteSession(c.Context(), sid); err != nil {
			return err
		}
		csrfMu.Lock()
		delete(csrfBySession, sid)
		csrfMu.Unlock()
	}
	c.ClearCookie("lynx_session")
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) requireSession(c fiber.Ctx) error {
	sid := c.Cookies("lynx_session")
	if sid == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	uid, ok, err := a.store.GetSession(c.Context(), sid)
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "session expired")
	}
	c.Locals("user_id", uid)
	c.Locals("session_id", sid)
	c.Locals("csrf_token", a.ensureCSRF(sid))
	return c.Next()
}

// requireIngestTokenOrSession accepts a panel session cookie or a Bearer
// API token of either scope (for external agents calling MCP). Tool-level
// rules still deny writes such as trigger_pipeline for read-only tokens.
func (a *App) requireIngestTokenOrSession(c fiber.Ctx) error {
	sid := c.Cookies("lynx_session")
	if sid != "" {
		uid, ok, err := a.store.GetSession(c.Context(), sid)
		if err != nil {
			return err
		}
		if ok {
			c.Locals("user_id", uid)
			c.Locals("session_id", sid)
			c.Locals("csrf_token", a.ensureCSRF(sid))
			return c.Next()
		}
	}
	tok, err := a.lookupBearerAPIToken(c)
	if err != nil {
		return err
	}
	bindAPITokenLocals(c, tok)
	if err := a.enforceAPITokenRateLimit(c, tok.ID); err != nil {
		return err
	}
	return c.Next()
}

func (a *App) requireSessionHTML(c fiber.Ctx) error {
	sid := c.Cookies("lynx_session")
	if sid == "" {
		return c.Redirect().To("/app/login")
	}
	uid, ok, err := a.store.GetSession(c.Context(), sid)
	if err != nil {
		return err
	}
	if !ok {
		return c.Redirect().To("/app/login")
	}
	c.Locals("user_id", uid)
	c.Locals("session_id", sid)
	c.Locals("csrf_token", a.ensureCSRF(sid))
	return c.Next()
}

func (a *App) handleListTokens(c fiber.Ctx) error {
	tokens, err := a.store.ListAPITokens(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"tokens": tokens})
}

func (a *App) handleCreateToken(c fiber.Ctx) error {
	var body struct {
		Name           string   `json:"name"`
		Note           string   `json:"note"`
		Scope          string   `json:"scope"`
		AllowedSources []string `json:"allowed_sources"`
	}
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	scope, err := store.NormalizeAPITokenScope(body.Scope)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	name, note, sources, err := normalizeTokenMetadata(body.Name, body.Note, body.AllowedSources)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if store.IsReadAPIToken(scope) {
		sources = []string{}
	}
	plain, hash, err := auth.NewAPIToken()
	if err != nil {
		return err
	}
	id := uuid.NewString()
	if err := a.store.CreateAPIToken(c.Context(), id, name, note, hash, scope, sources); err != nil {
		return err
	}
	flog.Module("auth").Info().Str("token_id", id).Str("name", name).Str("scope", scope).Int("allowed_sources", len(sources)).Msg("api token created")
	a.recordAudit(c, store.AuditEvent{Action: "token.create", TargetType: "token", TargetID: id, TargetName: name, Context: map[string]any{"scope": scope}})
	return c.JSON(fiber.Map{"id": id, "token": plain, "scope": scope})
}

func (a *App) handleUpdateToken(c fiber.Ctx) error {
	var body struct {
		Name           string   `json:"name"`
		Note           string   `json:"note"`
		AllowedSources []string `json:"allowed_sources"`
	}
	if err := sonic.Unmarshal(c.Body(), &body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	name, note, sources, err := normalizeTokenMetadata(body.Name, body.Note, body.AllowedSources)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	updated, err := a.store.UpdateAPIToken(c.Context(), c.Params("id"), name, note, sources)
	if err != nil {
		return err
	}
	if !updated {
		return fiber.NewError(fiber.StatusNotFound, "token not found")
	}
	flog.Module("auth").Info().Str("token_id", c.Params("id")).Str("name", name).Int("allowed_sources", len(sources)).Msg("api token updated")
	a.recordAudit(c, store.AuditEvent{Action: "token.update", TargetType: "token", TargetID: c.Params("id"), TargetName: name})
	return c.JSON(fiber.Map{"ok": true})
}

func (a *App) handleDeleteToken(c fiber.Ctx) error {
	deleted, err := a.store.DeleteAPIToken(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	if !deleted {
		return fiber.NewError(fiber.StatusNotFound, "token not found")
	}
	flog.Module("auth").Info().Str("token_id", c.Params("id")).Msg("api token deleted")
	a.recordAudit(c, store.AuditEvent{Action: "token.delete", TargetType: "token", TargetID: c.Params("id")})
	return c.JSON(fiber.Map{"ok": true})
}

const (
	maxTokenNameLen     = 128
	maxTokenNoteLen     = 256
	maxTokenSourceLen   = 64
	maxTokenSourceCount = 32
)

func normalizeTokenMetadata(name, note string, sources []string) (string, string, []string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "token"
	}
	if len(name) > maxTokenNameLen {
		return "", "", nil, fmt.Errorf("name must be at most %d characters", maxTokenNameLen)
	}
	note = strings.TrimSpace(note)
	if len(note) > maxTokenNoteLen {
		return "", "", nil, fmt.Errorf("note must be at most %d characters", maxTokenNoteLen)
	}
	out := make([]string, 0, len(sources))
	seen := map[string]struct{}{}
	for _, raw := range sources {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if len(s) > maxTokenSourceLen {
			return "", "", nil, fmt.Errorf("source %q is longer than %d characters", s, maxTokenSourceLen)
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if len(out) > maxTokenSourceCount {
			return "", "", nil, fmt.Errorf("at most %d allowed sources", maxTokenSourceCount)
		}
	}
	return name, note, out, nil
}

var _ = rand.Reader // reserved for CSRF entropy helpers
