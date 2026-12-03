package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// ReplacePricingConfig is a full replacement, not a patch. Snapshots belong to the
// same committed transaction. No caller-supplied channel metadata is written.
func (s *ChannelService) ReplacePricingConfig(ctx context.Context, id int64, input *UpdateChannelInput) (before, after *Channel, err error) {
	config, err := pricingReplacement(input)
	if err != nil {
		return nil, nil, err
	}
	before, after, changed, err := s.repo.ReplacePricingConfig(ctx, id, config)
	if err != nil {
		return nil, nil, err
	}
	if changed {
		s.invalidateCache()
		// A disconnected HTTP client must not suppress invalidation after commit.
		cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), channelCacheDBTimeout)
		defer cancel()
		s.invalidateAuthCacheForGroups(cacheCtx, before.GroupIDs, after.GroupIDs)
	}
	return before, after, nil
}

// These are the channel feature keys owned by a portable pricing configuration.
// Other (possibly newer) features must survive an import.
func PricingConfigFeatureKeys() []string {
	return []string{"pricing_currency", featureKeyWebSearchEmulation, featureKeyCodexImageGenerationBridge, featureKeyBedrockCCCompat}
}

func pricingConfigError(path, message string) error {
	return infraerrors.BadRequest("INVALID_PRICING_CONFIG", message).WithMetadata(map[string]string{"path": path})
}

func pricingReplacement(in *UpdateChannelInput) (*Channel, error) {
	if in == nil {
		return nil, pricingConfigError("$", "pricing configuration is required")
	}
	for _, field := range []struct {
		name    string
		missing bool
	}{
		{"group_ids", in.GroupIDs == nil}, {"model_pricing", in.ModelPricing == nil}, {"model_mapping", in.ModelMapping == nil},
		{"account_stats_pricing_rules", in.AccountStatsPricingRules == nil}, {"features_config", in.FeaturesConfig == nil},
		{"restrict_models", in.RestrictModels == nil}, {"apply_pricing_to_account_stats", in.ApplyPricingToAccountStats == nil},
	} {
		if field.missing {
			return nil, pricingConfigError(field.name, "field is required for replacement")
		}
	}
	switch in.BillingModelSource {
	case BillingModelSourceRequested, BillingModelSourceUpstream, BillingModelSourceChannelMapped:
	default:
		return nil, pricingConfigError("billing_model_source", "invalid billing model source")
	}
	for k := range in.FeaturesConfig {
		if !slices.Contains(PricingConfigFeatureKeys(), k) {
			return nil, pricingConfigError("features_config", "unrecognized pricing feature")
		}
	}
	if err := validateChannelPricingCurrency(in.FeaturesConfig); err != nil {
		return nil, pricingConfigError("features_config.pricing_currency", err.Error())
	}
	if err := validateNoConflictingMappings(in.ModelMapping); err != nil {
		return nil, infraerrors.FromError(err).WithMetadata(map[string]string{"path": "model_mapping"})
	}
	if err := validateConfigIDs("group_ids", *in.GroupIDs); err != nil {
		return nil, err
	}
	if err := validateConfigPrices("model_pricing", *in.ModelPricing); err != nil {
		return nil, err
	}
	bound := make(map[int64]bool, len(*in.GroupIDs))
	for _, id := range *in.GroupIDs {
		bound[id] = true
	}
	for i, r := range *in.AccountStatsPricingRules {
		path := fmt.Sprintf("account_stats_pricing_rules[%d]", i)
		if len(r.GroupIDs)+len(r.AccountIDs) == 0 {
			return nil, pricingConfigError(path, "rule must select at least one group or account")
		}
		if err := validateConfigIDs(path+".group_ids", r.GroupIDs); err != nil {
			return nil, err
		}
		if err := validateConfigIDs(path+".account_ids", r.AccountIDs); err != nil {
			return nil, err
		}
		for j, id := range r.GroupIDs {
			if !bound[id] {
				return nil, pricingConfigError(fmt.Sprintf("%s.group_ids[%d]", path, j), fmt.Sprintf("group %d is not selected in group_ids", id))
			}
		}
		if len(r.Pricing) == 0 {
			return nil, pricingConfigError(path+".pricing", "rule must have at least one pricing entry")
		}
		if err := validateConfigPrices(path+".pricing", r.Pricing); err != nil {
			return nil, err
		}
	}
	return &Channel{
		BillingModelSource:         in.BillingModelSource,
		RestrictModels:             *in.RestrictModels,
		ApplyPricingToAccountStats: *in.ApplyPricingToAccountStats,
		GroupIDs:                   *in.GroupIDs,
		ModelMapping:               in.ModelMapping,
		ModelPricing:               *in.ModelPricing,
		FeaturesConfig:             in.FeaturesConfig,
		AccountStatsPricingRules:   *in.AccountStatsPricingRules,
	}, nil
}

