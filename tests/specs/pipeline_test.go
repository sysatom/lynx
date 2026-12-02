package specs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type pipelineJSON struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Trigger struct {
		Type string `json:"type"`
	} `json:"trigger"`
}

func (e *bddEnv) savePipeline(t *testing.T, sess *session, def map[string]any) (int, []byte) {
	t.Helper()
	return e.do(t, sess.client, http.MethodPost, "/api/v1/pipelines", "", sess.csrf, marshal(t, def))
}

func (e *bddEnv) listPipelines(t *testing.T, sess *session) []pipelineJSON {
	t.Helper()
	status, body := e.do(t, sess.client, http.MethodGet, "/api/v1/pipelines", "", "", nil)
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))
	var out struct {
		Pipelines []pipelineJSON `json:"pipelines"`
	}
	unmarshal(t, body, &out)
	return out.Pipelines
}

// TestPipeline_NotifyAction_Behavior verifies that an enabled Pipeline
// with a notify step runs when a matching RawEvent is ingested: the
// rendered Notification appears in-app, and disabling the Pipeline stops
// further notifications for the same trigger type.
func TestPipeline_NotifyAction_Behavior(t *testing.T) {
	e := requireBDD(t)
	sess := e.login(t)

	suffix := uniqueSuffix()
	name := "bdd-notify-" + suffix
	eventType := "bdd.notify." + suffix
	source := "bdd-pipeline-" + suffix

	// Actions are a closed set; unknown actions are rejected at save time.
	status, _ := e.savePipeline(t, sess, map[string]any{
		"name":    name + "-invalid",
		"enabled": true,
		"trigger": map[string]any{"type": eventType},
		"steps": []map[string]any{
			{"name": "bad", "action": "webhook", "config": map[string]any{}},
		},
	})
	require.Equal(t, http.StatusBadRequest, status, "only notify and http_request actions may be saved")

	status, body := e.savePipeline(t, sess, map[string]any{
		"name":    name,
		"enabled": true,
		"trigger": map[string]any{"type": eventType},
		"steps": []map[string]any{
			{
				"name":   "notify",
				"action": "notify",
				"config": map[string]any{
					"title": "BDD notify {{ .payload.message }}",
					"body":  "marker={{ .payload.marker }}",
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))

	found := false
	for _, def := range e.listPipelines(t, sess) {
		if def.Name == name {
			found = true
			require.True(t, def.Enabled)
			require.Equal(t, eventType, def.Trigger.Type)
		}
	}
	require.True(t, found, "saved pipeline is listed")

	firstTitle := "BDD notify hello-" + suffix
	e.ingest(t, []map[string]any{
		ingestItem(source, "ext-1", eventType, "", map[string]any{"message": "hello-" + suffix, "marker": suffix}),
	})
	require.Eventually(t, func() bool {
		return e.countNotifications(sess.client, firstTitle) == 1
	}, 15*time.Second, 200*time.Millisecond, "notify step delivers a rendered in-app notification")
	notifications, err := e.listNotifications(sess.client)
	require.NoError(t, err)
	bodyByTitle := ""
	for _, notification := range notifications {
		if notification.Title == firstTitle {
			bodyByTitle = notification.Body
		}
	}
	require.Equal(t, "marker="+suffix, bodyByTitle, "step templates render against the RawEvent payload")

	// Disabling the pipeline stops the action for later RawEvents.
	status, _ = e.do(t, sess.client, http.MethodPost, "/api/v1/pipelines/"+name+"/enabled", "", sess.csrf,
		marshal(t, map[string]bool{"enabled": false}))
	require.Equal(t, http.StatusOK, status)

	second := e.ingest(t, []map[string]any{
		ingestItem(source, "ext-2", eventType, "", map[string]any{"message": "again-" + suffix, "marker": suffix + "-2"}),
	})
	require.Eventually(t, func() bool {
		_, ok := e.findEvent(sess.client, second[0].RawEventID)
		return ok
	}, 15*time.Second, 200*time.Millisecond, "second RawEvent is still projected while its pipeline is disabled")
	// The worker projects and then runs pipelines for the same message, so
	// give a (wrongly) enabled pipeline a window to deliver before
	// asserting that none did.
	time.Sleep(1500 * time.Millisecond)
	require.Zero(t, e.countNotifications(sess.client, "BDD notify again-"+suffix),
		"disabled pipeline must not notify")
}

// TestPipeline_HTTPRequestAction_Behavior verifies the http_request step:
// a matching ingested RawEvent produces a real HTTP call to the configured
// URL with the rendered body and configured headers. The harness allowlists
// 127.0.0.0/8, which is what lets the loopback receiver be reached at all.
func TestPipeline_HTTPRequestAction_Behavior(t *testing.T) {
	e := requireBDD(t)
	sess := e.login(t)

	type recorded struct {
		method string
		header string
		body   string
	}
	received := make(chan recorded, 1)
	var once sync.Once
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		once.Do(func() {
			received <- recorded{method: r.Method, header: r.Header.Get("X-BDD"), body: string(body)}
		})
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()

	suffix := uniqueSuffix()
	eventType := "bdd.http." + suffix
	status, body := e.savePipeline(t, sess, map[string]any{
		"name":    "bdd-http-" + suffix,
		"enabled": true,
		"trigger": map[string]any{"type": eventType},
		"steps": []map[string]any{
			{
				"name":   "call",
				"action": "http_request",
				"config": map[string]any{
					"url":     receiver.URL + "/hook",
					"method":  http.MethodPost,
					"headers": map[string]string{"X-BDD": "lynx"},
					"body":    "marker={{ .payload.marker }}",
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, status, "body: %s", string(body))

	e.ingest(t, []map[string]any{
		ingestItem("bdd-http-"+suffix, "ext-1", eventType, "", map[string]any{"marker": suffix}),
	})

	select {
	case got := <-received:
		require.Equal(t, http.MethodPost, got.method)
		require.Equal(t, "lynx", got.header)
		require.Equal(t, "marker="+suffix, got.body)
	case <-time.After(15 * time.Second):
		t.Fatal("http_request step did not call the receiver within 15s")
	}

	require.True(t, strings.HasPrefix(receiver.URL, "http://127.0.0.1"),
		"receiver is loopback; reaching it proves the test allowlist, not a public endpoint")
}
