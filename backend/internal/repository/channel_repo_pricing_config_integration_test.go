//go:build integration

package repository

import (
	"context"
	"math"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func importTestChannel(t *testing.T, r service.ChannelRepository) *service.Channel {
	t.Helper()
	ctx := context.Background()
	ch := &service.Channel{Name: "import-" + uniqueNano(), Description: "keep description", Status: "disabled", Features: "keep display features", BillingModelSource: "requested",
		FeaturesConfig: map[string]any{"unrelated": true, "web_search_emulation": map[string]any{"anthropic": true}}, ModelPricing: []service.ChannelModelPricing{{Platform: "anthropic", Models: []string{"old"}}}}
	require.NoError(t, r.Create(ctx, ch))
	t.Cleanup(func() { require.NoError(t, r.Delete(ctx, ch.ID)) })
	loaded, err := r.GetByID(ctx, ch.ID)
	require.NoError(t, err)
	return loaded
}
func importTestGroup(t *testing.T, platform string) int64 {
	t.Helper()
	id := mustCreateGroup(t, integrationEntClient, &service.Group{Name: "import-group-" + uniqueNano(), Platform: platform}).ID
	t.Cleanup(func() { _, err := integrationDB.Exec("DELETE FROM groups WHERE id=$1", id); require.NoError(t, err) })
	return id
}
func importTestAccount(t *testing.T, platform string) int64 {
	t.Helper()
	id := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "import-account-" + uniqueNano(), Platform: platform, Type: service.AccountTypeAPIKey}).ID
	t.Cleanup(func() { _, err := integrationDB.Exec("DELETE FROM accounts WHERE id=$1", id); require.NoError(t, err) })
	return id
}
func importTestConfig() *service.Channel {
	return &service.Channel{BillingModelSource: "upstream", FeaturesConfig: map[string]any{}, ModelMapping: map[string]map[string]string{}, RestrictModels: true}
}

