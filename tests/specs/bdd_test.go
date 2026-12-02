// BDD harness: with LYNX_BDD=1, specs run black-box HTTP against a real
// Lynx server backed by real PostgreSQL and Redis. Without it every spec
// skips, keeping `go test ./...` green on machines without Docker.
//
// Two stack modes:
//   - LYNX_BDD_BASE_URL set: use that already-running server (it must be
//     backed by a fresh, empty database; setup runs against it).
//   - otherwise: start ephemeral postgres:16-alpine / redis:7-alpine
//     containers via the docker CLI and boot the server in-process.
package specs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // TOTP (RFC 6238) is defined over HMAC-SHA1.
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/internal/server"
	"github.com/sysatom/lynx/pkg/config"
)

const bddPassword = "lynx-bdd-password-1"

var shared *bddEnv

type bddEnv struct {
	baseURL        string
	client         *http.Client
	app            *server.App
	containers     []string
	password       string
	totpSecret     string
	verificationID string
	ingestToken    string
	recoveryCodes  []string
}

type session struct {
	client *http.Client
	csrf   string
}

// TestMain boots the shared BDD stack once when LYNX_BDD=1.
func TestMain(m *testing.M) {
	if os.Getenv("LYNX_BDD") != "1" {
		os.Exit(m.Run())
	}
	e, err := startBDDEnv()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "BDD setup failed: %v\n", err)
		os.Exit(1)
	}
	shared = e
	code := m.Run()
	e.close()
	os.Exit(code)
}

func requireBDD(t *testing.T) *bddEnv {
	t.Helper()
	if os.Getenv("LYNX_BDD") != "1" {
		t.Skip("SkipUnlessIntegration: set LYNX_BDD=1 to run (requires Docker, or LYNX_BDD_BASE_URL for a running stack)")
	}
	require.NotNil(t, shared, "BDD environment was not initialised")
	return shared
}

func startBDDEnv() (*bddEnv, error) {
	e := &bddEnv{
		client:   &http.Client{Timeout: 5 * time.Second},
		password: bddPassword,
	}
	if base := strings.TrimRight(os.Getenv("LYNX_BDD_BASE_URL"), "/"); base != "" {
		e.baseURL = base
		if err := e.waitReady(30 * time.Second); err != nil {
			return nil, err
		}
		if err := e.setupOwner(); err != nil {
			return nil, err
		}
		return e, nil
	}

	if _, err := exec.LookPath("docker"); err != nil {
		return nil, fmt.Errorf("docker CLI not found and LYNX_BDD_BASE_URL is unset: %w", err)
	}
	suffix := fmt.Sprintf("%d-%s", os.Getpid(), uuid.NewString()[:8])
	pgName := "lynx-bdd-pg-" + suffix
	redisName := "lynx-bdd-redis-" + suffix
	e.containers = []string{pgName, redisName}

	pgPort, err := startContainer(pgName, "postgres:16-alpine",
		[]string{"POSTGRES_USER=lynx", "POSTGRES_PASSWORD=lynx", "POSTGRES_DB=lynx"}, "5432")
	if err != nil {
		e.close()
		return nil, err
	}
	redisPort, err := startContainer(redisName, "redis:7-alpine", nil, "6379")
	if err != nil {
		e.close()
		return nil, err
	}

	if err := os.Setenv("LYNX_BDD_MASTER_KEY", "lynx-bdd-master-key-0123456789abcdef"); err != nil {
		e.close()
		return nil, fmt.Errorf("set master key env: %w", err)
	}
	listen, err := freeLoopbackAddr()
	if err != nil {
		e.close()
		return nil, err
	}
	e.baseURL = "http://" + listen

	cfg := config.Default()
	cfg.Listen = listen
	cfg.Postgres.DSN = fmt.Sprintf("postgres://lynx:lynx@127.0.0.1:%s/lynx?sslmode=disable", pgPort)
	cfg.Redis.Addr = "127.0.0.1:" + redisPort
	cfg.Security.MasterKeyEnv = "LYNX_BDD_MASTER_KEY"
	cfg.MCP.Enabled = true
	cfg.Action.HTTPAllowCIDRs = []string{"127.0.0.0/8"}
	cfg.Action.HTTPTimeout = "5s"

	var app *server.App
	var lastErr error
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		app, lastErr = server.New(cfg)
		if lastErr == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if app == nil {
		e.close()
		return nil, fmt.Errorf("server did not start against ephemeral Postgres/Redis: %w", lastErr)
	}
	e.app = app
	go func() { _ = app.Listen() }()

	if err := e.waitReady(30 * time.Second); err != nil {
		e.close()
		return nil, err
	}
	if err := e.setupOwner(); err != nil {
		e.close()
		return nil, err
	}
	return e, nil
}

func (e *bddEnv) close() {
	if e.app != nil {
		e.app.Shutdown()
	}
	for _, name := range e.containers {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
		cancel()
	}
}

