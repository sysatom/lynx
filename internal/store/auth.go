package store

import (
	"context"
	"strings"
	"time"

	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/apitoken"
	"github.com/sysatom/lynx/internal/store/ent/gen/session"
)

// User is the single-instance account.
type User struct {
	ID             string
	PasswordHash   string
	TOTPSecretEnc  string
	TOTPEnabled    bool
	RecoveryHashes []string
	CreatedAt      time.Time
}

// GetUser returns the sole user if present.
func (s *Store) GetUser(ctx context.Context) (*User, error) {
	row, err := s.client.User.Query().First(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &User{
		ID: row.ID, PasswordHash: row.PasswordHash, TOTPSecretEnc: row.TotpSecretEnc,
		TOTPEnabled: row.TotpEnabled, RecoveryHashes: row.RecoveryHashes, CreatedAt: row.CreatedAt,
	}, nil
}

// CreateUser inserts the single user.
func (s *Store) CreateUser(ctx context.Context, u User) error {
	return s.client.User.Create().
		SetID(u.ID).
		SetPasswordHash(u.PasswordHash).
		SetTotpSecretEnc(u.TOTPSecretEnc).
		SetTotpEnabled(u.TOTPEnabled).
		SetRecoveryHashes(u.RecoveryHashes).
		SetCreatedAt(u.CreatedAt).
		Exec(ctx)
}

// UpdateUserTOTP updates TOTP fields.
func (s *Store) UpdateUserTOTP(ctx context.Context, id, secretEnc string, enabled bool, recovery []string) error {
	return s.client.User.UpdateOneID(id).
		SetTotpSecretEnc(secretEnc).
		SetTotpEnabled(enabled).
		SetRecoveryHashes(recovery).
		Exec(ctx)
}

// UpdatePassword sets a new password hash.
func (s *Store) UpdatePassword(ctx context.Context, id, hash string) error {
	return s.client.User.UpdateOneID(id).SetPasswordHash(hash).Exec(ctx)
}

// CreateSession stores a session row.
func (s *Store) CreateSession(ctx context.Context, id, userID string, expires time.Time) error {
	return s.client.Session.Create().
		SetID(id).
		SetUserID(userID).
		SetExpiresAt(expires).
		Exec(ctx)
}

// GetSession returns user id if session is valid.
func (s *Store) GetSession(ctx context.Context, id string) (userID string, ok bool, err error) {
	row, err := s.client.Session.Query().Where(session.IDEQ(id)).Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if time.Now().After(row.ExpiresAt) {
		_, _ = s.client.Session.Delete().Where(session.IDEQ(id)).Exec(ctx)
		return "", false, nil
	}
	return row.UserID, true, nil
}

// DeleteSession removes a session.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.client.Session.Delete().Where(session.IDEQ(id)).Exec(ctx)
	return err
}

// CreateAPIToken stores a hashed token and optional metadata.
func (s *Store) CreateAPIToken(ctx context.Context, id, name, note, hash string, allowedSources []string) error {
	return s.client.APIToken.Create().
		SetID(id).
		SetName(name).
		SetNote(note).
		SetAllowedSources(normalizeTokenSources(allowedSources)).
		SetTokenHash(hash).
		Exec(ctx)
}

// LookupAPIToken finds a token by hash. It does not update last_used_at;
// call TouchAPITokenLastUsed after a successful ingest.
func (s *Store) LookupAPIToken(ctx context.Context, hash string) (*APITokenMeta, error) {
	row, err := s.client.APIToken.Query().Where(apitoken.TokenHashEQ(hash)).Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	meta := tokenMeta(row)
	return &meta, nil
}

// apiTokenLastUsedMinInterval is the minimum time between last_used_at writes
// so a chatty exporter does not update the row on every request.
const apiTokenLastUsedMinInterval = time.Minute

// TouchAPITokenLastUsed records that the token was used to ingest events.
// Writes are debounced to at most once per apiTokenLastUsedMinInterval.
func (s *Store) TouchAPITokenLastUsed(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	now := time.Now().UTC()
	cutoff := now.Add(-apiTokenLastUsedMinInterval)
	n, err := s.client.APIToken.Update().
		Where(
			apitoken.IDEQ(id),
			apitoken.Or(apitoken.LastUsedAtIsNil(), apitoken.LastUsedAtLT(cutoff)),
		).
		SetLastUsedAt(now).
		Save(ctx)
	if err != nil {
		return err
	}
	_ = n
	return nil
}

// APITokenMeta is safe token metadata (no hash, no secret).
type APITokenMeta struct {
	ID             string
	Name           string
	Note           string
	AllowedSources []string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

func tokenMeta(r *gen.APIToken) APITokenMeta {
	sources := r.AllowedSources
	if sources == nil {
		sources = []string{}
	}
	return APITokenMeta{
		ID: r.ID, Name: r.Name, Note: r.Note, AllowedSources: sources,
		CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt,
	}
}

// ListAPITokens lists tokens without hashes.
func (s *Store) ListAPITokens(ctx context.Context) ([]APITokenMeta, error) {
	rows, err := s.client.APIToken.Query().Order(apitoken.ByCreatedAt()).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]APITokenMeta, 0, len(rows))
	for _, r := range rows {
		out = append(out, tokenMeta(r))
	}
	return out, nil
}

// UpdateAPIToken updates editable metadata (name, note, source allowlist).
func (s *Store) UpdateAPIToken(ctx context.Context, id, name, note string, allowedSources []string) (bool, error) {
	n, err := s.client.APIToken.Update().
		Where(apitoken.IDEQ(id)).
		SetName(name).
		SetNote(note).
		SetAllowedSources(normalizeTokenSources(allowedSources)).
		Save(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// DeleteAPIToken deletes by id and reports whether a row existed.
func (s *Store) DeleteAPIToken(ctx context.Context, id string) (bool, error) {
	n, err := s.client.APIToken.Delete().Where(apitoken.IDEQ(id)).Exec(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func normalizeTokenSources(sources []string) []string {
	if len(sources) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(sources))
	seen := map[string]struct{}{}
	for _, raw := range sources {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// TokenAllowsSource reports whether a token may ingest the given source.
// An empty allowlist permits every source.
func TokenAllowsSource(allowed []string, source string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, s := range allowed {
		if s == source {
			return true
		}
	}
	return false
}