func TestReplacePricingConfigPostgresRoundTripAndNoOp(t *testing.T) {
	ctx := context.Background()
	r := NewChannelRepository(integrationDB)
	custom := importTestGroup(t, "composite")
	aid := importTestAccount(t, "custom")
	old := importTestChannel(t, r)
	zero, price, precise := 0.0, 0.125, 0.123456789012345
	c := importTestConfig()
	c.Name = "do not overwrite"
	c.GroupIDs = []int64{custom}
	c.FeaturesConfig["bedrock_cc_compat"] = true
	c.ModelMapping["composite"] = map[string]string{"old": "new"}
	c.ApplyPricingToAccountStats = false
	c.ModelPricing = []service.ChannelModelPricing{
		{Platform: "antigravity", Models: []string{"legacy"}, BillingMode: service.BillingModeTokenPeak, InputPrice: &precise, OutputPrice: &zero, TimeWindows: []service.TokenPriceWindow{{Start: "18:30", End: "06:00", ImageInputPrice: &price}}},
		{Platform: "custom", Models: []string{"video"}, BillingMode: service.BillingModeVideoPerRequest, Intervals: []service.PricingInterval{{TierLabel: "1080p", PerRequestPrice: &price, SortOrder: 2}, {TierLabel: "720p", PerRequestPrice: &zero, SortOrder: 1}}},
	}
	c.AccountStatsPricingRules = []service.AccountStatsPricingRule{
		{Name: "custom rule", GroupIDs: []int64{custom}, AccountIDs: []int64{aid}, Pricing: []service.ChannelModelPricing{{Platform: "custom", Models: []string{"m"}, ImageInputPrice: &price, Intervals: []service.PricingInterval{{InputPrice: &zero}}}}},
		{Name: "legacy wildcard", AccountIDs: []int64{aid}, Pricing: []service.ChannelModelPricing{{Platform: "", Models: []string{"old"}}, {Platform: "composite", Models: []string{"other"}, TimeWindows: c.ModelPricing[0].TimeWindows, BillingMode: service.BillingModeTokenPeak, InputPrice: &price, OutputPrice: &price}}},
	}
	c.ModelPricing[1].MediaLimits = &service.MediaLimits{MaxImages: new(0), MaxVideos: new(2), Ratios: []string{"16:9"}}
	c.AccountStatsPricingRules[0].Pricing = append(c.AccountStatsPricingRules[0].Pricing, service.ChannelModelPricing{Platform: "custom", Models: []string{"video-stats"}, BillingMode: service.BillingModeVideo, PerRequestPrice: &price, MediaLimits: &service.MediaLimits{MaxAudios: new(0), MaxVideos: new(0), MinSeconds: new(3), MaxSeconds: new(6)}})
	before, after, changed, err := r.ReplacePricingConfig(ctx, old.ID, c)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, old, before)
	dbAfter, err := r.GetByID(ctx, old.ID)
	require.NoError(t, err)
	require.Equal(t, dbAfter, after)
	require.Equal(t, old.Name, after.Name)
	require.Equal(t, old.Description, after.Description)
	require.Equal(t, old.Status, after.Status)
	require.Equal(t, old.Features, after.Features)
	require.Equal(t, old.CreatedAt, after.CreatedAt)
	require.Equal(t, map[string]any{"unrelated": true, "bedrock_cc_compat": true}, after.FeaturesConfig)
	require.Equal(t, c.ModelMapping, after.ModelMapping)
	require.Equal(t, c.ModelPricing[1].MediaLimits, after.ModelPricing[1].MediaLimits)
	require.Equal(t, c.AccountStatsPricingRules[0].Pricing[1].MediaLimits, after.AccountStatsPricingRules[0].Pricing[1].MediaLimits)
	require.Equal(t, []int64{custom}, after.GroupIDs)
	require.Len(t, after.ModelPricing, 2)
	require.Equal(t, "antigravity", after.ModelPricing[0].Platform)
	require.Equal(t, 0.123456789012, *after.ModelPricing[0].InputPrice)
	require.Equal(t, c.ModelPricing[0].TimeWindows, after.ModelPricing[0].TimeWindows)
	require.Equal(t, "720p", after.ModelPricing[1].Intervals[0].TierLabel)
	require.Equal(t, after.ModelPricing[1].ID, after.ModelPricing[1].Intervals[0].PricingID)
	require.Len(t, after.AccountStatsPricingRules, 2)
	require.Equal(t, "custom rule", after.AccountStatsPricingRules[0].Name)
	require.Equal(t, &price, after.AccountStatsPricingRules[0].Pricing[0].ImageInputPrice)
	require.Equal(t, &zero, after.AccountStatsPricingRules[0].Pricing[0].Intervals[0].InputPrice)
	require.Equal(t, "", after.AccountStatsPricingRules[1].Pricing[0].Platform)
	require.Equal(t, "composite", after.AccountStatsPricingRules[1].Pricing[1].Platform)
	require.Equal(t, c.ModelPricing[0].TimeWindows, after.AccountStatsPricingRules[1].Pricing[1].TimeWindows)
	// File contains no generated IDs and is in caller order (the DB sorts tiers).
	c.ModelPricing[0].InputPrice = after.ModelPricing[0].InputPrice
	b, a, changed, err := r.ReplacePricingConfig(ctx, old.ID, c)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, after, b)
	require.Equal(t, b, a)
	// An explicitly empty replacement clears every child, including dormant rules.
	b, a, changed, err = r.ReplacePricingConfig(ctx, old.ID, importTestConfig())
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, after, b)
	require.Empty(t, a.GroupIDs)
	require.Empty(t, a.ModelPricing)
	require.Empty(t, a.AccountStatsPricingRules)
	require.Empty(t, a.ModelMapping)
	require.Equal(t, map[string]any{"unrelated": true}, a.FeaturesConfig)
}

