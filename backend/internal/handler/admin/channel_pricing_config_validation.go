package admin

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (s *pricingSource) validate(f *channelPricingConfig, in *service.UpdateChannelInput, billing *service.BillingService) error {
	if err := s.require("$", "version", "billing_model_source", "restrict_models", "apply_pricing_to_account_stats", "features_config", "group_ids", "model_mapping", "model_pricing", "account_stats_pricing_rules"); err != nil {
		return err
	}
	if f.Version != 1 {
		return s.invalid("version", "only pricing config version 1 is supported")
	}
	switch f.BillingModelSource {
	case service.BillingModelSourceRequested, service.BillingModelSourceUpstream, service.BillingModelSourceChannelMapped:
	default:
		return s.invalid("billing_model_source", "unsupported billing model source")
	}
	if path, msg, key := pricingFeatureIssue(f.FeaturesConfig); msg != "" {
		if key {
			return s.invalidKey(path, msg)
		}
		return s.invalid(path, msg)
	}
	if err := s.ids("group_ids", f.GroupIDs); err != nil {
		return err
	}
	for _, platform := range slices.Sorted(maps.Keys(f.ModelMapping)) {
		p := pricingField("model_mapping", platform)
		if !pricingPlatform(platform) {
			return s.invalidKey(p, "unknown channel platform")
		}
		patterns := make([]pricingPattern, 0, len(f.ModelMapping[platform]))
		for _, src := range slices.Sorted(maps.Keys(f.ModelMapping[platform])) {
			k := pricingField(p, src)
			if !validPricingPattern(src) {
				return s.invalidKey(k, "invalid source model pattern")
			}
			if !validPricingPattern(f.ModelMapping[platform][src]) {
				return s.invalid(k, "invalid target model")
			}
			patterns = append(patterns, newPricingPattern(k, src, false))
		}
		if err := s.patterns(p, patterns, true); err != nil {
			return err
		}
	}
	if err := s.cards("model_pricing", *in.ModelPricing, false, billing); err != nil {
		return err
	}
	if len(*in.AccountStatsPricingRules) > 256 {
		return s.invalid("account_stats_pricing_rules", "too many rules (maximum 256)")
	}
	for i, r := range *in.AccountStatsPricingRules {
		p := pricingIndex("account_stats_pricing_rules", i)
		if utf8.RuneCountInString(r.Name) > 100 {
			return s.invalid(p+".name", "rule name exceeds 100 characters")
		}
		if err := s.ids(p+".group_ids", r.GroupIDs); err != nil {
			return err
		}
		if err := s.ids(p+".account_ids", r.AccountIDs); err != nil {
			return err
		}
		if len(r.GroupIDs)+len(r.AccountIDs) == 0 {
			return s.invalid(p, "rule must select at least one group or account")
		}
		if len(r.Pricing) == 0 {
			return s.invalid(p+".pricing", "rule must include at least one pricing entry")
		}
		if err := s.cards(p+".pricing", r.Pricing, true, billing); err != nil {
			return err
		}
	}
	return nil
}

func (s *pricingSource) ids(path string, ids []int64) error {
	if len(ids) > 4096 {
		return s.invalid(path, "too many references (maximum 4096)")
	}
	seen := make(map[int64]bool, len(ids))
	for i, id := range ids {
		if id <= 0 || seen[id] {
			return s.invalid(pricingIndex(path, i), "IDs must be positive and unique within this list")
		}
		seen[id] = true
	}
	return nil
}

// This is the persisted platform vocabulary, not the list of enabled UI tabs.
func pricingPlatform(p string) bool {
	switch p {
	case service.PlatformAnthropic, service.PlatformOpenAI, service.PlatformGemini, service.PlatformAntigravity, service.PlatformGrok, service.PlatformCustom, service.PlatformComposite:
		return true
	}
	return false
}

