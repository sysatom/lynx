//go:build integration

// BDD harness: specs run black-box HTTP against a real Lynx server backed
// by real PostgreSQL and Redis.
//
// Two stack modes:
//   - LYNX_BDD_BASE_URL set: use that already-running server (it must be
//     backed by a fresh, empty database; setup runs against it).
//   - otherwise: start ephemeral postgres:16-alpine / redis:7-alpine
//     containers via testcontainers and boot the server in-process.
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
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sysatom/lynx/internal/server"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/connector/miniflux/minifluxtest"
	"github.com/sysatom/lynx/tests/specs/fakes"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const bddPassword = "lynx-bdd-password-1"

var shared *bddEnv

type bddEnv struct {
	baseURL        string
	client         *http.Client
	app            *server.App
	pgContainer    *tcpostgres.PostgresContainer
	redisContainer testcontainers.Container
	password       string
	totpSecret     string
	verificationID string
	ingestToken    string
	recoveryCodes  []string
	miniflux       *minifluxtest.Fake
	fakes          *fakes.Stack
	githubSecret   string
}

type session struct {
	client *http.Client
	csrf   string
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

	ctx := context.Background()
	pgImage := os.Getenv("POSTGRES_IMAGE")
	if pgImage == "" {
		pgImage = "postgres:16-alpine"
	}
	pgC, err := tcpostgres.Run(ctx, pgImage,
		tcpostgres.WithDatabase("lynx"),
		tcpostgres.WithUsername("lynx"),
		tcpostgres.WithPassword("lynx"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		e.close()
		return nil, fmt.Errorf("start postgres container: %w", err)
	}
	e.pgContainer = pgC
	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		e.close()
		return nil, fmt.Errorf("postgres connection string: %w", err)
	}

	redisImage := os.Getenv("REDIS_IMAGE")
	if redisImage == "" {
		redisImage = "redis:7-alpine"
	}
	redisC, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        redisImage,
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForListeningPort("6379/tcp"),
		},
		Started: true,
	})
	if err != nil {
		e.close()
		return nil, fmt.Errorf("start redis container: %w", err)
	}
	e.redisContainer = redisC
	redisHost, err := redisC.Host(ctx)
	if err != nil {
		e.close()
		return nil, fmt.Errorf("redis host: %w", err)
	}
	redisPort, err := redisC.MappedPort(ctx, "6379")
	if err != nil {
		e.close()
		return nil, fmt.Errorf("redis port: %w", err)
	}
	redisAddr := fmt.Sprintf("%s:%s", redisHost, strings.TrimSuffix(redisPort.Port(), "/tcp"))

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

	e.miniflux = minifluxtest.New("bdd-miniflux-token", []minifluxtest.Entry{
		{ID: 9001, Title: "BDD baseline entry", PublishedAt: time.Now().UTC().Format(time.RFC3339)},
	})

	cfg := config.Default()
	cfg.Listen = listen
	cfg.Postgres.DSN = dsn
	cfg.Redis.Addr = redisAddr
	cfg.Connectors.Miniflux.Enabled = true
	cfg.Connectors.Miniflux.Endpoint = e.miniflux.URL()
	cfg.Connectors.Miniflux.APIKey = "bdd-miniflux-token"
	cfg.Connectors.Miniflux.Interval = "30s"
	e.fakes = fakes.NewStack()
	e.fakes.Apply(&cfg)
	cfg.Connectors.GitHub.Enabled = true
	cfg.Connectors.GitHub.WebhookSecret = bddGitHubWebhookSecret
	e.githubSecret = bddGitHubWebhookSecret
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
		e.app.Shutdown(context.Background())
	}
	if e.miniflux != nil {
		e.miniflux.Close()
	}
	if e.fakes != nil {
		e.fakes.Close()
	}
	ctx := context.Background()
	if e.redisContainer != nil {
		_ = e.redisContainer.Terminate(ctx)
	}
	if e.pgContainer != nil {
		_ = e.pgContainer.Terminate(ctx)
	}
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

