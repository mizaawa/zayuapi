//go:build integration

package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type videoRefundFixture struct {
	*testing.T
	user    *service.User
	group   *service.Group
	key     *service.APIKey
	account *service.Account
	at      time.Time
	model   string
	billing *usageBillingRepository
	logs    *usageLogRepository
}

func newVideoRefundFixture(t *testing.T) *videoRefundFixture {
	t.Helper()
	return newVideoRefundRouteFixture(t, service.PlatformCustom, service.PlatformCustom)
}

func newVideoRefundRouteFixture(t *testing.T, groupPlatform, accountPlatform string) *videoRefundFixture {
	t.Helper()
	client := testEntClient(t)
	f := &videoRefundFixture{T: t, at: time.Date(2004, 1, 20, 12, 0, 0, 0, time.UTC), model: "video-" + uniqueNano(),
		billing: &usageBillingRepository{db: integrationDB}, logs: newUsageLogRepositoryWithSQL(client, integrationDB)}
	t.Cleanup(f.cleanup)
	f.user = mustCreateUser(t, client, &service.User{Balance: 100})
	f.group = mustCreateGroup(t, client, &service.Group{Name: "custom-video-" + uniqueNano(), Platform: groupPlatform, RateMultiplier: 1})
	f.key = mustCreateApiKey(t, client, &service.APIKey{UserID: f.user.ID, GroupID: &f.group.ID, Key: "sk-" + uniqueNano()})
	f.account = mustCreateAccount(t, client, &service.Account{Name: "video-" + uniqueNano(), Platform: accountPlatform, Type: service.AccountTypeAPIKey})
	return f
}

