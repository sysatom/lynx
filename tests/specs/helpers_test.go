//go:build integration

package specs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sysatom/lynx/tests/specs/fakes"
)

const bddGitHubWebhookSecret = "bdd-github-webhook-secret"

func (e *bddEnv) requireInProcessStack() {
	if e.app == nil || e.fakes == nil {
		Skip("connector spec needs the in-process stack")
	}
}

func (e *bddEnv) pollConnectors() {
	Expect(e.app).NotTo(BeNil())
	Expect(e.app.PollConnectors(context.Background())).To(Succeed())
}

func (e *bddEnv) listEventsOfType(client *http.Client, typ string) []EventJSON {
	events, err := e.listEvents(client)
	Expect(err).NotTo(HaveOccurred())
	var out []EventJSON
	for _, ev := range events {
		if ev.Type == typ {
			out = append(out, ev)
		}
	}
	return out
}

func (e *bddEnv) findEventByTypeTitle(client *http.Client, typ, title string) (EventJSON, bool) {
	events, err := e.listEvents(client)
	if err != nil {
		return EventJSON{}, false
	}
	for _, ev := range events {
		if ev.Type == typ && ev.Title == title {
			return ev, true
		}
	}
	return EventJSON{}, false
}

func (e *bddEnv) waitForEvent(client *http.Client, typ, title, msg string) EventJSON {
	var found EventJSON
	Eventually(func() bool {
		ev, ok := e.findEventByTypeTitle(client, typ, title)
		if ok {
			found = ev
		}
		return ok
	}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).Should(BeTrue(), msg)
	return found
}

func (e *bddEnv) waitForType(client *http.Client, typ, msg string) EventJSON {
	var found EventJSON
	Eventually(func() bool {
		events, err := e.listEvents(client)
		if err != nil {
			return false
		}
		for _, ev := range events {
			if ev.Type == typ {
				found = ev
				return true
			}
		}
		return false
	}).WithTimeout(15*time.Second).WithPolling(200*time.Millisecond).Should(BeTrue(), msg)
	return found
}

func (e *bddEnv) countType(client *http.Client, typ string) int {
	return len(e.listEventsOfType(client, typ))
}

func repoDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	dir := filepath.Dir(file)
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

func githubWebhookPayload(name string) []byte {
	root := repoDir()
	Expect(root).NotTo(BeEmpty(), "find go.mod from tests/specs")
	body, err := os.ReadFile(filepath.Join(root, "internal", "server", "oauth", "github", "testdata", name))
	Expect(err).NotTo(HaveOccurred(), "official GitHub fixture %s", name)
	return body
}

func signGitHubBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (e *bddEnv) postGitHubWebhook(eventName string, body []byte, signature string) (int, []byte) {
	req, err := http.NewRequest(http.MethodPost, e.baseURL+"/api/v1/oauth/github/webhook", bytes.NewReader(body))
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Event", eventName)
	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}
	resp, err := e.client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, out
}

// Keep the fakes package imported for the stack type used in bddEnv.
var _ *fakes.Stack