func (e *bddEnv) do(client *http.Client, method, path, bearer, csrf string, body []byte) (int, []byte) {
	if client == nil {
		client = e.client
	}
	status, resp, err := request(client, method, e.baseURL+path, bearer, csrf, body)
	Expect(err).NotTo(HaveOccurred())
	return status, resp
}

func (e *bddEnv) doHeaders(method, path, bearer string, headers map[string]string, body []byte) (int, []byte) {
	var reader io.Reader = http.NoBody
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, e.baseURL+path, reader)
	Expect(err).NotTo(HaveOccurred())
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, data
}

func marshal(v any) []byte {
	body, err := sonic.Marshal(v)
	Expect(err).NotTo(HaveOccurred())
	return body
}

func unmarshal(body []byte, v any) {
	Expect(sonic.Unmarshal(body, v)).To(Succeed(), "body: %s", string(body))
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

func (e *bddEnv) startLogin() loginAttempt {
	jar, err := cookiejar.New(nil)
	Expect(err).NotTo(HaveOccurred())
	client := &http.Client{Timeout: 5 * time.Second, Jar: jar}
	status, body := e.do(client, http.MethodPost, "/api/v1/login", "", "",
		marshal(map[string]string{"password": e.password}))
	Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
	var out struct {
		PendingID    string `json:"pending_id"`
		TOTPRequired bool   `json:"totp_required"`
	}
	unmarshal(body, &out)
	Expect(out.PendingID).NotTo(BeEmpty())
	Expect(out.TOTPRequired).To(BeTrue())
	return loginAttempt{client: client, pendingID: out.PendingID}
}

func (e *bddEnv) tryCompleteLogin(attempt loginAttempt, code string) (int, []byte, error) {
	body, err := sonic.Marshal(map[string]string{"pending_id": attempt.pendingID, "code": code})
	if err != nil {
		return 0, nil, err
	}
	return request(attempt.client, http.MethodPost, e.baseURL+"/api/v1/login/totp", "", "", body)
}

func (e *bddEnv) completeLogin(attempt loginAttempt, code string) *session {
	status, body, err := e.tryCompleteLogin(attempt, code)
	Expect(err).NotTo(HaveOccurred())
	Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
	var out struct {
		CSRFToken string `json:"csrf_token"`
	}
	unmarshal(body, &out)
	Expect(out.CSRFToken).NotTo(BeEmpty())
	return &session{client: attempt.client, csrf: out.CSRFToken}
}

// login performs the full password + current-TOTP login and returns a
// cookie-bearing session client with its CSRF token.
func (e *bddEnv) login() *session {
	return e.completeLogin(e.startLogin(), currentTOTP(e.totpSecret))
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

func currentTOTP(secret string) string {
	code, err := totpCode(secret, time.Now())
	Expect(err).NotTo(HaveOccurred())
	return code
}

// wrongTOTP returns a 6-digit code that is invalid in every window the
// server accepts (now-1, now, now+1).
func wrongTOTP(secret string) string {
	valid := map[string]bool{}
	for _, w := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		code, err := totpCode(secret, time.Now().Add(w))
		Expect(err).NotTo(HaveOccurred())
		valid[code] = true
	}
	for i := range 1000000 {
		code := fmt.Sprintf("%06d", i)
		if !valid[code] {
			return code
		}
	}
	Fail("no invalid TOTP code exists")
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
func (e *bddEnv) ingest(items []map[string]any) []ingestResult {
	status, body := e.do(nil, http.MethodPost, "/api/v1/ingest/events", e.ingestToken, "",
		marshal(map[string]any{"events": items}))
	Expect(status).To(Equal(http.StatusOK), "body: %s", string(body))
	var out ingestResponse
	unmarshal(body, &out)
	Expect(out.Results).To(HaveLen(len(items)))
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
