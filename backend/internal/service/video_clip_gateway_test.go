//go:build unit

package service

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"testing"
)

type videoClipLedger struct {
	mediaOutcomeRepository
	restored MediaBillingReservation
	commands map[string]UsageBillingCommand
	attempts int
}

func (r *videoClipLedger) FindMediaTask(_ context.Context, task string, user, key int64) (*MediaBillingReservation, error) {
	if task != "task-1" || user != r.restored.Quote.Command.UserID || key != r.restored.Quote.Command.APIKeyID {
		return nil, nil
	}
	return &r.restored, nil
}
func (r *videoClipLedger) SettleMedia(_ context.Context, id string, cmd *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	r.attempts++
	if old, ok := r.commands[id]; ok {
		if old.RequestFingerprint != cmd.RequestFingerprint || old.BalanceCost != cmd.BalanceCost {
			return nil, ErrUsageBillingRequestConflict
		}
		return &UsageBillingApplyResult{}, nil
	}
	r.commands[id] = *cmd
	return &UsageBillingApplyResult{Applied: true}, nil
}

func TestVideoClipQuoteSurvivesRestartAndRepeatedCompletion(t *testing.T) {
	ctx := context.Background()
	const model = "public-model"
	lo, hi, price, fall := 18, 24, 2.5, 0.125
	card := ChannelModelPricing{Models: []string{model}, BillingMode: BillingModeVideoPerRequest, PerRequestPrice: &fall, Intervals: []PricingInterval{{TierLabel: "720p", StartSeconds: &lo, EndSeconds: &hi, PerRequestPrice: &price}}}
	group := &Group{ID: 3, Platform: PlatformGrok, RateMultiplier: 1, VideoRateIndependent: true, VideoRateMultiplier: 2, VideoPrice720P: &fall, ModelPricing: []ChannelModelPricing{card}}
	logs := &openAIRecordUsageLogRepoStub{}
	s := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	s.resolver = NewModelPricingResolver(nil, s.billingService)
	ledger := &videoClipLedger{commands: map[string]UsageBillingCommand{}}
	s.usageBillingRepo = ledger
	s.billingCacheService = nil
	acct := &Account{ID: 301, Platform: PlatformGrok, Credentials: map[string]any{"model_mapping": map[string]any{model: "wan-3.0-720p"}}}
	units, err := VideoGenerationBillingResult(ctx, acct, GrokMediaEndpointVideosGenerations, []byte(`{"model":"public-model","duration":24}`), "application/json")
	require.NoError(t, err)
	require.Equal(t, "wan-3.0-720p", units.UpstreamModel)
	require.Equal(t, "720p", units.VideoResolution)
	require.Equal(t, 24, units.VideoDurationSeconds)
	require.Equal(t, 1, units.VideoCount)
	in := &OpenAIRecordUsageInput{Result: units, APIKey: &APIKey{ID: 101, GroupID: &group.ID, Group: group}, User: &User{ID: 201}, Account: acct}
	r, err := s.PrechargeMedia(ctx, in)
	require.NoError(t, err)
	require.Same(t, r, ledger.reserved)
	require.True(t, r.VideoClipQuoteLocked)
	require.Empty(t, r.VideoPrices)
	require.Equal(t, 2.5, r.Quote.Usage.TotalCost)
	require.Equal(t, 5.0, r.Quote.Command.BalanceCost)
	require.Equal(t, string(BillingModeVideoPerRequest), *r.Quote.Usage.BillingMode)
	encoded, err := json.Marshal(r)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(encoded, &ledger.restored))
	group.ModelPricing = nil
	for _, body := range []string{`{"status":"queued"}`, `{"status":"completed","duration":6,"resolution":"4k"}`, `{"status":"completed","seconds":60}`} {
		handled, err := s.ReconcileMediaTask(ctx, "task-1", 201, 101, []byte(body))
		require.NoError(t, err)
		require.True(t, handled)
	}
	require.Equal(t, 2, ledger.attempts)
	require.Len(t, ledger.commands, 1)
	require.Equal(t, 5.0, ledger.commands[r.ID].BalanceCost)
	require.Equal(t, 1, ledger.staged.Usage.VideoCount)
	require.Equal(t, 24, *ledger.staged.Usage.VideoDurationSeconds)
	require.Equal(t, "720p", *ledger.staged.Usage.VideoResolution)
	require.Zero(t, ledger.refunds)
}

