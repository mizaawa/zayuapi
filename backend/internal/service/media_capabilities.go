package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// Public projection of admission policy, not prices synthesized for display.
// nil lists mean unrestricted; a non-nil empty intersection admits nothing.
type MediaCapabilities struct {
	MaxImages     *int                `json:"max_images,omitempty"`
	MaxAudios     *int                `json:"max_audios,omitempty"`
	MaxVideos     *int                `json:"max_videos,omitempty"`
	MinSeconds    *int                `json:"min_seconds,omitempty"`
	MaxSeconds    *int                `json:"max_seconds,omitempty"`
	Ratios        []string            `json:"ratios"`
	Resolutions   []string            `json:"resolutions"`
	DurationTiers []MediaDurationTier `json:"duration_tiers,omitempty"`
}
type MediaDurationTier struct {
	Resolution string `json:"resolution"`
	Start      *int   `json:"start,omitempty"`
	End        *int   `json:"end,omitempty"`
}

func mediaCapabilities(card *ChannelModelPricing) *MediaCapabilities {
	if card == nil || (!card.BillingMode.IsVideo() && card.BillingMode != BillingModeImage) {
		return nil
	}
	c := &MediaCapabilities{}
	if m := card.MediaLimits; m != nil {
		c.MaxImages, c.MaxAudios, c.MaxVideos = m.MaxImages, m.MaxAudios, m.MaxVideos
		c.MinSeconds, c.MaxSeconds = m.MinSeconds, m.MaxSeconds
		if len(m.Ratios) > 0 {
			c.Ratios = slices.Clone(m.Ratios)
		}
	}
	for _, iv := range card.Intervals {
		r := strings.TrimSpace(iv.TierLabel)
		if r == "" {
			continue
		}
		if card.BillingMode.IsVideo() {
			if n, ok := normalizeVideoBillingResolution(r); ok {
				r = n
			}
		} else if n, ok := ClassifyImageBillingTier(r); ok {
			r = n
		}
		if !containsFold(c.Resolutions, r) {
			c.Resolutions = append(c.Resolutions, r)
		}
		if card.BillingMode == BillingModeVideoPerRequest {
			c.DurationTiers = append(c.DurationTiers, MediaDurationTier{r, iv.StartSeconds, iv.EndSeconds})
		}
	}
	return c
}
func containsFold(list []string, val string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, val) })
}
func tighterLimit(a, b *int) *int {
	if a == nil || b != nil && *b < *a {
		return b
	}
	return a
}
func higherMinimum(a, b *int) *int {
	if a == nil || b != nil && *b > *a {
		return b
	}
	return a
}
func intersectMediaOptions(a, b []string, key func(string) string) []string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	out := []string{}
	for _, s := range a {
		if slices.ContainsFunc(b, func(t string) bool { return key(t) == key(s) }) {
			out = append(out, s)
		}
	}
	return out
}

// Intersect configured per-clip ranges, treating a resolution-only tier (or no tiers)
// as unrestricted in duration. Remove resolutions with no purchasable duration.
func intersectDurationTiers(c, other *MediaCapabilities) {
	if len(other.DurationTiers) == 0 && len(c.DurationTiers) == 0 {
		return
	}
	ranges := func(tiers []MediaDurationTier, r string) []MediaDurationTier {
		if len(tiers) == 0 {
			return []MediaDurationTier{{Resolution: r}}
		}
		var rows []MediaDurationTier
		for _, t := range tiers {
			if strings.EqualFold(t.Resolution, r) {
				rows = append(rows, t)
			}
		}
		return rows
	}
	allowed := make([]string, 0, len(c.Resolutions))
	var tiers []MediaDurationTier
	for _, r := range c.Resolutions {
		n := len(tiers)
		for _, a := range ranges(c.DurationTiers, r) {
			for _, b := range ranges(other.DurationTiers, r) {
				start := higherMinimum(c.MinSeconds, higherMinimum(a.Start, b.Start))
				end := tighterLimit(c.MaxSeconds, tighterLimit(a.End, b.End))
				if start != nil && end != nil && *start > *end {
					continue
				}
				tiers = append(tiers, MediaDurationTier{Resolution: r, Start: start, End: end})
			}
		}
		if len(tiers) > n {
			allowed = append(allowed, r)
		}
	}
	c.Resolutions, c.DurationTiers = allowed, tiers
}

