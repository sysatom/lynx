// Package minifluxtest provides a fake Miniflux API server shared by
// the connector unit tests and the BDD specs.
package minifluxtest

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"

	"github.com/bytedance/sonic"
)

// Entry is one Miniflux entry as the fake serves it.
type Entry struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	PublishedAt string `json:"published_at"`
}

// Fake is a running fake Miniflux server.
type Fake struct {
	mu           sync.Mutex
	token        string
	entries      []Entry
	baselineSeen bool
	srv          *httptest.Server
}

// New starts a fake serving the given entries (ascending by ID) and
// requiring token as the X-Auth-Token header value.
func New(token string, entries []Entry) *Fake {
	f := &Fake{token: token, entries: entries}
	f.srv = httptest.NewServer(f.handler())
	return f
}

// URL returns the fake server's base URL.
func (f *Fake) URL() string { return f.srv.URL }

// Close stops the fake server.
func (f *Fake) Close() { f.srv.Close() }

// Add appends an entry to the fake's list.
func (f *Fake) Add(e Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, e)
}

// SawBaseline reports whether a newest-first (baseline) request arrived.
func (f *Fake) SawBaseline() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.baselineSeen
}

func (f *Fake) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != f.token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		q := r.URL.Query()
		var out []Entry
		if q.Get("direction") == "desc" {
			f.baselineSeen = true
			if len(f.entries) > 0 {
				out = append(out, f.entries[len(f.entries)-1])
			}
		} else {
			after, _ := strconv.ParseInt(q.Get("after_entry_id"), 10, 64)
			for _, e := range f.entries {
				if e.ID > after {
					out = append(out, e)
				}
			}
		}
		if out == nil {
			out = []Entry{}
		}
		w.Header().Set("Content-Type", "application/json")
		body, err := sonic.Marshal(map[string]any{"total": len(out), "entries": out})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	}
}