// The billing repositories commit their own transactions. Hard-delete just our
// rows: bootstrap deliberately treats even soft-deleted Custom routes as history.
func (f *videoRefundFixture) cleanup() {
	f.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(f.T, err)
	defer func() { _ = tx.Rollback() }()
	if f.user != nil {
		// Deleting the user's keys enqueues invalidations after the cascade.
		// Capture only our keys' digests before they disappear.
		var cacheKeys pq.StringArray
		err := tx.QueryRowContext(ctx, `SELECT ARRAY(SELECT encode(sha256(convert_to(key,'UTF8')),'hex') FROM api_keys WHERE user_id=$1)`, f.user.ID).Scan(&cacheKeys)
		require.NoError(f.T, err)
		for _, query := range []string{
			`DELETE FROM usage_billing_dedup WHERE api_key_id IN (SELECT id FROM api_keys WHERE user_id=$1)`,
			`DELETE FROM usage_billing_dedup_archive WHERE api_key_id IN (SELECT id FROM api_keys WHERE user_id=$1)`,
			`DELETE FROM media_billing_reservations WHERE user_id=$1`, // cascades events
			`DELETE FROM usage_counter_refunds WHERE user_id=$1`,
			`DELETE FROM usage_counters WHERE user_id=$1`,
			`DELETE FROM users WHERE id=$1`, // cascades keys and logs
			`DELETE FROM dashboard_user_financials WHERE user_id=$1`,
			`DELETE FROM dashboard_balance_daily_changes WHERE user_id=$1`,
		} {
			_, err := tx.ExecContext(ctx, query, f.user.ID)
			require.NoError(f.T, err, query)
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM auth_cache_invalidation_outbox WHERE cache_key = ANY($1::char(64)[])`, cacheKeys)
		require.NoError(f.T, err)
	}
	if f.account != nil {
		_, err := tx.ExecContext(ctx, `DELETE FROM accounts WHERE id=$1`, f.account.ID)
		require.NoError(f.T, err)
	}
	if f.group != nil {
		_, err := tx.ExecContext(ctx, `DELETE FROM groups WHERE id=$1`, f.group.ID)
		require.NoError(f.T, err)
	}
	require.NoError(f.T, tx.Commit())
}

func (f *videoRefundFixture) quote(req string, key int64) service.MediaBillingQuote {
	rate, mode := 0.5, "video_per_request"
	return service.MediaBillingQuote{Command: service.UsageBillingCommand{RequestID: req, UserID: f.user.ID, APIKeyID: key, AccountID: f.account.ID, BalanceCost: 5, Platform: f.account.Platform, Model: f.model, ChargedAt: f.at},
		Usage: service.UsageLog{RequestID: req, UserID: f.user.ID, APIKeyID: key, AccountID: f.account.ID, GroupID: &f.group.ID, Model: f.model, RequestedModel: f.model, VideoCount: 1, BillingMode: &mode, ActualCost: 5, TotalCost: 8, OutputCost: 8, AccountRateMultiplier: &rate, CreatedAt: f.at}}
}

func (f *videoRefundFixture) charge(q *service.MediaBillingQuote, withLog bool) {
	f.Helper()
	res, err := f.billing.Apply(f.Context(), &q.Command)
	require.NoError(f.T, err)
	require.True(f.T, res.Applied)
	if withLog {
		f.log(q)
	}
}
func (f *videoRefundFixture) log(q *service.MediaBillingQuote) {
	f.Helper()
	_, err := f.logs.Create(f.Context(), &q.Usage)
	require.NoError(f.T, err)
}
func (f *videoRefundFixture) reverse(q service.MediaBillingQuote, applied bool) {
	f.Helper()
	result, err := f.billing.Reverse(f.Context(), &service.UsageBillingReversalCommand{ReversalRequestID: service.GrokMediaVideoRefundRequestID(strings.TrimPrefix(q.Command.RequestID, "video:")), Original: q.Command})
	require.NoError(f.T, err)
	require.Equal(f.T, applied, result.Applied)
}
func (f *videoRefundFixture) media() *service.MediaBillingReservation {
	f.Helper()
	id := "media:" + uniqueNano()
	r := &service.MediaBillingReservation{ID: id, GroupID: f.group.ID, Quote: f.quote(id, f.key.ID)}
	require.NoError(f.T, f.billing.ReserveMedia(f.Context(), r))
	require.NoError(f.T, f.billing.BindMediaTask(f.Context(), id, "task-"+uniqueNano(), service.SeedanceEndpointCreate))
	return r
}

type refundQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (f *videoRefundFixture) money(db refundQueryer, want float64, query string, args ...any) {
	f.Helper()
	var n float64
	require.NoError(f.T, db.QueryRowContext(f.Context(), query, args...).Scan(&n))
	require.Equal(f.T, want, n, query)
}
func (f *videoRefundFixture) balance(n float64) {
	f.Helper()
	f.money(integrationDB, n, "SELECT balance FROM users WHERE id=$1", f.user.ID)
}
func (f *videoRefundFixture) counter(db refundQueryer, day string, site, base, up float64) {
	f.Helper()
	var a, b, c float64
	require.NoError(f.T, db.QueryRowContext(f.Context(), `SELECT sum(actual_cost),sum(total_cost),sum(account_cost) FROM usage_counters WHERE user_id=$1 AND bucket_date=$2::date`, f.user.ID, day).Scan(&a, &b, &c))
	require.Equal(f.T, []float64{site, base, up}, []float64{a, b, c}, day)
}

func TestCustomVideoRefundNetOperations(t *testing.T) {
	f := newVideoRefundFixture(t)
	ctx := t.Context()
	client := testEntClient(t)
	// Exercise the actual startup repair on our own legacy default, not a group
	// looked up by name and borrowed from another fixture.
	require.NoError(t, client.Group.UpdateOneID(f.group.ID).SetName(service.PlatformCustom+"-default").Exec(ctx))
	require.NoError(t, ensureCustomDefaultGroup(ctx, client))
	route, err := client.Group.Get(ctx, f.group.ID)
	require.NoError(t, err)
	require.Equal(t, service.PlatformComposite, route.Platform)
	key2 := mustCreateApiKey(t, client, &service.APIKey{UserID: f.user.ID, Key: "sk-" + uniqueNano(), GroupID: &f.group.ID})
	failed := f.quote("video:"+uniqueNano(), f.key.ID)
	f.charge(&failed, true)
	other := f.quote(failed.Command.RequestID, key2.ID)
	f.charge(&other, true) // same upstream task, separate paid bill
	hold, success := f.media(), f.media()
	f.balance(80)
	upstream := 6.
	success.Quote.Usage.AccountStatsCost = &upstream
	require.NoError(t, f.billing.StageMediaOutcome(ctx, success.ID, &success.Quote))
	applied, err := f.billing.SettleMedia(ctx, success.ID, &success.Quote.Command)
	require.NoError(t, err)
	require.True(t, applied.Applied)
	require.NoError(t, f.billing.StageMediaOutcome(ctx, hold.ID, nil))
	f.balance(80) // a refund request is not a credit
	// Double polling must not double-credit a task, including across workers.
	type outcome struct {
		applied bool
		err     error
	}
	done := make(chan outcome, 2)
	for range 2 {
		go func() { r, e := f.billing.RefundMedia(ctx, hold.ID); done <- outcome{r != nil, e} }()
	}
	n := 0
	for range 2 {
		o := <-done
		require.NoError(t, o.err)
		if o.applied {
			n++
		}
	}
	require.Equal(t, 1, n)
	f.reverse(failed, true)
	f.reverse(failed, false)
	f.balance(90)
	settled, err := f.billing.RefundMedia(ctx, success.ID)
	require.NoError(t, err)
	require.Nil(t, settled)
	f.money(integrationDB, 1, "SELECT count(*) FROM media_billing_events WHERE reservation_id=$1 AND stage='refunded' AND amount=5", hold.ID)
	f.money(integrationDB, 0, `SELECT total_cost+actual_cost+account_stats_cost+output_cost FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, failed.Command.RequestID, f.key.ID)
	for _, day := range []string{"0001-01-01", f.at.Format("2006-01-02")} {
		f.counter(integrationDB, day, 10, 16, 7)
	}
	start := f.at.Truncate(24 * time.Hour)
	end := start.AddDate(0, 0, 1)
	ops, err := f.logs.GetOperationsDashboardData(ctx, start, end, start, end, start, end, "UTC", f.group.ID)
	require.NoError(t, err)
	require.Len(t, ops.Models, 1)
	require.Equal(t, 10., ops.Models[0].UserCost)
	require.Equal(t, 7., ops.Models[0].UpstreamCost)
	users, err := f.logs.GetOperationsUsersData(ctx, start, end, f.user.Email, f.user.ID)
	require.NoError(t, err)
	require.Len(t, users.Users, 1)
	require.Equal(t, 10., users.Users[0].UserCost)
	require.Equal(t, 7., users.Users[0].UpstreamCost)
	require.Len(t, users.Detail.Groups, 1)
	require.Equal(t, 10., users.Detail.Groups[0].UserCost)
	require.Equal(t, 7., users.Detail.Groups[0].UpstreamCost)
	require.Equal(t, ops.Models, users.Detail.Models)
	var groupFound bool
	for _, g := range ops.Groups {
		if g.GroupID == f.group.ID {
			groupFound = true
			require.Equal(t, users.Detail.Groups[0], g)
		}
	}
	require.True(t, groupFound)
	consumers, err := f.logs.GetUserBreakdownStats(ctx, start, end, usagestats.UserBreakdownDimension{Model: f.model}, 25)
	require.NoError(t, err)
	require.Len(t, consumers, 1)
	require.Equal(t, []float64{10, 16, 7}, []float64{consumers[0].ActualCost, consumers[0].Cost, consumers[0].AccountCost})
	require.EqualValues(t, 4, consumers[0].Requests)
	rank, err := f.logs.GetUserSpendingRanking(ctx, start, end, 10000)
	require.NoError(t, err)
	var found bool
	for _, u := range rank.Ranking {
		if u.UserID == f.user.ID {
			found = true
			require.Equal(t, 10., u.ActualCost)
		}
	}
	require.True(t, found)
}

func TestCustomVideoRefundLateAndRetainedLogs(t *testing.T) {
	f := newVideoRefundFixture(t)
	late := f.quote("video:"+uniqueNano(), f.key.ID)
	f.charge(&late, false)
	f.reverse(late, true)
	f.log(&late)
	retained := f.quote("video:"+uniqueNano(), f.key.ID)
	f.charge(&retained, true)
	_, err := integrationDB.ExecContext(t.Context(), "DELETE FROM usage_logs WHERE request_id=$1 AND api_key_id=$2", retained.Command.RequestID, f.key.ID)
	require.NoError(t, err)
	f.reverse(retained, true)
	f.reverse(retained, false)
	f.log(&retained)
	f.balance(100)
	f.counter(integrationDB, "0001-01-01", 0, 0, 0)
	f.counter(integrationDB, f.at.Format("2006-01-02"), 0, 0, 0)
	f.money(integrationDB, 0, `SELECT sum(actual_cost+total_cost+COALESCE(account_stats_cost,total_cost)+output_cost) FROM usage_logs WHERE user_id=$1`, f.user.ID)
}

func TestCustomVideoRefundHistorical(t *testing.T) {
	f := newVideoRefundFixture(t)
	ctx := t.Context()
	archived := f.quote("video:"+uniqueNano(), f.key.ID)
	f.charge(&archived, true)
	f.reverse(archived, true)
	notCredited := f.quote("video:"+uniqueNano(), f.key.ID)
	f.charge(&notCredited, true)
	media, partial := f.media(), f.media()
	for _, r := range []*service.MediaBillingReservation{media, partial} {
		_, err := f.billing.RefundMedia(ctx, r.ID)
		require.NoError(t, err)
	}
	f.balance(95)
	tx := testTx(t)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := tx.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	// Reproduce the old on-disk shapes without altering another connection's schema.
	exec("DROP TRIGGER usage_net_refunded_video ON usage_logs")
	exec(`UPDATE usage_logs SET total_cost=8,output_cost=8,account_stats_cost=NULL WHERE user_id=$1 AND request_id=$2`, f.user.ID, archived.Command.RequestID)
	exec(`UPDATE usage_logs SET actual_cost=5,total_cost=8,output_cost=8,account_stats_cost=NULL WHERE user_id=$1 AND request_id IN ($2,$3)`, f.user.ID, media.ID, partial.ID)
	exec(`UPDATE media_billing_events SET amount=1 WHERE reservation_id=$1 AND stage='refunded'`, partial.ID)
	exec(`WITH moved AS (DELETE FROM usage_billing_dedup WHERE api_key_id=$1 AND request_id=$2 RETURNING *)
        INSERT INTO usage_billing_dedup_archive (request_id,api_key_id,request_fingerprint,created_at,counters_recorded) SELECT request_id,api_key_id,request_fingerprint,created_at,counters_recorded FROM moved`, f.key.ID, archived.Command.RequestID)
	// A similarly named ID is not a refund without the genuine reverse fingerprint.
	exec(`INSERT INTO usage_billing_dedup(request_id,api_key_id,request_fingerprint) VALUES ($1,$2,repeat('0',64))`, service.GrokMediaVideoRefundRequestID(strings.TrimPrefix(notCredited.Command.RequestID, "video:")), f.key.ID)
	migration, err := migrations.FS.ReadFile("235_custom_video_refund_usage.sql")
	require.NoError(t, err)
	precision, err := migrations.FS.ReadFile("235_custom_video_refund_usage_precision.sql")
	require.NoError(t, err)
	for range 2 {
		exec(string(migration))
		exec(string(precision))
		f.money(tx, 95, "SELECT balance FROM users WHERE id=$1", f.user.ID)
		f.counter(tx, "0001-01-01", 10, 16, 8)
		f.counter(tx, f.at.Format("2006-01-02"), 10, 16, 8)
		for _, id := range []string{archived.Command.RequestID, media.ID} {
			f.money(tx, 0, `SELECT actual_cost+total_cost+account_stats_cost+output_cost FROM usage_logs WHERE api_key_id=$1 AND request_id=$2`, f.key.ID, id)
		}
		for _, id := range []string{notCredited.Command.RequestID, partial.ID} {
			f.money(tx, 5, `SELECT actual_cost FROM usage_logs WHERE api_key_id=$1 AND request_id=$2`, f.key.ID, id)
		}
	}
}

func TestCustomVideoRefundPurgedMediaReservation(t *testing.T) {
	f := newVideoRefundRouteFixture(t, service.PlatformComposite, service.PlatformCustom)
	r := f.media()
	ctx := t.Context()
	f.balance(95)
	// An older display row may have retained the gross upstream price as well.
	_, err := integrationDB.ExecContext(ctx, `UPDATE usage_logs SET total_cost=8,account_stats_cost=NULL WHERE request_id=$1 AND api_key_id=$2`, r.ID, f.key.ID)
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, `DELETE FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, r.ID, f.key.ID)
	require.NoError(t, err)
	f.counter(integrationDB, "0001-01-01", 5, 8, 4)
	for i := range 2 {
		refunded, err := f.billing.RefundMedia(ctx, r.ID)
		require.NoError(t, err)
		require.Equal(t, i == 0, refunded != nil)
		f.balance(100)
	}
	for _, day := range []string{"0001-01-01", f.at.Format("2006-01-02")} {
		f.counter(integrationDB, day, 0, 0, 0)
		f.money(integrationDB, 1, `SELECT sum(requests) FROM usage_counters WHERE user_id=$1 AND bucket_date=$2::date`, f.user.ID, day)
	}
	f.money(integrationDB, 0, `SELECT count(*) FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, r.ID, f.key.ID)
	f.money(integrationDB, 0, `SELECT count(*) FROM usage_counter_refunds WHERE request_id=$1 AND api_key_id=$2`, r.ID, f.key.ID)
}

