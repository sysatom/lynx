package fakes

import (
	"net/http"
	"strconv"
	"time"
)

// Firefly is a fake Firefly III /api/v1/transactions server.
type Firefly struct {
	server
	token string
	data  []map[string]any
}

// NewFirefly starts a fake with one baseline transaction.
func NewFirefly(token string) *Firefly {
	f := &Firefly{
		token: token,
		data: []map[string]any{
			{
				"type": "transactions", "id": "52",
				"attributes": map[string]any{
					"created_at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
					"transactions": []map[string]any{
						{"description": "BDD baseline transaction", "date": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), "type": "deposit", "amount": "10"},
					},
				},
			},
		},
	}
	f.start(f.handler())
	return f
}

// Add appends a transaction record (JSON:API shape).
func (f *Firefly) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data = append(f.data, rec)
}

func (f *Firefly) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.token) {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{
			"data": f.data,
			"meta": map[string]any{"pagination": map[string]any{"total_pages": 1, "current_page": 1}},
		})
	}
}

// Shiori is a fake Shiori login + /api/bookmarks server.
type Shiori struct {
	server
	user, pass string
	bookmarks  []map[string]any
}

// NewShiori starts a fake with one baseline bookmark.
func NewShiori(user, pass string) *Shiori {
	f := &Shiori{
		user: user, pass: pass,
		bookmarks: []map[string]any{
			{"id": 32, "url": "https://example.com/b", "title": "BDD baseline bookmark", "modified": time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05")},
		},
	}
	f.start(f.handler())
	return f
}

// Add appends a bookmark.
func (f *Shiori) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bookmarks = append(f.bookmarks, rec)
}

func (f *Shiori) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/login" {
			_, _ = w.Write([]byte(`{"session":"sess-1","account":{"id":1,"username":"admin","owner":true}}`))
			return
		}
		if r.Header.Get("X-Session-Id") != "sess-1" {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"bookmarks": f.bookmarks, "maxPage": 1, "page": 1})
	}
}

// Gitea is a fake Gitea issues/pulls API.
type Gitea struct {
	server
	token  string
	issues []map[string]any
	pulls  []map[string]any
}

// NewGitea starts a fake with one baseline issue and one baseline pull.
func NewGitea(token string) *Gitea {
	now := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	f := &Gitea{
		token:  token,
		issues: []map[string]any{{"id": 11, "number": 1, "title": "BDD baseline issue", "state": "open", "created_at": now}},
		pulls:  []map[string]any{{"id": 21, "number": 3, "title": "BDD baseline pull", "state": "open", "created_at": now}},
	}
	f.start(f.handler())
	return f
}

// AddIssue appends an issue record.
func (f *Gitea) AddIssue(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issues = append(f.issues, rec)
}

// SetIssueState updates one issue's state by id.
func (f *Gitea) SetIssueState(id int, state, closedAt string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, issue := range f.issues {
		if idEQ(issue["id"], id) {
			issue["state"] = state
			if closedAt != "" {
				issue["closed_at"] = closedAt
			}
		}
	}
}

func (f *Gitea) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token "+f.token {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		list := f.issues
		if r.URL.Query().Get("type") == "pulls" {
			list = f.pulls
		}
		writeJSON(w, list)
	}
}

// Kanboard is a fake Kanboard JSON-RPC getAllTasks server.
type Kanboard struct {
	server
	token  string
	open   []map[string]any
	closed []map[string]any
}

// NewKanboard starts a fake with one open baseline task.
func NewKanboard(token string) *Kanboard {
	f := &Kanboard{
		token: token,
		open: []map[string]any{
			{"id": 41, "title": "BDD baseline task", "date_creation": time.Now().UTC().Add(-time.Hour).Unix(), "project_id": 3, "is_active": true},
		},
	}
	f.start(f.handler())
	return f
}

// AddOpen appends an open task.
func (f *Kanboard) AddOpen(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open = append(f.open, rec)
}

// CloseTask moves an open task to the closed list.
func (f *Kanboard) CloseTask(id int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var kept []map[string]any
	for _, task := range f.open {
		if idEQ(task["id"], id) {
			task["is_active"] = false
			task["date_completed"] = time.Now().UTC().Unix()
			f.closed = append(f.closed, task)
			continue
		}
		kept = append(kept, task)
	}
	f.open = kept
}

