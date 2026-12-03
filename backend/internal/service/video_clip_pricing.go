package service

import (
	"fmt"
	"math"
	"strings"
)

// ErrVideoClipTierUnavailable is a final pricing decision, not a signal to try
// another model or the unrelated per-second prices. No upstream job should start.
var ErrVideoClipTierUnavailable = fmt.Errorf("video resolution or duration is not priced: %w", ErrModelPricingUnavailable)

// videoClipUnitPrice selects by the duration of ONE clip (not total seconds).
// A ranged card is an allowlist: neither missing dimensions nor a gap can use
// its legacy default. Cards without ranges retain the previous default behavior.
func videoClipUnitPrice(tiers []PricingInterval, resolution string, seconds int, defaultPrice float64, hasDefault bool) (float64, bool) {
	resolution = strings.TrimSpace(resolution)
	var matched *float64
	var hasRanges bool
	for i := range tiers {
		t := &tiers[i]
		ranged := t.StartSeconds != nil || t.EndSeconds != nil
		hasRanges = hasRanges || ranged
		if resolution == "" || !strings.EqualFold(strings.TrimSpace(t.TierLabel), resolution) {
			continue
		}
		if ranged {
			if t.StartSeconds == nil || t.EndSeconds == nil || *t.StartSeconds <= 0 || *t.StartSeconds > *t.EndSeconds {
				return 0, false
			}
			if seconds < *t.StartSeconds || seconds > *t.EndSeconds {
				continue
			}
		}
		if matched != nil || t.PerRequestPrice == nil || !validClipAmount(*t.PerRequestPrice) {
			return 0, false
		}
		matched = t.PerRequestPrice
	}
	if matched != nil {
		return *matched, true
	}
	if !hasRanges && hasDefault && validClipAmount(defaultPrice) {
		return defaultPrice, true
	}
	return 0, false
}

func validClipAmount(amount float64) bool {
	return amount >= 0 && !math.IsNaN(amount) && !math.IsInf(amount, 0)
}
