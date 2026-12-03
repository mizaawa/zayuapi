//go:build unit

package repository_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestReplacePricingConfigDiscardsUncommittedSnapshots(t *testing.T) {
	for _, failure := range []string{"read-back", "commit"} {
		t.Run(failure, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			// Any accidental out-of-tx read must fail instead of silently getting a second connection.
			db.SetMaxOpenConns(1)
			want := errors.New(failure)
			snapshot := func(header string, source string) {
				cols := strings.Fields("id name description status model_mapping billing_model_source restrict_models features features_config apply_pricing_to_account_stats created_at updated_at")
				now := time.Now()
				mock.ExpectQuery(header).WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows(cols).AddRow(9, "c", "d", "active", []byte("{}"), source, false, "", []byte("{}"), false, now, now))
				for _, table := range []string{"channel_groups", "channel_model_pricing", "channel_account_stats_pricing_rules"} {
					mock.ExpectQuery("FROM " + table + " WHERE").WillReturnRows(sqlmock.NewRows([]string{"id"}))
				}
			}
			mock.ExpectBegin()
			snapshot(`FROM channels WHERE id = \$1 FOR UPDATE`, "requested")
			mock.ExpectExec("UPDATE channels SET billing_model_source").WillReturnResult(sqlmock.NewResult(0, 1))
			if failure == "read-back" {
				mock.ExpectQuery(`FROM channels WHERE id = \$1`).WillReturnError(want)
				mock.ExpectRollback()
			} else {
				snapshot(`FROM channels WHERE id = \$1`, "upstream")
				mock.ExpectCommit().WillReturnError(want)
			}
			b, a, changed, err := repository.NewChannelRepository(db).ReplacePricingConfig(ctx, 9, &service.Channel{BillingModelSource: "upstream", FeaturesConfig: map[string]any{}, ModelMapping: map[string]map[string]string{}})
			require.ErrorIs(t, err, want)
			require.Nil(t, b)
			require.Nil(t, a)
			require.False(t, changed)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestReplacePricingConfigBatchesAuthKeyLookup(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectQuery(`SELECT key FROM api_keys WHERE group_id=ANY\(\$1\) AND deleted_at IS NULL`).WithArgs("{1,2,3}").WillReturnRows(sqlmock.NewRows([]string{"key"}).AddRow("a").AddRow("b"))
	reader, ok := repository.NewAPIKeyRepository(nil, db).(interface {
		ListKeysByGroupIDs(context.Context, []int64) ([]string, error)
	})
	require.True(t, ok)
	keys, err := reader.ListKeysByGroupIDs(context.Background(), []int64{1, 2, 3})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, keys)
	require.NoError(t, mock.ExpectationsWereMet())
}
