package admin

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type pricingConfigChanges struct {
	Added    int `json:"added"`
	Modified int `json:"modified"`
	Removed  int `json:"removed"`
}

// Compare configuration, not the child rows that a transactional replace may
// delete/reinsert. Each setting, feature flag, group membership, mapping source,
// platform/model price (including its tiers/schedule), and scoped rule is one item.
type pricingItems map[string]any

func canonicalPriceItems(cards []channelModelPricingRequest) pricingItems {
	items := pricingItems{}
	for _, card := range pricingRequestToService(cards) {
		models := card.Models
		card.Models = nil
		if len(card.Intervals) == 0 {
			card.Intervals = nil
		}
		slices.SortStableFunc(card.Intervals, service.ComparePricingConfigIntervals)
		card.TimeWindows = slices.Clone(card.TimeWindows)
		if len(card.TimeWindows) == 0 {
			card.TimeWindows = nil
		}
		// Day order is not meaningful. On validated cards all seven days and
		// an omitted (legacy daily) field describe the same rate.
		for i := range card.TimeWindows {
			w := &card.TimeWindows[i]
			w.Weekdays = slices.Clone(w.Weekdays)
			slices.Sort(w.Weekdays)
			if len(w.Weekdays) == 7 {
				w.Weekdays = nil
			}
		}
		slices.SortFunc(card.TimeWindows, func(a, b service.TokenPriceWindow) int {
			return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End), slices.Compare(a.Weekdays, b.Weekdays))
		})
		for _, model := range models {
			items[pricingField(pricingField("price", card.Platform), strings.ToLower(model))] = card
		}
	}
	return items
}

func flattenPricingConfig(f channelPricingConfig) (pricingItems, []string) {
	items := canonicalPriceItems(f.ModelPricing)
	items["billing_model_source"] = f.BillingModelSource
	items["restrict_models"] = f.RestrictModels
	items["apply_pricing_to_account_stats"] = f.ApplyPricingToAccountStats
	for _, id := range f.GroupIDs {
		items[fmt.Sprintf("group:%d", id)] = true
	}
	for platform, m := range f.ModelMapping {
		for src, dst := range m {
			items[pricingField(pricingField("mapping", platform), strings.ToLower(src))] = dst
		}
	}
	var features func(string, map[string]any)
	features = func(p string, m map[string]any) {
		for k, v := range m {
			q := pricingField(p, k)
			if nested, ok := v.(map[string]any); ok {
				features(q, nested)
			} else {
				items[q] = v
			}
		}
	}
	features("features_config", f.FeaturesConfig)
	order := make([]string, 0, len(f.AccountStatsPricingRules))
	occurrences := map[string]int{}
	for _, r := range f.AccountStatsPricingRules {
		groups, accounts := slices.Clone(r.GroupIDs), slices.Clone(r.AccountIDs)
		slices.Sort(groups)
		slices.Sort(accounts)
		// Rule names need not be unique (or even present). A scope and its occurrence
		// disambiguate rules without relying on generated IDs or absolute row positions.
		scope := fmt.Sprintf("rule:%v/%v", groups, accounts)
		k := fmt.Sprintf("%s#%d", scope, occurrences[scope])
		occurrences[scope]++
		items[k] = struct {
			Name    string
			Pricing pricingItems
		}{r.Name, canonicalPriceItems(r.Pricing)}
		order = append(order, k)
	}
	return items, order
}

func diffPricingConfigs(before, after channelPricingConfig) (d pricingConfigChanges) {
	a, ao := flattenPricingConfig(before)
	b, bo := flattenPricingConfig(after)
	// A truly reordered surviving rule changes first-match priority. Merely inserting
	// or deleting a different rule does not mark all later rules as modified.
	positions := map[string]int{}
	for _, k := range ao {
		if _, ok := b[k]; ok {
			positions[k] = len(positions)
		}
	}
	moved := map[string]bool{}
	next := 0
	for _, k := range bo {
		if i, ok := positions[k]; ok {
			moved[k] = i != next
			next++
		}
	}
	for k, v := range b {
		if old, ok := a[k]; !ok {
			d.Added++
		} else if moved[k] || !reflect.DeepEqual(v, old) {
			d.Modified++
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			d.Removed++
		}
	}
	return d
}
