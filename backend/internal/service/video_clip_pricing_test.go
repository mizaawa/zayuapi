package service

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoClipCostUsesInclusiveSecondsAndCountsClips(t *testing.T) {
	one, ten, twelve, twenty := 1, 10, 12, 20
	short, long, free, fallback := 2.5, 6.25, 0.0, 99.0
	tiers := []PricingInterval{
		{TierLabel: "720p", StartSeconds: &twelve, EndSeconds: &twenty, PerRequestPrice: &long},
		{TierLabel: "720p", StartSeconds: &one, EndSeconds: &ten, PerRequestPrice: &short},
		{TierLabel: "1080p", PerRequestPrice: &free},
		{TierLabel: "480p", StartSeconds: &ten, EndSeconds: &ten, PerRequestPrice: &short},
	}
	pricing := &ChannelModelPricing{BillingMode: BillingModeVideoPerRequest, Intervals: tiers, PerRequestPrice: &fallback}
	resolved := &ResolvedPricing{Mode: pricing.BillingMode, channelPricing: pricing, RequestTiers: tiers, DefaultPerRequestPrice: fallback}
	for _, tc := range []struct {
		label string
		sec   int
		price float64
		match bool
	}{
		{" 720P ", one, short, true}, {"720p", ten, short, true}, {"720p", 11, 0, false}, {"720p", twelve, long, true}, {"720p", twenty, long, true},
		{"480p", 9, 0, false}, {"480p", 10, short, true}, {"480p", 11, 0, false},
		{"720p", 0, 0, false}, {"720p", 21, 0, false}, {"1080p", 11, free, true}, {"4k", 1, 0, false}, {"", 1, 0, false},
	} {
		input := CostInput{Model: "clip", Resolved: resolved, Resolver: &ModelPricingResolver{}, SizeTier: tc.label, VideoDurationSeconds: tc.sec, RequestCount: 2, RateMultiplier: 1.5}
		cost, err := (&BillingService{}).CalculateCostUnified(input)
		stats := calculateStatsCostWithUnits(pricing, UsageTokens{}, accountStatsRequestUnits{videoCount: 2, videoResolution: tc.label, videoDurationSeconds: tc.sec, videoSeconds: tc.sec * 2})
		if !tc.match {
			require.ErrorIs(t, err, ErrVideoClipTierUnavailable)
			require.Nil(t, cost)
			require.Nil(t, stats)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.price*2, cost.TotalCost)
		require.Equal(t, tc.price*3, cost.ActualCost)
		require.Equal(t, string(BillingModeVideoPerRequest), cost.BillingMode)
		require.NotNil(t, stats)
		require.Equal(t, tc.price*2, *stats)
	}
}

func TestVideoClipPriceLegacyAndInvalidData(t *testing.T) {
	price, def, inf := 2.0, 9.0, math.Inf(1)
	n := 3
	for _, tc := range []struct {
		tiers   []PricingInterval
		label   string
		seconds int
		want    float64
		ok      bool
	}{
		{[]PricingInterval{{TierLabel: "720p", PerRequestPrice: &price}}, "720p", 14, price, true},
		{[]PricingInterval{{TierLabel: "720p", PerRequestPrice: &price}}, "4k", 14, def, true},
		{nil, "", 0, def, true},
		{[]PricingInterval{{TierLabel: "720p", StartSeconds: &n, EndSeconds: &n, PerRequestPrice: &price}}, "720p", 3, price, true},
		{[]PricingInterval{{TierLabel: "720p", StartSeconds: &n, PerRequestPrice: &price}}, "720p", 3, 0, false},
		{[]PricingInterval{{TierLabel: "720p", StartSeconds: &n, EndSeconds: &n, PerRequestPrice: &price}, {TierLabel: "720p", PerRequestPrice: &price}}, "720p", 3, 0, false},
		{[]PricingInterval{{TierLabel: "720p", PerRequestPrice: &inf}}, "720p", 3, 0, false},
	} {
		p, ok := videoClipUnitPrice(tc.tiers, tc.label, tc.seconds, def, true)
		require.Equal(t, tc.ok, ok)
		require.Equal(t, tc.want, p)
	}
}