// ReopenTask moves a closed task back to the open list.
func (f *Kanboard) ReopenTask(id int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var kept []map[string]any
	for _, task := range f.closed {
		if idEQ(task["id"], id) {
			task["is_active"] = true
			delete(task, "date_completed")
			f.open = append(f.open, task)
			continue
		}
		kept = append(kept, task)
	}
	f.closed = kept
}

func (f *Kanboard) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "jsonrpc" || pass != f.token {
			unauthorized(w)
			return
		}
		var req struct {
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := readJSON(r, &req); err != nil || req.Method != "getAllTasks" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		list := f.open
		if status, isFloat := req.Params["status_id"].(float64); isFloat && status == 0 {
			list = f.closed
		}
		writeJSON(w, map[string]any{"jsonrpc": "2.0", "id": 1, "result": list})
	}
}

func idEQ(v any, id int) bool {
	switch n := v.(type) {
	case int:
		return n == id
	case int64:
		return int(n) == id
	case float64:
		return int(n) == id
	case string:
		parsed, err := strconv.Atoi(n)
		return err == nil && parsed == id
	default:
		return false
	}
}

// Memos is a fake Memos /api/v1/memos server.
type Memos struct {
	server
	token string
	memos []map[string]any
}

// NewMemos starts a fake with one baseline memo.
func NewMemos(token string) *Memos {
	f := &Memos{
		token: token,
		memos: []map[string]any{{
			"name": "memos/baseline1", "uid": "baseline1", "createTime": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
			"content": "BDD baseline memo", "snippet": "BDD baseline memo",
		}},
	}
	f.start(f.handler())
	return f
}

// Add appends a memo.
func (f *Memos) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.memos = append(f.memos, rec)
}

func (f *Memos) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.token) {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"memos": f.memos, "nextPageToken": ""})
	}
}

// Karakeep is a fake Karakeep /api/v1/bookmarks server.
type Karakeep struct {
	server
	apiKey    string
	bookmarks []map[string]any
}

// NewKarakeep starts a fake with one baseline bookmark.
func NewKarakeep(apiKey string) *Karakeep {
	f := &Karakeep{
		apiKey: apiKey,
		bookmarks: []map[string]any{{
			"id": "bm-baseline", "createdAt": time.Now().UTC().Add(-time.Hour).Format("2006-01-02T15:04:05.000Z"),
			"title": "BDD baseline karakeep",
		}},
	}
	f.start(f.handler())
	return f
}

// Add appends a bookmark.
func (f *Karakeep) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bookmarks = append(f.bookmarks, rec)
}

func (f *Karakeep) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, f.apiKey) {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"bookmarks": f.bookmarks, "nextCursor": nil})
	}
}

// Trilium is a fake Trilium ETAPI /etapi/notes server.
type Trilium struct {
	server
	token   string
	results []map[string]any
}

// NewTrilium starts a fake with one baseline note.
func NewTrilium(token string) *Trilium {
	ts := time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05.000Z")
	f := &Trilium{
		token: token,
		results: []map[string]any{{
			"noteId": "note-baseline", "title": "BDD baseline note", "type": "text",
			"utcDateCreated": ts, "utcDateModified": ts,
		}},
	}
	f.start(f.handler())
	return f
}

// Add appends a note.
func (f *Trilium) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results = append(f.results, rec)
}

func (f *Trilium) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != f.token {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"results": f.results})
	}
}

// NocoDB is a fake NocoDB table records server.
type NocoDB struct {
	server
	token string
	list  []map[string]any
}

// NewNocoDB starts a fake with one baseline row.
func NewNocoDB(token string) *NocoDB {
	f := &NocoDB{
		token: token,
		list: []map[string]any{{
			"Id": 2, "Title": "BDD baseline row", "CreatedAt": time.Now().UTC().Add(-time.Hour).Format("2006-01-02T15:04:05.000Z"),
		}},
	}
	f.start(f.handler())
	return f
}

// Add appends a row.
func (f *NocoDB) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = append(f.list, rec)
}

func (f *NocoDB) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("xc-token") != f.token {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"list": f.list, "pageInfo": map[string]any{"isLastPage": true}})
	}
}

// Komga is a fake Komga books/series list server.
type Komga struct {
	server
	apiKey string
	books  []map[string]any
	series []map[string]any
}