// No free-form strings, credentials or arbitrary nested objects in a v1 feature
// export. Accept both the persisted global and per-platform forms where used.
func pricingFeatureIssue(features map[string]any) (path, message string, memberName bool) {
	for _, key := range slices.Sorted(maps.Keys(features)) {
		p := pricingField("features_config", key)
		switch key {
		case "bedrock_cc_compat", "codex_image_generation_bridge":
			if _, ok := features[key].(bool); ok {
				continue
			}
		case "web_search_emulation", "pricing_currency":
		default:
			return p, "unknown feature", true
		}
		platforms, ok := features[key].(map[string]any)
		if !ok {
			return p, "expected a per-platform object", false
		}
		for _, platform := range slices.Sorted(maps.Keys(platforms)) {
			q := pricingField(p, platform)
			if !pricingPlatform(platform) {
				return q, "unknown channel platform", true
			}
			if key != "pricing_currency" {
				if _, ok := platforms[platform].(bool); !ok {
					return q, "expected a boolean switch", false
				}
				continue
			}
			currency, ok := platforms[platform].(map[string]any)
			if !ok {
				return q, "expected a currency object", false
			}
			for _, flag := range slices.Sorted(maps.Keys(currency)) {
				if flag != "official_cny" && flag != "discounted_cny" {
					return pricingField(q, flag), "unknown currency field", true
				}
			}
			for _, flag := range []string{"official_cny", "discounted_cny"} {
				if _, ok := currency[flag].(bool); !ok {
					return pricingField(q, flag), "expected a boolean currency flag", false
				}
			}
		}
	}
	return "", "", false
}

func validPricingPattern(model string) bool {
	return model != "" && utf8.RuneCountInString(model) <= 255 && strings.TrimSpace(model) == model && strings.IndexFunc(model, unicode.IsControl) < 0 && !strings.Contains(strings.TrimSuffix(model, "*"), "*")
}

type pricingPattern struct {
	path, prefix string
	wildcard     bool
}

func newPricingPattern(path, name string, card bool) pricingPattern {
	name = strings.ToLower(name)
	if card && strings.HasPrefix(name, "claude-") {
		name = strings.ReplaceAll(name, ".", "-")
	} // billing cache aliases
	prefix, wild := strings.CutSuffix(name, "*")
	return pricingPattern{path, prefix, wild}
}
func (s *pricingSource) patterns(path string, patterns []pricingPattern, keys bool) error {
	// The service also checks conflicts inside the transaction. Bound its pairwise
	// work, while pinpointing collisions here in O(n log n) in original file coordinates.
	if len(patterns) > 2048 {
		return s.invalid(path, "too many model patterns per platform (maximum 2048)")
	}
	slices.SortStableFunc(patterns, func(a, b pricingPattern) int { return cmp.Compare(a.prefix, b.prefix) })
	for i := 1; i < len(patterns); i++ {
		a, b := patterns[i-1], patterns[i]
		if a.prefix == b.prefix || a.wildcard && strings.HasPrefix(b.prefix, a.prefix) {
			if s.offset(a.path) > s.offset(b.path) {
				a, b = b, a
			}
			msg := "model pattern conflicts with " + a.path
			if keys {
				return s.invalidKey(b.path, msg)
			}
			return s.invalid(b.path, msg)
		}
	}
	return nil
}

