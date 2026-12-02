package store

import (
	"context"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/internal/store/ent/gen"
	"github.com/sysatom/lynx/internal/store/ent/gen/oauthconnection"
)

// OAuthConnection is one sealed provider row. AccessTokenEnc and
// RefreshTokenEnc are ciphertext; callers must unseal them and must
// not write them to logs or API responses.
type OAuthConnection struct {
	Provider        string
	AccessTokenEnc  string
	RefreshTokenEnc string
	Meta            map[string]any
	UpdatedAt       time.Time
}

// UpsertOAuth stores encrypted OAuth tokens for a provider.
func (s *Store) UpsertOAuth(ctx context.Context, provider, accessEnc, refreshEnc string, meta []byte) error {
	metaMap := map[string]any{}
	if len(meta) > 0 {
		if err := sonic.Unmarshal(meta, &metaMap); err != nil {
			return err
		}
	}
	return s.client.OAuthConnection.Create().
		SetID(provider).
		SetProvider(provider).
		SetAccessTokenEnc(accessEnc).
		SetRefreshTokenEnc(refreshEnc).
		SetMeta(metaMap).
		OnConflictColumns(oauthconnection.FieldProvider).
		UpdateNewValues().
		Exec(ctx)
}

// GetOAuth loads the sealed connection for a provider, or nil if none exists.
func (s *Store) GetOAuth(ctx context.Context, provider string) (*OAuthConnection, error) {
	row, err := s.client.OAuthConnection.Get(ctx, provider)
	if err != nil {
		if gen.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	meta := map[string]any{}
	for k, v := range row.Meta {
		meta[k] = v
	}
	return &OAuthConnection{
		Provider:        row.Provider,
		AccessTokenEnc:  row.AccessTokenEnc,
		RefreshTokenEnc: row.RefreshTokenEnc,
		Meta:            meta,
		UpdatedAt:       row.UpdatedAt,
	}, nil
}

// DeleteOAuth removes the sealed connection for a provider and reports
// whether a row existed.
func (s *Store) DeleteOAuth(ctx context.Context, provider string) (bool, error) {
	n, err := s.client.OAuthConnection.Delete().Where(oauthconnection.ProviderEQ(provider)).Exec(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// UpdateOAuthMeta replaces the public identity metadata for a provider.
func (s *Store) UpdateOAuthMeta(ctx context.Context, provider string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	n, err := s.client.OAuthConnection.Update().
		Where(oauthconnection.ProviderEQ(provider)).
		SetMeta(meta).
		Save(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("oauth connection %q not found", provider)
	}
	return nil
}
