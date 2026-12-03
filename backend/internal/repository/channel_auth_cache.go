package repository

import (
	"context"
	"github.com/lib/pq"
)

// ListKeysByGroupIDs mirrors ListKeysByGroupID's soft-delete filter, with one
// array parameter for all groups affected by a channel replacement.
func (r *apiKeyRepository) ListKeysByGroupIDs(ctx context.Context, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.sql.QueryContext(ctx, "SELECT key FROM api_keys WHERE group_id=ANY($1) AND deleted_at IS NULL", pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}