func TestCustomVideoRefundWalletPrecision(t *testing.T) {
	f := newVideoRefundFixture(t)
	id := "media:" + uniqueNano()
	quote := f.quote(id, f.key.ID)
	quote.Command.BalanceCost = 0.30000000000000004
	r := &service.MediaBillingReservation{ID: id, GroupID: f.group.ID, Quote: quote}
	require.NoError(t, f.billing.ReserveMedia(t.Context(), r))
	f.balance(99.7)
	refunded, err := f.billing.RefundMedia(t.Context(), id)
	require.NoError(t, err)
	require.NotNil(t, refunded)
	f.balance(100)

	tx := testTx(t)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := tx.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	proof := func(want float64) {
		t.Helper()
		f.money(tx, want, `SELECT custom_video_full_refund(id,api_key_id,user_id,account_id,group_id)::int FROM media_billing_reservations WHERE id=$1`, id)
	}
	proof(1)
	exec(`UPDATE media_billing_events SET amount=amount-0.00000001 WHERE reservation_id=$1 AND ordinal=3`, id)
	proof(0) // even one ledger unit short is not full
	exec(`UPDATE usage_logs SET actual_cost=0.3,total_cost=8,account_stats_cost=NULL WHERE request_id=$1`, id)
	fix, err := migrations.FS.ReadFile("235_custom_video_refund_usage_precision.sql")
	require.NoError(t, err)
	exec(string(fix))
	f.counter(tx, "0001-01-01", 0.3, 8, 4)
	exec(`UPDATE media_billing_events SET amount=0.3 WHERE reservation_id=$1 AND ordinal=3`, id)
	for range 2 {
		exec(string(fix))
		f.counter(tx, "0001-01-01", 0, 0, 0)
		f.money(tx, 100, "SELECT balance FROM users WHERE id=$1", f.user.ID)
	}
	exec(`UPDATE media_billing_reservations SET quote=jsonb_set(jsonb_set(quote,'{quote,usage,VideoCount}','0'),'{quote,usage,BillingMode}','"image"') WHERE id=$1`, id)
	proof(0) // media: by itself is not a video identity
}

