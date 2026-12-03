package service

import "context"

// InvalidateAuthCacheByGroupIDs reuses key invalidation but avoids one database
// read per channel binding. Keep the single-group path for older repository adapters.
func (s *APIKeyService) InvalidateAuthCacheByGroupIDs(ctx context.Context, ids []int64) {
	if repo, ok := s.apiKeyRepo.(interface {
		ListKeysByGroupIDs(context.Context, []int64) ([]string, error)
	}); ok {
		keys, err := repo.ListKeysByGroupIDs(ctx, ids)
		if err == nil {
			s.deleteAuthCacheByKeys(ctx, keys)
		}
		return
	}
	for _, gid := range ids {
		s.InvalidateAuthCacheByGroupID(ctx, gid)
	}
}
