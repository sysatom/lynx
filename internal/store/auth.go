package store

import (
	"context"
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

// CreateAPIToken stores a hashed token.
func (s *Store) CreateAPIToken(ctx context.Context, id, name, hash string) error {
	return s.client.APIToken.Create().
		SetID(id).
		SetName(name).
		SetTokenHash(hash).
		Exec(ctx)
}

// LookupAPIToken finds a token by hash.
func (s *Store) LookupAPIToken(ctx context.Context, hash string) (id string, ok bool, err error) {
	row, err := s.client.APIToken.Query().Where(apitoken.TokenHashEQ(hash)).Only(ctx)
	if err != nil {
		if gen.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	now := time.Now().UTC()
	_, _ = s.client.APIToken.UpdateOneID(row.ID).SetLastUsedAt(now).Save(ctx)
	return row.ID, true, nil
}

// APITokenMeta is safe token metadata.
type APITokenMeta struct {
	ID         string
	Name       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// ListAPITokens lists tokens without hashes.
func (s *Store) ListAPITokens(ctx context.Context) ([]APITokenMeta, error) {
	rows, err := s.client.APIToken.Query().Order(apitoken.ByCreatedAt()).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]APITokenMeta, 0, len(rows))
	for _, r := range rows {
		out = append(out, APITokenMeta{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt})
	}
	return out, nil
}

// DeleteAPIToken deletes by id and reports whether a row existed.
func (s *Store) DeleteAPIToken(ctx context.Context, id string) (bool, error) {
	n, err := s.client.APIToken.Delete().Where(apitoken.IDEQ(id)).Exec(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
