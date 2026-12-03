//go:build unit

package service_test

import (
	"context"
	"errors"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type replacementRepo struct {
	service.ChannelRepository
	replacePricingConfigFn func(context.Context, int64, *service.Channel) (*service.Channel, *service.Channel, bool, error)
	listAllFn              func(context.Context) ([]service.Channel, error)
}

func (r *replacementRepo) ReplacePricingConfig(ctx context.Context, id int64, c *service.Channel) (*service.Channel, *service.Channel, bool, error) {
	return r.replacePricingConfigFn(ctx, id, c)
}
func (r *replacementRepo) ListAll(ctx context.Context) ([]service.Channel, error) {
	return r.listAllFn(ctx)
}

type replacementAuth struct {
	service.APIKeyAuthCacheInvalidator
	invalidatedGroupIDs []int64
}

func (a *replacementAuth) InvalidateAuthCacheByGroupIDs(_ context.Context, ids []int64) {
	a.invalidatedGroupIDs = append(a.invalidatedGroupIDs, ids...)
}

func replacementTestInput() *service.UpdateChannelInput {
	enable := true
	return &service.UpdateChannelInput{BillingModelSource: service.BillingModelSourceChannelMapped, RestrictModels: &enable, ApplyPricingToAccountStats: &enable,
		GroupIDs: &[]int64{2, 3}, ModelPricing: &[]service.ChannelModelPricing{}, ModelMapping: map[string]map[string]string{}, FeaturesConfig: map[string]any{},
		AccountStatsPricingRules: &[]service.AccountStatsPricingRule{{GroupIDs: []int64{2}, AccountIDs: []int64{5}, Pricing: []service.ChannelModelPricing{{Platform: service.PlatformCustom, Models: []string{"m"}}}}}}
}

func TestReplacePricingConfigValidationPaths(t *testing.T) {
	for _, tc := range []struct {
		name, path, reason string
		edit               func(*service.UpdateChannelInput)
	}{
		{"omitted collection", "model_pricing", "INVALID_PRICING_CONFIG", func(in *service.UpdateChannelInput) { in.ModelPricing = nil }},
		{"duplicate binding", "group_ids[1]", "INVALID_PRICING_CONFIG", func(in *service.UpdateChannelInput) { *in.GroupIDs = []int64{2, 2} }},
		{"rule outside binding", "account_stats_pricing_rules[0].group_ids[0]", "INVALID_PRICING_CONFIG", func(in *service.UpdateChannelInput) { (*in.AccountStatsPricingRules)[0].GroupIDs = []int64{77} }},
		{"bad account id", "account_stats_pricing_rules[0].account_ids[0]", "INVALID_PRICING_CONFIG", func(in *service.UpdateChannelInput) { (*in.AccountStatsPricingRules)[0].AccountIDs = []int64{0} }},
		{"bad currency", "features_config.pricing_currency", "INVALID_PRICING_CONFIG", func(in *service.UpdateChannelInput) { in.FeaturesConfig["pricing_currency"] = true }},
		{"patterns", "model_pricing", "MODEL_PATTERN_CONFLICT", func(in *service.UpdateChannelInput) {
			*in.ModelPricing = []service.ChannelModelPricing{{Platform: service.PlatformAntigravity, Models: []string{"foo*", "Foo"}}}
		}},
		{"mapped patterns", "model_mapping", "MAPPING_PATTERN_CONFLICT", func(in *service.UpdateChannelInput) {
			in.ModelMapping[service.PlatformComposite] = map[string]string{"a*": "b", "abc": "c"}
		}},
		{"schedule", "model_pricing[0]", "INVALID_TOKEN_TIME_WINDOW", func(in *service.UpdateChannelInput) {
			*in.ModelPricing = []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{"m"}, BillingMode: service.BillingModeTokenPeak}}
		}},
		{"nested domain validation", "account_stats_pricing_rules[0].pricing[0]", "BILLING_MODE_MISSING_PRICE", func(in *service.UpdateChannelInput) {
			(*in.AccountStatsPricingRules)[0].Pricing[0].BillingMode = service.BillingModeVideoPerRequest
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := replacementTestInput()
			tc.edit(in)
			b, a, err := service.NewChannelService(&replacementRepo{}, nil, nil, nil).ReplacePricingConfig(context.Background(), 11, in)
			require.Nil(t, b)
			require.Nil(t, a)
			require.Error(t, err)
			e := infraerrors.FromError(err)
			require.Equal(t, tc.path, e.Metadata["path"])
			require.Equal(t, tc.reason, e.Reason)
		})
	}
}

func TestReplacePricingConfigInvalidatesOnlyAfterCommit(t *testing.T) {
	old := &service.Channel{ID: 11, GroupIDs: []int64{1, 2}}
	current := &service.Channel{ID: 11, GroupIDs: []int64{2, 3}}
	for _, tc := range []struct {
		name    string
		changed bool
		err     error
	}{{"written", true, nil}, {"no-op", false, nil}, {"commit failed", false, errors.New("commit")}} {
		t.Run(tc.name, func(t *testing.T) {
			reloads := 0
			repo := &replacementRepo{listAllFn: func(context.Context) ([]service.Channel, error) { reloads++; return nil, nil },
				replacePricingConfigFn: func(_ context.Context, id int64, c *service.Channel) (*service.Channel, *service.Channel, bool, error) {
					require.Equal(t, int64(11), id)
					require.Empty(t, c.Name)
					return old, current, tc.changed, tc.err
				}}
			auth := &replacementAuth{}
			svc := service.NewChannelService(repo, nil, auth, nil)
			in := replacementTestInput()
			in.Name = "not imported"
			b, a, err := svc.ReplacePricingConfig(context.Background(), 11, in)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.Nil(t, b)
				require.Nil(t, a)
			} else {
				require.NoError(t, err)
				require.Same(t, old, b)
				require.Same(t, current, a)
			}
			if tc.changed {
				require.Equal(t, 1, reloads)
				require.Equal(t, []int64{1, 2, 3}, auth.invalidatedGroupIDs)
			} else {
				require.Zero(t, reloads)
				require.Empty(t, auth.invalidatedGroupIDs)
			}
		})
	}
}