func validateConfigIDs(path string, ids []int64) error {
	seen := make(map[int64]bool, len(ids))
	for i, id := range ids {
		if id <= 0 || seen[id] {
			return pricingConfigError(fmt.Sprintf("%s[%d]", path, i), "ID must be positive and unique within its list")
		}
		seen[id] = true
	}
	return nil
}

// ComparePricingConfigIntervals orders tiers independently of generated row IDs. Duration
// distinguishes otherwise identical resolution/sort-order keys; valid bounds are positive.
func ComparePricingConfigIntervals(a, b PricingInterval) int {
	bound := func(v *int) int {
		if v == nil {
			return 0
		}
		return *v
	}
	return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.MinTokens, b.MinTokens),
		strings.Compare(strings.ToLower(a.TierLabel), strings.ToLower(b.TierLabel)),
		cmp.Compare(bound(a.StartSeconds), bound(b.StartSeconds)), cmp.Compare(bound(a.EndSeconds), bound(b.EndSeconds)))
}

func validateConfigPrices(path string, cards []ChannelModelPricing) error {
	if err := validateNoConflictingModels(cards); err != nil {
		return infraerrors.FromError(err).WithMetadata(map[string]string{"path": path})
	}
	for i, c := range cards {
		entry := fmt.Sprintf("%s[%d]", path, i)
		if !c.BillingMode.IsValid() {
			return pricingConfigError(entry+".billing_mode", "invalid billing mode")
		}
		if len(c.Models) == 0 {
			return pricingConfigError(entry+".models", "pricing entry must select at least one model")
		}
		for j, m := range c.Models {
			if strings.TrimSpace(m) == "" {
				return pricingConfigError(fmt.Sprintf("%s.models[%d]", entry, j), "model must not be blank")
			}
		}
		if err := ValidateIntervals(c.Intervals, c.BillingMode); err != nil {
			return infraerrors.BadRequest("INVALID_PRICING_INTERVALS", err.Error()).WithMetadata(map[string]string{"path": PricingIntervalErrorPath(entry+".intervals", err)})
		}
		if err := validatePricingBillingMode(cards[i : i+1]); err != nil {
			return infraerrors.FromError(err).WithMetadata(map[string]string{"path": entry})
		}
	}
	return nil
}

// ValidatePricingConfigReferences checks a replacement against the locked, non-deleted
// rows read by the repository. A rule is an OR of its groups/accounts. The channel
// may have groups without cards, and cards without any bound group (dormant profiles).
func ValidatePricingConfigReferences(config *Channel, groups, accounts map[int64]string, occupied []int64) error {
	conflicts := make(map[int64]bool, len(occupied))
	for _, id := range occupied {
		conflicts[id] = true
	}
	for i, id := range config.GroupIDs {
		path := fmt.Sprintf("group_ids[%d]", i)
		if _, ok := groups[id]; !ok {
			return pricingConfigError(path, fmt.Sprintf("group %d does not exist", id))
		}
		if conflicts[id] {
			return ErrGroupAlreadyInChannel.WithMetadata(map[string]string{"path": path})
		}
	}
	for i, r := range config.AccountStatsPricingRules {
		profiles := make(map[string]bool, len(r.Pricing))
		for _, card := range r.Pricing {
			profiles[normalizeAccountStatsPricingPlatform(card.Platform)] = true
		}
		for _, scope := range []struct {
			name, kind string
			ids        []int64
			platforms  map[int64]string
		}{
			{"group_ids", "group", r.GroupIDs, groups}, {"account_ids", "account", r.AccountIDs, accounts},
		} {
			for j, id := range scope.ids {
				p, ok := scope.platforms[id]
				path := fmt.Sprintf("account_stats_pricing_rules[%d].%s[%d]", i, scope.name, j)
				if !ok {
					return pricingConfigError(path, fmt.Sprintf("%s %d does not exist", scope.kind, id))
				}
				// Historical stats cards with an empty platform match any platform; composite
				// and custom are aliases for matching only, not for rewriting persisted keys.
				if !profiles[""] && !profiles[normalizeAccountStatsPricingPlatform(p)] {
					return pricingConfigError(path, fmt.Sprintf("%s %d platform %q does not match this rule's pricing", scope.kind, id, p))
				}
			}
		}
	}
	return nil
}