// Group prices may override the amount but cannot bypass channel admission limits.
func effectiveMediaCapabilities(card, channel *ChannelModelPricing) *MediaCapabilities {
	c := mediaCapabilities(card)
	other := mediaCapabilities(channel)
	if c == nil {
		return other
	}
	if other == nil {
		return c
	}
	if card.BillingMode.IsVideo() != channel.BillingMode.IsVideo() {
		return c
	}
	c.MaxImages = tighterLimit(c.MaxImages, other.MaxImages)
	c.MaxAudios = tighterLimit(c.MaxAudios, other.MaxAudios)
	c.MaxVideos = tighterLimit(c.MaxVideos, other.MaxVideos)
	c.MinSeconds = higherMinimum(c.MinSeconds, other.MinSeconds)
	c.MaxSeconds = tighterLimit(c.MaxSeconds, other.MaxSeconds)
	c.Ratios = intersectMediaOptions(c.Ratios, other.Ratios, domain.RatioKey)
	c.Resolutions = intersectMediaOptions(c.Resolutions, other.Resolutions, strings.ToLower)
	intersectDurationTiers(c, other)
	return c
}
func (s *GatewayService) WorkbenchMediaCapabilities(ctx context.Context, g *Group, model string) *MediaCapabilities {
	if g == nil {
		return nil
	}
	var channels *ChannelService
	if s != nil {
		channels = s.channelService
	}
	price := channels.workbenchPrice(ctx, g, model)
	if price.ambiguous {
		return nil
	}
	return effectiveMediaCapabilities(price.group, price.channel)
}
func (s *OpenAIGatewayService) admissionCapabilities(ctx context.Context, key *APIKey, card *videoAdmissionCard) *MediaCapabilities {
	if card == nil || card.pricing == nil {
		return nil
	}
	p := card.pricing
	var ch *ChannelModelPricing
	if p.Source == PricingSourceGroup && s.resolver != nil && s.resolver.channelService != nil && key != nil && key.Group != nil {
		_, ch, _ = s.resolver.customCards(ctx, PricingInput{Model: card.model, GroupID: &key.Group.ID, Group: key.Group})
	}
	return effectiveMediaCapabilities(p.channelPricing, ch)
}

// Validate against the actual input, not the fallback size used to estimate cost.
// Responses (including WS turns) and dedicated image endpoints share this check.
func (s *OpenAIGatewayService) validateImageResolution(ctx context.Context, key *APIKey, models []string, size string) error {
	key = s.apiKeyWithFreshGroupMediaPricing(ctx, key)
	card := s.resolveVideoPricing(ctx, key, models, nil)
	if card.pricing != nil && card.pricing.ambiguousModelID {
		return &MediaRequestValidationError{Err: ambiguousModelIDError(card.model)}
	}
	caps := s.admissionCapabilities(ctx, key, card)
	if caps == nil || caps.Resolutions == nil {
		return nil
	}
	tier, known := ClassifyImageBillingTier(size)
	if !known {
		tier = size
	}
	return caps.validateResolution(card.model, tier)
}

func (c *MediaCapabilities) validateResolution(model, res string) error {
	if c != nil && c.Resolutions != nil && !containsFold(c.Resolutions, res) {
		return &MediaRequestValidationError{Err: fmt.Errorf("model %q does not allow resolution %q; allowed: %s", model, res, strings.Join(c.Resolutions, ", "))}
	}
	return nil
}
func (c *MediaCapabilities) validateVideo(model string, r *OpenAIForwardResult) error {
	if c == nil {
		return nil
	}
	if err := c.validateResolution(model, r.VideoResolution); err != nil {
		return err
	}
	for _, p := range []struct {
		name  string
		count int
		limit *int
	}{
		{"reference images", r.VideoReferenceImages, c.MaxImages},
		{"reference audios", r.VideoReferenceAudios, c.MaxAudios},
		{"reference videos", r.VideoReferenceVideos, c.MaxVideos},
	} {
		if p.limit != nil && p.count > *p.limit {
			return &MediaRequestValidationError{Err: fmt.Errorf("model %q accepts at most %d %s (received %d)", model, *p.limit, p.name, p.count)}
		}
	}
	if c.MinSeconds != nil && r.VideoDurationSeconds < *c.MinSeconds {
		return &MediaRequestValidationError{Err: fmt.Errorf("model %q requires a duration of at least %d seconds", model, *c.MinSeconds)}
	}
	if c.MaxSeconds != nil && (r.VideoDurationSeconds <= 0 || r.VideoDurationSeconds > *c.MaxSeconds) {
		return &MediaRequestValidationError{Err: fmt.Errorf("model %q requires a known positive duration of at most %d seconds", model, *c.MaxSeconds)}
	}
	if len(c.DurationTiers) > 0 && !slices.ContainsFunc(c.DurationTiers, func(t MediaDurationTier) bool {
		return strings.EqualFold(t.Resolution, r.VideoResolution) && (t.Start == nil || r.VideoDurationSeconds >= *t.Start) && (t.End == nil || r.VideoDurationSeconds <= *t.End)
	}) {
		return &MediaRequestValidationError{Err: fmt.Errorf("%w: model %q, resolution %q, duration %ds", ErrVideoClipTierUnavailable, model, r.VideoResolution, r.VideoDurationSeconds)}
	}
	if c.Ratios != nil && !slices.ContainsFunc(c.Ratios, func(s string) bool { return domain.RatioKey(s) == domain.RatioKey(r.VideoRatio) }) {
		return &MediaRequestValidationError{Err: fmt.Errorf("model %q does not allow aspect ratio %q; allowed: %s", model, r.VideoRatio, strings.Join(c.Ratios, ", "))}
	}
	return nil
}