func TestVideoClipGapCannotFallBackOrRecordZero(t *testing.T) {
	const model = "paid-video"
	lo, hi := 4, 6
	price, cheap := 3.0, 0.01
	group := &Group{ID: 4, Platform: PlatformCustom, VideoPrice720P: &cheap, ModelPricing: []ChannelModelPricing{{Models: []string{model}, BillingMode: BillingModeVideoPerRequest, PerRequestPrice: &cheap, Intervals: []PricingInterval{{TierLabel: "720p", StartSeconds: &lo, EndSeconds: &hi, PerRequestPrice: &price}}}, {Models: []string{"cheap-alias"}, BillingMode: BillingModeVideoPerRequest, PerRequestPrice: &cheap}}}
	logs := &openAIRecordUsageLogRepoStub{}
	s := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	s.resolver = NewModelPricingResolver(nil, s.billingService)
	repo := &mediaOutcomeRepository{}
	s.usageBillingRepo = repo
	s.billingCacheService = nil
	in := &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{Model: model, UpstreamModel: "cheap-alias", VideoCount: 2, VideoResolution: "720p", VideoDurationSeconds: 7}, APIKey: &APIKey{ID: 1, GroupID: &group.ID, Group: group}, User: &User{ID: 2}, Account: &Account{ID: 3, Platform: PlatformCustom}}
	ctx := context.Background()
	for _, mode := range []string{config.RunModeStandard, config.RunModeSimple} {
		s.cfg.RunMode = mode
		reserved, err := s.PrechargeMedia(ctx, in)
		require.ErrorIs(t, err, ErrVideoClipTierUnavailable)
		require.Nil(t, reserved)
		require.Nil(t, repo.reserved)
		require.ErrorIs(t, s.RecordUsage(ctx, in), ErrVideoClipTierUnavailable)
		require.Nil(t, logs.lastLog)
	}
	in.Result.VideoDurationSeconds = 6
	cost, err := s.calculateOpenAIRecordUsageCost(ctx, in.Result, in.APIKey, []string{model, "cheap-alias"}, 1, 1, 1, 1, UsageTokens{}, "", false, in.Account)
	require.NoError(t, err)
	require.Equal(t, 6.0, cost.TotalCost, "two clips, not twelve seconds")
}

func TestVideoClipAdmissionPreservesUnknownAndProviderDefaultDuration(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, protocol, body string
		endpoint             GrokMediaEndpoint
		seconds              int
	}{
		{"transparent unspecified", "", `{"model":"relay","resolution":"720p"}`, GrokMediaEndpointVideosGenerations, 0},
		{"sora emits four", "sora", `{"model":"sora-2","size":"1280x720"}`, GrokMediaEndpointVideosGenerations, 4},
		{"8yes emits eight", "8yes", `{"model":"videos-mini-720p","resolution":"480p"}`, GrokMediaEndpointVideosGenerations, 8},
		{"ark auto", "", `{"model":"ark","content":[{"type":"text","text":"x"}],"resolution":"720p","duration":-1}`, SeedanceEndpointCreate, 0},
		{"ark explicit", "", `{"model":"ark","content":[{"type":"text","text":"x"}],"resolution":"720p","duration":24}`, SeedanceEndpointCreate, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := customVideoTestAccount()
			a.Credentials["media_protocol"] = tc.protocol
			result, err := VideoGenerationBillingResult(ctx, a, tc.endpoint, []byte(tc.body), "application/json")
			require.NoError(t, err)
			require.Equal(t, tc.seconds, result.VideoDurationSeconds)
			require.Equal(t, 1, result.VideoCount)
			require.Equal(t, "720p", result.VideoResolution)
		})
	}
}
