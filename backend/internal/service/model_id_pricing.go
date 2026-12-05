package service

import (
	"errors"
	"fmt"
	"strings"
)

var errAmbiguousModelID = errors.New("model ID matches multiple case variants; use the exact spelling listed in the model plaza")

func ambiguousModelIDError(model string) error {
	return fmt.Errorf("%q: %w", model, errAmbiguousModelID)
}

// PricingModelID preserves the case of a concrete ID. Keep the historical
// Claude dot/hyphen alias for price lookup only; never rewrite an upstream ID.
func PricingModelID(model string) string {
	model = strings.TrimSpace(model)
	if len(model) >= len("claude-") && strings.EqualFold(model[:len("claude-")], "claude-") {
		return strings.ReplaceAll(model, ".", "-")
	}
	return model
}

// A folded key is a compatibility alias, not an identity. An empty family has
// no concrete spelling; a split family must never pick an arbitrary price.
type modelSpellings struct {
	first string
	split bool
}

func (s modelSpellings) with(name string) modelSpellings {
	if s.first == "" {
		s.first = name
	} else if name != "" && s.first != name {
		s.split = true
	}
	return s
}

type modelPriceMatches struct {
	spellings               modelSpellings
	ambiguousMapping        bool
	exact, folded, wildcard *ChannelModelPricing
}

func (m modelPriceMatches) card(family modelSpellings) *ChannelModelPricing {
	if m.exact != nil {
		return m.exact
	}
	if !family.split && m.folded != nil {
		return m.folded
	}
	return m.wildcard
}

// Consider both scopes before applying group precedence. For example a single
// group override for Sora must not override sora when the channel has both cards.
func selectModelCards(group, channel modelPriceMatches) (override, original *ChannelModelPricing, ambiguous bool) {
	// Legacy group overrides often use a different case from their only channel card.
	// Split identity only when an administrator actually declared separate variants in one scope.
	family := modelSpellings{split: group.spellings.split || channel.spellings.split}
	return group.card(family), channel.card(family), (family.split || channel.ambiguousMapping) && group.exact == nil && channel.exact == nil
}

func scanModelPrices(entries []ChannelModelPricing, model string, accepts func(string) bool) modelPriceMatches {
	id := PricingModelID(model)
	foldedID := strings.ToLower(id)
	var m modelPriceMatches
	for i := range entries {
		p := &entries[i]
		if !accepts(p.Platform) {
			continue
		}
		for _, raw := range p.Models {
			pattern := PricingModelID(raw)
			if prefix, wild := splitWildcardSuffix(pattern); wild {
				if m.wildcard == nil && strings.HasPrefix(foldedID, strings.ToLower(prefix)) {
					m.wildcard = p
				}
				continue
			}
			if strings.ToLower(pattern) != foldedID {
				continue
			}
			m.spellings = m.spellings.with(pattern)
			if m.folded == nil {
				m.folded = p
			}
			if pattern == id && m.exact == nil {
				m.exact = p
			}
		}
	}
	return m
}

func groupPriceMatches(g *Group, model string) modelPriceMatches {
	if g == nil {
		return modelPriceMatches{}
	}
	return scanModelPrices(g.ModelPricing, model, func(p string) bool { return p == "" || isPlatformPricingMatch(g.Platform, p) })
}

func cloneModelCard(p *ChannelModelPricing) *ChannelModelPricing {
	if p == nil {
		return nil
	}
	cp := p.Clone()
	return &cp
}
