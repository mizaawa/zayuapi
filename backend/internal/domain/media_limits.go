package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// MediaLimits applies to one video price card. Nil means unrestricted; zero is a limit.
type MediaLimits struct {
	MaxImages  *int     `json:"max_images,omitempty"`
	MaxAudios  *int     `json:"max_audios,omitempty"`
	MaxVideos  *int     `json:"max_videos,omitempty"`
	MinSeconds *int     `json:"min_seconds,omitempty"`
	MaxSeconds *int     `json:"max_seconds,omitempty"`
	Ratios     []string `json:"ratios,omitempty"`
}

func (m *MediaLimits) Clone() *MediaLimits {
	if m == nil {
		return nil
	}
	c := *m
	c.Ratios = slices.Clone(m.Ratios)
	return &c
}

// RatioKey compares equivalent integer ratios without floating-point rounding.
func RatioKey(s string) string {
	a, b, ok := strings.Cut(s, ":")
	if !ok {
		return ""
	}
	w, err := strconv.Atoi(a)
	h, err2 := strconv.Atoi(b)
	if err != nil || err2 != nil || w < 1 || h < 1 || w > 10000 || h > 10000 || strconv.Itoa(w) != a || strconv.Itoa(h) != b {
		return ""
	}
	x, y := w, h
	for y != 0 {
		x, y = y, x%y
	}
	return fmt.Sprintf("%d:%d", w/x, h/x)
}
func (p ModelPricing) ValidateMediaLimits() error {
	m := p.MediaLimits
	if m == nil {
		return nil
	}
	if !p.BillingMode.IsVideo() {
		return fmt.Errorf("media_limits requires video pricing")
	}
	for _, field := range []struct {
		key string
		val *int
	}{{"max_images", m.MaxImages}, {"max_audios", m.MaxAudios}, {"max_videos", m.MaxVideos}, {"min_seconds", m.MinSeconds}, {"max_seconds", m.MaxSeconds}} {
		if field.val != nil && (*field.val < 0 || *field.val > 2147483647) {
			return fmt.Errorf("%s must be a non-negative whole number", field.key)
		}
	}
	if m.MinSeconds != nil && p.BillingMode != BillingModeVideo {
		return fmt.Errorf("min_seconds requires per-second pricing")
	}
	if m.MaxSeconds != nil && p.BillingMode != BillingModeVideo {
		return fmt.Errorf("max_seconds requires per-second pricing")
	}
	if m.MinSeconds != nil && m.MaxSeconds != nil && *m.MinSeconds > *m.MaxSeconds {
		return fmt.Errorf("min_seconds cannot exceed max_seconds")
	}
	seen := map[string]bool{}
	for _, r := range m.Ratios {
		k := RatioKey(r)
		if k == "" || seen[k] {
			return fmt.Errorf("invalid or duplicate aspect ratio %q", r)
		}
		seen[k] = true
	}
	return nil
}