func (s *pricingSource) cards(path string, cards []service.ChannelModelPricing, stats bool, billing *service.BillingService) error {
	byPlatform := map[string][]pricingPattern{}
	for i, card := range cards {
		p := pricingIndex(path, i)
		if err := s.require(p, "platform", "models", "billing_mode"); err != nil {
			return err
		}
		if !pricingPlatform(card.Platform) && (!stats || card.Platform != "") {
			return s.invalid(p+".platform", "unknown channel platform")
		}
		// pricingRequestToService applies a legacy empty-mode default; v1 requires an explicit mode.
		pos := s.locations[p+".billing_mode"]
		if card.BillingMode == "" || !card.BillingMode.IsValid() || string(s.raw[pos.start:pos.end]) == `""` {
			return s.invalid(p+".billing_mode", "unsupported billing mode")
		}
		if n := len(card.Models); n < 1 || n > 100 {
			return s.invalid(p+".models", "expected 1 to 100 model patterns")
		}
		for j, m := range card.Models {
			q := pricingIndex(p+".models", j)
			if !validPricingPattern(m) {
				return s.invalid(q, "expected a nonempty model name or trailing-wildcard pattern")
			}
			byPlatform[card.Platform] = append(byPlatform[card.Platform], newPricingPattern(q, m, true))
			if billing != nil && card.BillingMode == service.BillingModeToken && !strings.HasSuffix(m, "*") && !service.ChannelPricingHasTokenPrice(card) {
				if _, err := billing.GetModelPricing(m); err != nil {
					return s.invalid(q, "model has neither configured nor official token prices")
				}
			}
		}
		for _, key := range cardPriceFields {
			// NUMERIC(20,scale); stats uses a separate table. Windows are JSONB.
			scale := 12
			if key == "per_request_price" || stats && key != "image_input_price" {
				scale = 10
			} else if key == "image_output_price" {
				scale = 8
			}
			if err := s.price(p+"."+key, scale); err != nil {
				return err
			}
		}
		if err := s.windows(p, card); err != nil {
			return err
		}
		if err := s.intervals(p, card); err != nil {
			return err
		}
		if card.BillingMode.IsRequestBased() && card.PerRequestPrice == nil && len(card.Intervals) == 0 {
			return s.invalid(p+".per_request_price", "request/media pricing requires a default price or priced tiers")
		}
	}
	for _, platform := range slices.Sorted(maps.Keys(byPlatform)) {
		if err := s.patterns(path, byPlatform[platform], false); err != nil {
			return err
		}
	}
	return nil
}

var cardPriceFields = []string{"input_price", "output_price", "cache_write_price", "cache_read_price", "image_input_price", "image_output_price", "per_request_price"}
var intervalPriceFields = []string{"input_price", "output_price", "cache_write_price", "cache_read_price", "per_request_price"}

