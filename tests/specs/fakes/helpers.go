// Package fakes provides httptest servers that mimic the public APIs
// of Lynx polling connectors, shared by the BDD specs.
package fakes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/bytedance/sonic"
)

// SharedToken is the credential every BDD fake expects, unless a
// service uses a distinct password or username documented on its type.
const SharedToken = "bdd-connector-token"

// SharedPassword is used by fakes that authenticate with a password
// rather than a bearer token (Duplicati, Shiori).
const SharedPassword = "bdd-connector-password"

// SharedUser is the username for fakes that require one (Shiori, Navidrome).
const SharedUser = "bdd-user"

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	body, err := sonic.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(body)
}

func readJSON(r *http.Request, dest any) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	return sonic.Unmarshal(body, dest)
}

func unauthorized(w http.ResponseWriter) {
	w.WriteHeader(http.StatusUnauthorized)
}

func bearerOK(r *http.Request, token string) bool {
	return r.Header.Get("Authorization") == "Bearer "+token
}

type server struct {
	mu  sync.Mutex
	srv *httptest.Server
}

func (s *server) start(h http.Handler) {
	s.srv = httptest.NewServer(h)
}

// URL returns the fake base URL.
func (s *server) URL() string { return s.srv.URL }

// Close stops the fake server.
func (s *server) Close() {
	if s.srv != nil {
		s.srv.Close()
	}
}