// NewKomga starts a fake with one baseline book and series.
func NewKomga(apiKey string) *Komga {
	ts := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	f := &Komga{
		apiKey: apiKey,
		books:  []map[string]any{{"id": "book-baseline", "name": "BDD baseline book", "seriesTitle": "Example", "created": ts}},
		series: []map[string]any{{"id": "series-baseline", "name": "BDD baseline series", "created": ts, "metadata": map[string]any{"title": "BDD baseline series"}}},
	}
	f.start(f.handler())
	return f
}

// AddBook appends a book.
func (f *Komga) AddBook(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.books = append(f.books, rec)
}

// AddSeries appends a series.
func (f *Komga) AddSeries(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.series = append(f.series, rec)
}

func (f *Komga) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != f.apiKey {
			unauthorized(w)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var content []map[string]any
		switch r.URL.Path {
		case "/api/v1/books/list":
			content = f.books
		case "/api/v1/series/list":
			content = f.series
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{
			"content": content, "empty": len(content) == 0, "first": true, "last": true,
			"number": 0, "numberOfElements": len(content), "size": 100,
			"totalElements": len(content), "totalPages": 1,
		})
	}
}

// Navidrome is a fake OpenSubsonic getAlbumList2 server.
type Navidrome struct {
	server
	user, apiKey string
	albums       []map[string]any
}

// NewNavidrome starts a fake with one baseline album.
func NewNavidrome(user, apiKey string) *Navidrome {
	f := &Navidrome{
		user: user, apiKey: apiKey,
		albums: []map[string]any{{"id": "al-100", "name": "BDD baseline album", "artist": "Example", "created": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)}},
	}
	f.start(f.handler())
	return f
}

// Add appends an album.
func (f *Navidrome) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.albums = append(f.albums, rec)
}

func (f *Navidrome) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/getAlbumList2.view" && r.URL.Path != "/rest/getAlbumList2" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		if q.Get("u") != f.user || q.Get("apiKey") != f.apiKey || q.Get("f") != "json" || q.Get("type") != "newest" {
			unauthorized(w)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{
			"subsonic-response": map[string]any{
				"status": "ok", "version": "1.16.1", "type": "navidrome",
				"albumList2": map[string]any{"album": f.albums},
			},
		})
	}
}

// MeTube is a fake MeTube /history server.
type MeTube struct {
	server
	done    []map[string]any
	queue   []map[string]any
	pending []map[string]any
}

// NewMeTube starts a fake with one finished baseline download.
func NewMeTube() *MeTube {
	f := &MeTube{
		done: []map[string]any{{
			"id": "baseVid", "title": "BDD baseline video", "url": "https://example.com/baseVid",
			"status": "finished", "timestamp": time.Now().UTC().Add(-time.Hour).UnixNano(), "error": nil,
		}},
	}
	f.start(f.handler())
	return f
}

// AddDone appends a finished or failed history row.
func (f *MeTube) AddDone(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done = append([]map[string]any{rec}, f.done...)
}

// SetQueue sets in-progress queue rows (must not emit events).
func (f *MeTube) SetQueue(rows []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue = rows
}

func (f *MeTube) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/history" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"done": f.done, "queue": f.queue, "pending": f.pending})
	}
}

// N8n is a fake n8n /api/v1/executions server.
type N8n struct {
	server
	apiKey     string
	executions []map[string]any
}

// NewN8n starts a fake with one successful baseline execution.
func NewN8n(apiKey string) *N8n {
	ts := time.Now().UTC().Add(-time.Hour).Format("2006-01-02T15:04:05.000Z")
	f := &N8n{
		apiKey: apiKey,
		executions: []map[string]any{{
			"id": "1001", "finished": true, "mode": "webhook", "status": "success",
			"startedAt": ts, "stoppedAt": ts, "workflowId": "wf-1",
		}},
	}
	f.start(f.handler())
	return f
}

// Add appends an execution (running rows should be ignored by the connector).
func (f *N8n) Add(rec map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.executions = append([]map[string]any{rec}, f.executions...)
}

func (f *N8n) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-N8N-API-KEY") != f.apiKey {
			unauthorized(w)
			return
		}
		if r.URL.Path != "/api/v1/executions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, map[string]any{"data": f.executions, "nextCursor": nil})
	}
}