// Reject values that PostgreSQL would overflow or silently round at the column
// scale. Work on the original decimal text, not a binary float multiplied by 10^n.
func (s *pricingSource) price(p string, scale int) error {
	pos, ok := s.locations[p]
	if !ok {
		return nil
	}
	raw := string(s.raw[pos.start:pos.end])
	if raw == "null" {
		return nil
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil || val < 0 {
		return s.invalid(p, "price must be finite and nonnegative")
	}
	significand, expText, hasExp := strings.Cut(strings.ToLower(raw), "e")
	significand = strings.TrimPrefix(significand, "-")
	if strings.Trim(significand, "0.") == "" {
		return nil
	}
	if val == 0 {
		return s.invalid(p, "nonzero price is too small to represent")
	}
	if scale == 0 {
		if val > 1000 {
			return s.invalid(p, "window price must be at most 1000")
		}
		return nil
	}
	fraction := 0
	if dot := strings.IndexByte(significand, '.'); dot >= 0 {
		fraction = len(significand) - dot - 1
	}
	fraction -= len(significand) - len(strings.TrimRight(significand, "0"))
	var exponent int64
	if hasExp {
		exponent, err = strconv.ParseInt(expText, 10, 32)
	}
	if err != nil || int64(fraction)-exponent > int64(scale) || val >= math.Pow10(20-scale) {
		return s.invalid(p, fmt.Sprintf("price does not fit database NUMERIC(20,%d)", scale))
	}
	return nil
}

func (s *pricingSource) windows(p string, card service.ChannelModelPricing) error {
	wpath := p + ".time_windows"
	if card.BillingMode != service.BillingModeTokenPeak {
		if len(card.TimeWindows) != 0 {
			return s.invalid(wpath, "time windows require token_peak billing")
		}
		return nil
	}
	if len(card.Intervals) > 0 {
		return s.invalid(p+".intervals", "token_peak cannot include context tiers")
	}
	if card.InputPrice == nil {
		return s.invalid(p+".input_price", "fallback token price required")
	}
	if card.OutputPrice == nil {
		return s.invalid(p+".output_price", "fallback token price required")
	}
	var occupied [1440]bool
	for i, w := range card.TimeWindows {
		path := pricingIndex(wpath, i)
		if err := s.require(path, "start", "end"); err != nil {
			return err
		}
		a, err := time.Parse("15:04", w.Start)
		if err != nil || len(w.Start) != 5 {
			return s.invalid(path+".start", "expected HH:MM")
		}
		b, err := time.Parse("15:04", w.End)
		if err != nil || len(w.End) != 5 || w.Start == w.End {
			return s.invalid(path+".end", "expected a distinct HH:MM endpoint")
		}
		for _, key := range cardPriceFields[:6] {
			if err := s.price(path+"."+key, 0); err != nil {
				return err
			}
		}
		if w.InputPrice == nil && w.OutputPrice == nil && w.CacheReadPrice == nil && w.CacheWritePrice == nil && w.ImageInputPrice == nil && w.ImageOutputPrice == nil {
			return s.invalid(path, "time window requires at least one price")
		}
		for m := 60*a.Hour() + a.Minute(); m != 60*b.Hour()+b.Minute(); m = (m + 1) % len(occupied) {
			if occupied[m] {
				return s.invalid(path+".start", "time window overlaps another window")
			}
			occupied[m] = true
		}
	}
	return nil
}

func (s *pricingSource) intervals(p string, card service.ChannelModelPricing) error {
	ivpath := p + ".intervals"
	tiers := map[string]bool{}
	order := make([]int, len(card.Intervals))
	for i, iv := range card.Intervals {
		path := pricingIndex(ivpath, i)
		order[i] = i
		if err := s.require(path, "min_tokens"); err != nil {
			return err
		}
		if iv.MinTokens < 0 || iv.MinTokens > math.MaxInt32 {
			return s.invalid(path+".min_tokens", "expected a nonnegative 32-bit token bound")
		}
		if iv.MaxTokens != nil && (*iv.MaxTokens <= iv.MinTokens || *iv.MaxTokens > math.MaxInt32) {
			return s.invalid(path+".max_tokens", "expected null or a 32-bit upper bound greater than min_tokens")
		}
		if iv.SortOrder < 0 || iv.SortOrder > math.MaxInt32 {
			return s.invalid(path+".sort_order", "expected a nonnegative 32-bit sort order")
		}
		if utf8.RuneCountInString(iv.TierLabel) > 50 {
			return s.invalid(path+".tier_label", "tier label exceeds 50 characters")
		}
		for _, key := range intervalPriceFields {
			if err := s.price(path+"."+key, 12); err != nil {
				return err
			}
		}
		if iv.InputPrice == nil && iv.OutputPrice == nil && iv.CacheWritePrice == nil && iv.CacheReadPrice == nil && iv.PerRequestPrice == nil {
			return s.invalid(path, "interval requires at least one price")
		}
		if card.BillingMode.IsRequestBased() {
			label := strings.ToLower(strings.TrimSpace(iv.TierLabel))
			if label == "" || tiers[label] {
				return s.invalid(path+".tier_label", "expected a unique nonempty tier label")
			}
			tiers[label] = true
			if iv.PerRequestPrice == nil {
				return s.invalid(path+".per_request_price", "request/media tiers require a price")
			}
			if card.BillingMode == service.BillingModeVideoPerRequest {
				if err := service.ValidateIntervals([]service.PricingInterval{iv}, card.BillingMode); err != nil {
					return s.invalid(path+".tier_label", err.Error())
				}
			}
		}
	}
	if card.BillingMode.IsRequestBased() {
		return nil
	} // media tiers match by label, not token boundaries
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(card.Intervals[a].MinTokens, card.Intervals[b].MinTokens) })
	for j := 1; j < len(order); j++ {
		prev, curr := order[j-1], order[j]
		upper := card.Intervals[prev].MaxTokens
		if upper == nil {
			return s.invalid(pricingIndex(ivpath, prev)+".max_tokens", "unbounded interval must be last")
		}
		if *upper > card.Intervals[curr].MinTokens {
			return s.invalid(pricingIndex(ivpath, curr)+".min_tokens", "token intervals overlap")
		}
	}
	return nil
}