func TestReplacePricingConfigPostgresReferenceErrorsAndRollback(t *testing.T) {
	ctx := context.Background()
	r := NewChannelRepository(integrationDB)
	gid := importTestGroup(t, "custom")
	taken := importTestGroup(t, "anthropic")
	deleted := importTestGroup(t, "custom")
	account := importTestAccount(t, "openai")
	deadAccount := importTestAccount(t, "custom")
	old := importTestChannel(t, r)
	other := importTestChannel(t, r)
	require.NoError(t, r.SetGroupIDs(ctx, other.ID, []int64{taken}))
	_, err := integrationDB.Exec("UPDATE groups SET deleted_at=now() WHERE id=$1", deleted)
	require.NoError(t, err)
	_, err = integrationDB.Exec("UPDATE accounts SET deleted_at=now() WHERE id=$1", deadAccount)
	require.NoError(t, err)
	for _, tc := range []struct {
		name, path string
		edit       func(*service.Channel)
	}{
		{"missing group", "group_ids[0]", func(c *service.Channel) { c.GroupIDs = []int64{math.MaxInt64} }},
		{"soft-deleted group", "group_ids[0]", func(c *service.Channel) { c.GroupIDs = []int64{deleted} }},
		{"occupied", "group_ids[1]", func(c *service.Channel) { c.GroupIDs = []int64{gid, taken} }},
		{"wrong group profile", "account_stats_pricing_rules[0].group_ids[0]", func(c *service.Channel) { c.AccountStatsPricingRules[0].Pricing[0].Platform = "gemini" }},
		{"missing account", "account_stats_pricing_rules[0].account_ids[0]", func(c *service.Channel) { c.AccountStatsPricingRules[0].AccountIDs = []int64{math.MaxInt64} }},
		{"soft-deleted account", "account_stats_pricing_rules[0].account_ids[0]", func(c *service.Channel) { c.AccountStatsPricingRules[0].AccountIDs = []int64{deadAccount} }},
		{"wrong account profile", "account_stats_pricing_rules[0].account_ids[0]", func(c *service.Channel) { c.AccountStatsPricingRules[0].AccountIDs = []int64{account} }},
		// DB rejects a stats numeric after header, bindings, main cards and rule inserts.
		{"late write fails", "", func(c *service.Channel) { v := 1e25; c.AccountStatsPricingRules[0].Pricing[0].InputPrice = &v }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := importTestConfig()
			c.GroupIDs = []int64{gid}
			c.ModelPricing = []service.ChannelModelPricing{{Platform: "custom", Models: []string{"new"}}}
			c.AccountStatsPricingRules = []service.AccountStatsPricingRule{{GroupIDs: []int64{gid}, Pricing: []service.ChannelModelPricing{{Platform: "custom", Models: []string{"m"}}}}}
			tc.edit(c)
			b, a, changed, err := r.ReplacePricingConfig(ctx, old.ID, c)
			require.Error(t, err)
			require.Nil(t, b)
			require.Nil(t, a)
			require.False(t, changed)
			if tc.path != "" {
				require.Equal(t, tc.path, infraerrors.FromError(err).Metadata["path"])
			}
			if tc.name == "occupied" {
				require.ErrorIs(t, err, service.ErrGroupAlreadyInChannel)
			}
			loaded, err := r.GetByID(ctx, old.ID)
			require.NoError(t, err)
			require.Equal(t, old, loaded)
		})
	}
}

func TestReplacePricingConfigPostgresConcurrentSnapshots(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := NewChannelRepository(integrationDB)
	old := importTestChannel(t, r)
	type result struct {
		b, a *service.Channel
		err  error
	}
	done := make(chan result, 2)
	start := make(chan struct{})
	for _, model := range []string{"first", "second"} {
		go func() {
			<-start
			c := importTestConfig()
			c.ModelPricing = []service.ChannelModelPricing{{Platform: "custom", Models: []string{model}}}
			b, a, _, err := r.ReplacePricingConfig(ctx, old.ID, c)
			done <- result{b, a, err}
		}()
	}
	close(start)
	x, y := <-done, <-done
	require.NoError(t, x.err)
	require.NoError(t, y.err)
	if x.b.ModelPricing[0].Models[0] != "old" {
		x, y = y, x
	}
	require.Equal(t, old, x.b)
	require.Equal(t, x.a, y.b)
	last, err := r.GetByID(ctx, old.ID)
	require.NoError(t, err)
	require.Equal(t, y.a, last)
}

// A lock on each channel alone would not protect this shared binding.
func TestReplacePricingConfigPostgresExclusiveGroupRace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := NewChannelRepository(integrationDB)
	gid := importTestGroup(t, "anthropic")
	left, right := importTestChannel(t, r), importTestChannel(t, r)
	c := importTestConfig()
	c.GroupIDs = []int64{gid}
	type result struct {
		id  int64
		err error
	}
	done := make(chan result, 2)
	start := make(chan struct{})
	for _, id := range []int64{left.ID, right.ID} {
		go func() { <-start; _, _, _, err := r.ReplacePricingConfig(ctx, id, c); done <- result{id, err} }()
	}
	close(start)
	winner, loser := <-done, <-done
	if winner.err != nil {
		winner, loser = loser, winner
	}
	require.NoError(t, winner.err)
	require.ErrorIs(t, loser.err, service.ErrGroupAlreadyInChannel)
	require.Equal(t, "group_ids[0]", infraerrors.FromError(loser.err).Metadata["path"])
	owner, err := r.GetChannelIDByGroupID(ctx, gid)
	require.NoError(t, err)
	require.Equal(t, winner.id, owner)
	unchanged, err := r.GetByID(ctx, loser.id)
	require.NoError(t, err)
	if loser.id == left.ID {
		require.Equal(t, left, unchanged)
	} else {
		require.Equal(t, right, unchanged)
	}
}

