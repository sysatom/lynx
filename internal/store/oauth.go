package store

import (
	"context"

	"github.com/bytedance/sonic"
	"github.com/sysatom/lynx/internal/store/ent/gen/oauthconnection"
)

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