// Use real debit/credit identities and then recreate the 235 on-disk display
// amounts. Do not infer full refunds for the other account, group, or media type.
func TestCustomVideoRefundCompositeHistory(t *testing.T) {
	for _, tc := range []struct {
		name, group, account string
		video, full, net     bool
	}{
		{"custom-video", service.PlatformComposite, service.PlatformCustom, true, true, true},
		{"other-account", service.PlatformComposite, service.PlatformOpenAI, true, true, false},
		{"other-group", service.PlatformOpenAI, service.PlatformCustom, true, true, false},
		{"image", service.PlatformComposite, service.PlatformCustom, false, true, false},
		{"partial", service.PlatformComposite, service.PlatformCustom, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVideoRefundRouteFixture(t, tc.group, tc.account)
			ctx := t.Context()
			id := "media:" + uniqueNano()
			q := f.quote(id, f.key.ID)
			if !tc.video {
				mode, size := "image", "1K"
				q.Usage.VideoCount, q.Usage.ImageCount, q.Usage.BillingMode, q.Usage.ImageSize = 0, 1, &mode, &size
			}
			r := &service.MediaBillingReservation{ID: id, GroupID: f.group.ID, MediaProtocol: "sora", Quote: q}
			require.NoError(t, f.billing.ReserveMedia(ctx, r))
			_, err := f.billing.RefundMedia(ctx, id)
			require.NoError(t, err)
			f.balance(100)
			tx := testTx(t)
			exec := func(query string, args ...any) {
				t.Helper()
				_, err := tx.ExecContext(ctx, query, args...)
				require.NoError(t, err)
			}
			migration := func(name string) {
				t.Helper()
				sql, err := migrations.FS.ReadFile(name)
				require.NoError(t, err)
				exec(string(sql))
			}
			migration("235_custom_video_refund_usage.sql")
			migration("235_custom_video_refund_usage_precision.sql")
			if !tc.full {
				exec(`UPDATE media_billing_events SET amount=amount-0.00000001 WHERE reservation_id=$1 AND stage='refunded'`, id)
			}
			exec(`UPDATE usage_logs SET actual_cost=5,total_cost=8,output_cost=8,account_stats_cost=NULL WHERE request_id=$1 AND api_key_id=$2`, id, f.key.ID)
			f.counter(tx, "0001-01-01", 5, 8, 4)
			for range 2 {
				migration("236_composite_custom_video_refund_usage.sql")
				site, base, upstream := 5., 8., 4.
				if tc.net {
					site, base, upstream = 0, 0, 0
				}
				f.money(tx, site, `SELECT actual_cost FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, id, f.key.ID)
				f.money(tx, base, `SELECT total_cost FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, id, f.key.ID)
				f.counter(tx, "0001-01-01", site, base, upstream)
				f.counter(tx, f.at.Format("2006-01-02"), site, base, upstream)
				f.money(tx, 100, `SELECT balance FROM users WHERE id=$1`, f.user.ID)
			}
		})
	}
}