func TestVideoDurationPricingPostgres(t *testing.T) {
	ctx := context.Background()
	r := NewChannelRepository(integrationDB)
	accountID := importTestAccount(t, "custom")
	ch := importTestChannel(t, r)
	cards := func(end int) []service.ChannelModelPricing {
		one, ten, price := 1, 10, 0.0
		return []service.ChannelModelPricing{{Platform: "custom", Models: []string{"clip"}, BillingMode: service.BillingModeVideoPerRequest,
			Intervals: []service.PricingInterval{
				{TierLabel: "720p", StartSeconds: &one, EndSeconds: &end, PerRequestPrice: &price},
				{TierLabel: "720p", StartSeconds: &ten, EndSeconds: &ten, PerRequestPrice: &price},
				{TierLabel: "1080p", PerRequestPrice: &price},
			},
		}}
	}
	assertStored := func(channel *service.Channel, regularEnd, statsEnd int) {
		t.Helper()
		require.Len(t, channel.ModelPricing, 1)
		require.Len(t, channel.AccountStatsPricingRules, 1)
		require.Len(t, channel.AccountStatsPricingRules[0].Pricing, 1)
		for _, want := range []struct {
			card service.ChannelModelPricing
			end  int
		}{{channel.ModelPricing[0], regularEnd}, {channel.AccountStatsPricingRules[0].Pricing[0], statsEnd}} {
			tiers := want.card.Intervals
			require.Len(t, tiers, 3)
			require.Equal(t, new(1), tiers[0].StartSeconds)
			require.Equal(t, &want.end, tiers[0].EndSeconds)
			require.Equal(t, new(10), tiers[1].StartSeconds)
			require.Equal(t, new(10), tiers[1].EndSeconds)
			require.Nil(t, tiers[2].StartSeconds)
			require.Nil(t, tiers[2].EndSeconds)
		}
	}
	// Ordinary admin write path (individual INSERTs) and read-back from both tables.
	ch.ModelPricing = cards(3)
	ch.AccountStatsPricingRules = []service.AccountStatsPricingRule{{AccountIDs: []int64{accountID}, Pricing: cards(5)}}
	require.NoError(t, r.Update(ctx, ch))
	stored, err := r.GetByID(ctx, ch.ID)
	require.NoError(t, err)
	assertStored(stored, 3, 5)

	// Config import uses separate, set-based INSERTs. A duration-only edit must persist.
	config := importTestConfig()
	config.ModelPricing = cards(4)
	config.AccountStatsPricingRules = []service.AccountStatsPricingRule{{AccountIDs: []int64{accountID}, Pricing: cards(6)}}
	before, after, changed, err := r.ReplacePricingConfig(ctx, ch.ID, config)
	require.NoError(t, err)
	require.True(t, changed)
	assertStored(before, 3, 5)
	assertStored(after, 4, 6)
	for _, card := range []service.ChannelModelPricing{config.ModelPricing[0], config.AccountStatsPricingRules[0].Pricing[0]} {
		card.Intervals[0], card.Intervals[1] = card.Intervals[1], card.Intervals[0]
	}
	_, repeated, changed, err := r.ReplacePricingConfig(ctx, ch.ID, config)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, after, repeated) // No new row IDs or timestamps on semantic no-op.

	for _, target := range []struct {
		table string
		id    int64
	}{
		{"channel_pricing_intervals", after.ModelPricing[0].Intervals[0].ID},
		{"channel_account_stats_pricing_intervals", after.AccountStatsPricingRules[0].Pricing[0].Intervals[0].ID},
	} {
		for _, bounds := range [][2]any{{nil, 5}, {1, nil}, {0, 2}, {5, 4}} {
			_, err := integrationDB.ExecContext(ctx, "UPDATE "+target.table+" SET start_seconds=$1, end_seconds=$2 WHERE id=$3", bounds[0], bounds[1], target.id)
			var pgErr *pq.Error
			require.ErrorAs(t, err, &pgErr)
			require.Equal(t, pq.ErrorCode("23514"), pgErr.Code)
		}
	}
}