func startContainer(name, image string, envs []string, containerPort string) (string, error) {
	args := []string{"run", "-d", "--rm", "--name", name}
	for _, env := range envs {
		args = append(args, "-e", env)
	}
	args = append(args, "-p", "127.0.0.1::"+containerPort, image)
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil { //nolint:gosec // fixed docker CLI invocation; name/image are test constants.
		return "", fmt.Errorf("docker run %s: %w: %s", image, err, strings.TrimSpace(string(out)))
	}
	out, err := exec.Command("docker", "port", name, containerPort+"/tcp").CombinedOutput() //nolint:gosec // fixed docker CLI invocation.
	if err != nil {
		return "", fmt.Errorf("docker port %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	hostPort := lines[0][strings.LastIndex(lines[0], ":")+1:]
	if hostPort == "" {
		return "", fmt.Errorf("docker port %s: unexpected output %q", name, string(out))
	}
	return hostPort, nil
}

func freeLoopbackAddr() (string, error) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("reserve loopback port: %w", err)
	}
	addr := lis.Addr().String()
	if err := lis.Close(); err != nil {
		return "", fmt.Errorf("release loopback port: %w", err)
	}
	return addr, nil
}

func (e *bddEnv) waitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, _, err := request(e.client, http.MethodGet, e.baseURL+"/readyz", "", "", nil)
		if err == nil && status == http.StatusOK {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("server at %s did not become ready within %s", e.baseURL, timeout)
}

func (e *bddEnv) setupOwner() error {
	body, err := sonic.Marshal(map[string]string{"password": e.password})
	if err != nil {
		return err
	}
	status, resp, err := request(e.client, http.MethodPost, e.baseURL+"/api/v1/setup", "", "", body)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("setup returned %d (external stacks need a fresh, empty database): %s", status, strings.TrimSpace(string(resp)))
	}
	var out struct {
		TOTPSecret     string   `json:"totp_secret"`
		IngestToken    string   `json:"ingest_token"`
		VerificationID string   `json:"verification_id"`
		RecoveryCodes  []string `json:"recovery_codes"`
	}
	if err := sonic.Unmarshal(resp, &out); err != nil {
		return fmt.Errorf("decode setup response: %w", err)
	}
	if out.TOTPSecret == "" || out.IngestToken == "" || out.VerificationID == "" {
		return errors.New("setup response missing totp_secret, ingest_token, or verification_id")
	}
	e.totpSecret = out.TOTPSecret
	e.ingestToken = out.IngestToken
	e.verificationID = out.VerificationID
	e.recoveryCodes = out.RecoveryCodes
	return nil
}

// request is the raw HTTP helper shared by fatal and polling callers.
func request(client *http.Client, method, url, bearer, csrf string, body []byte) (int, []byte, error) {
	var reader io.Reader = http.NoBody
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	data, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil {
		return resp.StatusCode, nil, readErr
	}
	if closeErr != nil {
		return resp.StatusCode, nil, closeErr
	}
	return resp.StatusCode, data, nil
}

func (e *bddEnv) do(t *testing.T, client *http.Client, method, path, bearer, csrf string, body []byte) (int, []byte) {
	t.Helper()
	if client == nil {
		client = e.client
	}
	status, resp, err := request(client, method, e.baseURL+path, bearer, csrf, body)
	require.NoError(t, err)
	return status, resp
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	body, err := sonic.Marshal(v)
	require.NoError(t, err)
	return body
}

func unmarshal(t *testing.T, body []byte, v any) {
	t.Helper()
	require.NoError(t, sonic.Unmarshal(body, v), "body: %s", string(body))
}

// sonicUnmarshal is the non-fatal decode used inside polling conditions.
func sonicUnmarshal(body []byte, v any) error {
	return sonic.Unmarshal(body, v)
}

func uniqueSuffix() string {
	return uuid.NewString()[:8]
}

// --- login / TOTP helpers ---

type loginAttempt struct {
	client    *http.Client
	pendingID string
}

func (e *bddEnv) startLogin(t *testing.T) loginAttempt {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Timeout: 5 * time.Second, Jar: jar}
	status, body := e.do(t, client, http.MethodPost, "/api/v1/login", "", "",
		marshal(t, map[string]string{"password": e.password}))
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var out struct {
		PendingID    string `json:"pending_id"`
		TOTPRequired bool   `json:"totp_required"`
	}
	unmarshal(t, body, &out)
	require.NotEmpty(t, out.PendingID)
	require.True(t, out.TOTPRequired)
	return loginAttempt{client: client, pendingID: out.PendingID}
}

func (e *bddEnv) tryCompleteLogin(attempt loginAttempt, code string) (int, []byte, error) {
	body, err := sonic.Marshal(map[string]string{"pending_id": attempt.pendingID, "code": code})
	if err != nil {
		return 0, nil, err
	}
	return request(attempt.client, http.MethodPost, e.baseURL+"/api/v1/login/totp", "", "", body)
}

