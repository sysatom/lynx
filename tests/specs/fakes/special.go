package fakes

import (
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/bytedance/sonic"
)

// Duplicati is a fake Duplicati login + backups server.
type Duplicati struct {
	server
	password string
	backups  []map[string]any
}

// NewDuplicati starts a fake with two baseline backup jobs.
func NewDuplicati(password string) *Duplicati {
	f := &Duplicati{
		password: password,
		backups: []map[string]any{
			{"Backup": map[string]any{
				"ID": "1", "Name": "Documents",
				"Metadata": map[string]any{
					"LastBackupStarted": "2026-11-01T01:00:00Z", "LastBackupFinished": "2026-11-01T01:05:00Z",
				},
			}},
			{"Backup": map[string]any{
				"ID": "2", "Name": "Photos",
				"Metadata": map[string]any{
					"LastBackupStarted": "2026-11-01T02:00:00Z", "LastBackupFinished": "2026-11-01T02:03:00Z",
				},
			}},
		},
	}
	f.start(f.handler())
	return f
}

// UpdateJob replaces one backup job's Metadata by ID.
func (f *Duplicati) UpdateJob(id string, metadata map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range f.backups {
		backup, _ := row["Backup"].(map[string]any)
		if backup != nil && backup["ID"] == id {
			backup["Metadata"] = metadata
		}
	}
}

func (f *Duplicati) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
			var body struct {
				Password string `json:"Password"`
			}
			_ = readJSON(r, &body)
			if body.Password != f.password {
				unauthorized(w)
				return
			}
			writeJSON(w, map[string]any{"AccessToken": "bdd-duplicati-access", "RefreshToken": "bdd-duplicati-refresh"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/backups":
			if r.Header.Get("Authorization") != "Bearer bdd-duplicati-access" {
				unauthorized(w)
				return
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			writeJSON(w, f.backups)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

// Flowbot is a fake Flowbot pipeline/workflow list+runs server.
type Flowbot struct {
	server
	token        string
	pipelines    []map[string]any
	pipelineRuns []map[string]any
	workflows    []map[string]any
	workflowRuns []map[string]any
}

// NewFlowbot starts a fake with one pipeline and one workflow, each with a baseline run.
func NewFlowbot(token string) *Flowbot {
	f := &Flowbot{
		token:        token,
		pipelines:    []map[string]any{{"name": "notify-disk", "description": "Disk alerts", "enabled": true}},
		pipelineRuns: []map[string]any{{"id": 10, "pipeline_name": "notify-disk", "status": 2, "created_at": "2026-11-01T10:00:00Z", "started_at": "2026-11-01T10:00:00Z", "completed_at": "2026-11-01T10:00:01Z"}},
		workflows:    []map[string]any{{"id": 1, "name": "nightly", "enabled": true}},
		workflowRuns: []map[string]any{{"id": 3, "workflow_name": "nightly", "status": 2, "created_at": "2026-11-01T02:00:00Z", "started_at": "2026-11-01T02:00:00Z", "completed_at": "2026-11-01T02:05:00Z"}},
	}
	f.start(f.handler())
	return f
}

// AddPipelineRun appends a pipeline run.
func (f *Flowbot) AddPipelineRun(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pipelineRuns = append(f.pipelineRuns, rec)
}

// AddWorkflowRun appends a workflow run.
func (f *Flowbot) AddWorkflowRun(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.workflowRuns = append(f.workflowRuns, rec)
}

func (f *Flowbot) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.token) {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var data any
		switch {
		case r.URL.Path == "/service/automate/pipeline/list":
			data = map[string]any{"pipelines": f.pipelines}
		case strings.HasPrefix(r.URL.Path, "/service/automate/pipeline/runs/"):
			data = map[string]any{"runs": f.pipelineRuns}
		case r.URL.Path == "/service/automate/workflow/list":
			data = map[string]any{"workflows": f.workflows}
		case strings.HasPrefix(r.URL.Path, "/service/automate/workflow/runs/"):
			data = map[string]any{"runs": f.workflowRuns}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"status": "ok", "data": data})
	}
}

// wakapiFixture is a compact vendor-shaped summary used by the fake.
// The date is overwritten per request from the start= query, matching the unit test fake.
const wakapiFixture = `{
  "data": [
    {
      "grand_total": {"decimal": "1.50", "digital": "1:30", "hours": 1, "minutes": 30, "text": "1 hr 30 mins", "total_seconds": 5400.0},
      "categories": [{"decimal": "1.50", "digital": "1:30", "hours": 1, "minutes": 30, "name": "coding", "percent": 100.0, "text": "1 hr 30 mins", "total_seconds": 5400.0}],
      "languages": [{"decimal": "1.50", "digital": "1:30", "hours": 1, "minutes": 30, "name": "Go", "percent": 100.0, "text": "1 hr 30 mins", "total_seconds": 5400.0}],
      "range": {"date": "2026-12-01", "end": "2026-12-01T23:59:59Z", "start": "2026-12-01T00:00:00Z", "text": "Tue Dec 01 2026", "timezone": "UTC"}
    }
  ]
}`

// Wakapi is a fake Wakapi WakaTime-compatible summaries server.
type Wakapi struct {
	server
	apiKey  string
	fixture []byte
}

// NewWakapi starts a fake that serves a valid summary for any start date.
func NewWakapi(apiKey string) *Wakapi {
	f := &Wakapi{apiKey: apiKey, fixture: []byte(wakapiFixture)}
	f.start(f.handler())
	return f
}

func (f *Wakapi) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte(f.apiKey))
		if r.Header.Get("Authorization") != want {
			unauthorized(w)
			return
		}
		day := r.URL.Query().Get("start")
		var decoded map[string]any
		if err := sonic.Unmarshal(f.fixture, &decoded); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if day != "" {
			decoded["data"].([]any)[0].(map[string]any)["range"].(map[string]any)["date"] = day
		}
		writeJSON(w, decoded)
	}
}