func (e *bddEnv) completeLogin(t *testing.T, attempt loginAttempt, code string) *session {
	t.Helper()
	status, body, err := e.tryCompleteLogin(attempt, code)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var out struct {
		CSRFToken string `json:"csrf_token"`
	}
	unmarshal(t, body, &out)
	require.NotEmpty(t, out.CSRFToken)
	return &session{client: attempt.client, csrf: out.CSRFToken}
}

// login performs the full password + current-TOTP login and returns a
// cookie-bearing session client with its CSRF token.
func (e *bddEnv) login(t *testing.T) *session {
	t.Helper()
	return e.completeLogin(t, e.startLogin(t), currentTOTP(t, e.totpSecret))
}

// totpCode computes the RFC 6238 code independently of pkg/auth so the
// spec exercises the server's validation, not a shared implementation.
func totpCode(secret string, at time.Time) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(
		strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return "", err
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(at.Unix()/30)) //nolint:gosec // TOTP counter is non-negative for current times.
	mac := hmac.New(sha1.New, key)
	if _, err := mac.Write(buf[:]); err != nil {
		return "", err
	}
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	val := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", val%1000000), nil
}

func currentTOTP(t *testing.T, secret string) string {
	t.Helper()
	code, err := totpCode(secret, time.Now())
	require.NoError(t, err)
	return code
}

// wrongTOTP returns a 6-digit code that is invalid in every window the
// server accepts (now-1, now, now+1).
func wrongTOTP(t *testing.T, secret string) string {
	t.Helper()
	valid := map[string]bool{}
	for _, w := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		code, err := totpCode(secret, time.Now().Add(w))
		require.NoError(t, err)
		valid[code] = true
	}
	for i := range 1000000 {
		code := fmt.Sprintf("%06d", i)
		if !valid[code] {
			return code
		}
	}
	t.Fatal("no invalid TOTP code exists")
	return ""
}

// --- shared read models ---

// EventJSON mirrors the public Event JSON returned by the API and MCP.
type EventJSON struct {
	ID         string `json:"id"`
	RawEventID string `json:"raw_event_id"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Severity   string `json:"severity"`
	Status     string `json:"status"`
}

// NotificationJSON mirrors an in-app Notification as returned by the API.
type NotificationJSON struct {
	Title string
	Body  string
}

func (e *bddEnv) listEvents(client *http.Client) ([]EventJSON, error) {
	status, body, err := request(client, http.MethodGet, e.baseURL+"/api/v1/events", "", "", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("list events: status %d: %s", status, strings.TrimSpace(string(body)))
	}
	var out struct {
		Events []EventJSON `json:"events"`
	}
	if err := sonic.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out.Events, nil
}

func (e *bddEnv) findEvent(client *http.Client, rawEventID string) (EventJSON, bool) {
	events, err := e.listEvents(client)
	if err != nil {
		return EventJSON{}, false
	}
	for _, ev := range events {
		if ev.RawEventID == rawEventID {
			return ev, true
		}
	}
	return EventJSON{}, false
}

func (e *bddEnv) listNotifications(client *http.Client) ([]NotificationJSON, error) {
	status, body, err := request(client, http.MethodGet, e.baseURL+"/api/v1/notifications", "", "", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("list notifications: status %d: %s", status, strings.TrimSpace(string(body)))
	}
	var out struct {
		Notifications []map[string]any `json:"notifications"`
	}
	if err := sonic.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	notifications := make([]NotificationJSON, 0, len(out.Notifications))
	for _, row := range out.Notifications {
		notifications = append(notifications, NotificationJSON{
			Title: stringValue(row, "title"),
			Body:  stringValue(row, "body"),
		})
	}
	return notifications, nil
}

func (e *bddEnv) countNotifications(client *http.Client, title string) int {
	notifications, err := e.listNotifications(client)
	if err != nil {
		return 0
	}
	n := 0
	for _, notification := range notifications {
		if notification.Title == title {
			n++
		}
	}
	return n
}

func stringValue(row map[string]any, key string) string {
	for k, v := range row {
		if strings.EqualFold(k, key) {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// ingest posts one batch with the given bearer token and requires success.
func (e *bddEnv) ingest(t *testing.T, items []map[string]any) []ingestResult {
	t.Helper()
	status, body := e.do(t, nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "",
		marshal(t, map[string]any{"events": items}))
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var out ingestResponse
	unmarshal(t, body, &out)
	require.Len(t, out.Results, len(items))
	return out.Results
}

type ingestResult struct {
	RawEventID string `json:"raw_event_id"`
	Created    bool   `json:"created"`
}

type ingestResponse struct {
	Results []ingestResult `json:"results"`
}

func ingestItem(source, externalID, eventType, title string, payload map[string]any) map[string]any {
	item := map[string]any{
		"source":      source,
		"external_id": externalID,
		"type":        eventType,
		"payload":     payload,
	}
	if title != "" {
		item["title"] = title
	}
	return item
}
