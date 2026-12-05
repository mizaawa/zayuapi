package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// PlazaOfficialPricing is the unmodified channel price card, in persisted USD units.
// The historical name is retained for API compatibility; no catalog fallback is used.
type PlazaOfficialPricing = ChannelModelPricing

// PlazaModel keeps the selected channel's original price and effective billing base separate.
type PlazaModel struct {
	MediaCapabilities *MediaCapabilities
	Name              string
	Platform          string
	Pricing           *ChannelModelPricing
	OfficialPricing   *PlazaOfficialPricing
	// ReferencePricing 是全局定价里的参考价,仅在渠道未配置原价时填充;
	// 广场原价列直接展示它,不再提示「未配置」。
	ReferencePricing *PlazaOfficialPricing
	PricingSource    string // channel, group, reference or unavailable (effective billing base)
	PricingCurrency  ChannelPricingCurrency
}

// PlazaGroup 模型广场中以分组为顶层的条目。
//
// 与 AvailableGroupRef 相比多了 Description 与 Models；Models 来自分组自定义定价及
// 关联渠道的支持模型（普通分组按分组平台隔离；持久化为 Composite 的 Custom 分组仅
// 展示 Custom 平台定价）。
type PlazaGroup struct {
	ImageWorkbenchEnabled   bool
	VideoWorkbenchEnabled   bool
	ID                      int64
	Name                    string
	Description             string
	Platform                string
	SubscriptionType        string
	RateMultiplier          float64
	FastRateEnabled         bool
	FastRateMultiplier      float64
	UltraFastRateMultiplier float64
	ForcedFastMode          string
	PeakRateEnabled         bool
	PeakStart               string
	PeakEnd                 string
	PeakRateMultiplier      float64
	IsExclusive             bool
	// SortOrder 是管理员在分组管理里拖拽设定的展示顺序，广场按它排列分组。
	SortOrder int
	// 图片按次实付倍率：ImageRateIndependent 为 true 时，图片计费模型的实付
	// = 档位价 × ImageRateMultiplier，不乘分组/用户专属倍率（与计费口径一致）。
	ImageRateIndependent bool
	ImageRateMultiplier  float64
	VideoRateIndependent bool
	VideoRateMultiplier  float64
	// ModelsListConfig 仅供 handler 按 API Key 的 /v1/models 配置裁剪广场模型，
	// 不会暴露到模型广场响应中。
	ModelsListConfig GroupModelsListConfig
	Models           []PlazaModel
}

// ListPlazaGroups 返回模型广场数据：每个活跃分组附带其可用模型与定价。
//
// 聚合口径与 ListAvailable 一致（Active 渠道、SupportedModels ∪ 全局定价回落、
// 平台隔离），仅把顶层从渠道换成分组：
//   - 渠道按 lower(name) 排序后遍历，保证同名模型去重结果确定；
//   - 同分组同平台同名模型优先有渠道原价的条目，原价/实付基价/币种一同选择；
//   - 分组模型定价优先于渠道定价，分组中单独定价的具体模型无需绑定渠道即可展示；
//   - 图片计费模型的档位价按实收口径合成（分组图片价 > 渠道档位价 > 渠道默认按次价，
//     见 plazaImageDisplayPricing）；
//   - 原价优先取渠道配置；渠道未配置时给出全局参考价 ReferencePricing（同样为 nil 表示
//     连参考价都没有），实付基价的全局回落通过 PricingSource 标明；
//   - 只返回 Models 非空的分组；分组按管理员设定的分组排序（SortOrder 升序，
//     同序按 ID），组内模型按名称排序。
//
// 可见性过滤（专属分组）不在此层做，由 handler 按登录态裁剪。
func (s *ChannelService) ListPlazaGroups(ctx context.Context) ([]PlazaGroup, error) {
	channels, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	groups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active groups: %w", err)
	}

	sort.SliceStable(channels, func(i, j int) bool {
		left, right := strings.ToLower(channels[i].Name), strings.ToLower(channels[j].Name)
		if left != right {
			return left < right
		}
		return channels[i].ID < channels[j].ID
	})

	byGroup := make(map[int64]*PlazaGroup, len(groups))
	groupEnt := make(map[int64]*Group, len(groups))
	order := make([]int64, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		byGroup[g.ID] = &PlazaGroup{
			ID: g.ID, ImageWorkbenchEnabled: g.ImageWorkbenchEnabled, VideoWorkbenchEnabled: g.VideoWorkbenchEnabled,
			Name:                    g.Name,
			Description:             g.Description,
			Platform:                g.Platform,
			SubscriptionType:        g.SubscriptionType,
			RateMultiplier:          g.RateMultiplier,
			FastRateEnabled:         g.FastRateEnabled,
			FastRateMultiplier:      g.FastRateMultiplier,
			UltraFastRateMultiplier: g.UltraFastRateMultiplier,
			ForcedFastMode:          g.ForcedFastMode,
			PeakRateEnabled:         g.PeakRateEnabled,
			PeakStart:               g.PeakStart,
			PeakEnd:                 g.PeakEnd,
			PeakRateMultiplier:      g.PeakRateMultiplier,
			IsExclusive:             g.IsExclusive,
			SortOrder:               g.SortOrder,
			ImageRateIndependent:    g.ImageRateIndependent,
			ImageRateMultiplier:     g.ImageRateMultiplier,
			VideoRateIndependent:    g.VideoRateIndependent,
			VideoRateMultiplier:     g.VideoRateMultiplier,
			ModelsListConfig:        g.ModelsListConfig,
		}
		groupEnt[g.ID] = g
		order = append(order, g.ID)
	}

	type modelKey struct {
		platform string
		name     string
	}
	// modelIdx[groupID][platform+originalModelName] = index into byGroup[groupID].Models
	modelIdx := make(map[int64]map[modelKey]int, len(groups))
	groupModels := make(map[int64][]SupportedModel, len(groups))
	for _, gid := range order {
		g := groupEnt[gid]
		platform := matchingPlatforms(g.Platform)[0]
		for _, pricing := range g.ModelPricing {
			if pricing.Platform != "" && !isPlatformPricingMatch(g.Platform, pricing.Platform) {
				continue
			}
			for _, name := range pricing.Models {
				name = strings.TrimSpace(name)
				if name == "" || strings.HasSuffix(name, wildcardSuffix) {
					continue
				}
				groupModels[gid] = append(groupModels[gid], SupportedModel{Name: name, Platform: platform})
			}
		}
	}
	for i := range channels {
		ch := &channels[i]
		if ch.Status != StatusActive {
			continue
		}
		ch.normalizeBillingModelSource()
		supported := ch.SupportedModels()

		for _, gid := range ch.GroupIDs {
			pg, ok := byGroup[gid]
			if !ok {
				continue
			}
			idx := modelIdx[gid]
			if idx == nil {
				idx = make(map[modelKey]int, len(supported))
				modelIdx[gid] = idx
			}
			g := groupEnt[gid]
			candidates := plazaModelCandidates(supported, groupModels[gid])
			lookup := newEmptyChannelCache()
			expandPricingToCache(lookup, ch, gid, pg.Platform)
			if ch.BillingModelSource != BillingModelSourceRequested {
				expandMappingToCache(lookup, ch, gid, pg.Platform)
			}
			for _, m := range candidates {
				if pg.Platform == PlatformComposite {
					if m.Platform != PlatformCustom {
						continue
					}
				} else if m.Platform != pg.Platform {
					continue
				}
				billingModel := m.Name
				// Upstream model names are unknown until a request is routed. Keep
				// the existing mapped-model estimate for upstream billing sources.
				if mapped := lookupMappingAcrossPlatforms(lookup, gid, pg.Platform, m.Name); mapped != "" && !strings.HasSuffix(mapped, wildcardSuffix) {
					billingModel = mapped
				}
				var pricing, original *ChannelModelPricing
				override, matched, ambiguous := selectModelCards(groupPriceMatches(g, billingModel), lookup.priceMatches(gid, pg.Platform, billingModel))
				if ambiguous {
					continue
				}
				if matched != nil {
					clone := matched.Clone()
					pricing = &clone
					if plazaHasConfiguredPrice(pricing) {
						if clone.BillingMode == "" {
							clone.BillingMode = BillingModeToken
						}
						original = pricing
					}
				}
				// 渠道没配价时用全局参考价填原价列;分组覆盖时参考价仍按全局数据取。
				// 传入 channels 定价只为继承管理员已选的计费模式,不读取其中价格。
				var reference *ChannelModelPricing
				if original == nil {
					reference = s.plazaReferencePricing(billingModel, pricing)
				}
				source := "channel"
				if override != nil {
					pricing, source = cloneModelCard(override), "group"
				} else if original == nil && reference != nil {
					pricing, source = reference, "reference"
				}
				if pricing != nil && ((pricing.BillingMode == BillingModeImage && (g.ImagePrice1K != nil || g.ImagePrice2K != nil || g.ImagePrice4K != nil)) ||
					(pricing.BillingMode == BillingModeVideo && (g.VideoPrice480P != nil || g.VideoPrice720P != nil || g.VideoPrice1080P != nil))) {
					source = "group"
				}
				caps := effectiveMediaCapabilities(pricing, original)
				pricing = plazaVideoDisplayPricing(plazaImageDisplayPricing(pricing, g), g)
				if !plazaHasConfiguredPrice(pricing) {
					source = "unavailable"
				}
				candidate := PlazaModel{
					Name: m.Name, Platform: m.Platform, Pricing: pricing, MediaCapabilities: caps,
					OfficialPricing: original, ReferencePricing: reference, PricingSource: source,
					PricingCurrency: ch.PricingCurrency(m.Platform),
				}
				key := modelKey{platform: m.Platform, name: m.Name}
				if at, seen := idx[key]; seen {
					existing := pg.Models[at]
					// Never splice an original price or currency from another channel
					// into the already selected effective price card.
					if (existing.OfficialPricing == nil && original != nil) ||
						(existing.OfficialPricing == nil && original == nil && !plazaHasConfiguredPrice(existing.Pricing) && plazaHasConfiguredPrice(pricing)) {
						pg.Models[at] = candidate
					}
					continue
				}
				idx[key] = len(pg.Models)
				pg.Models = append(pg.Models, candidate)
			}
		}
	}

	out := make([]PlazaGroup, 0, len(order))
	for _, gid := range order {
		pg := byGroup[gid]
		g := groupEnt[gid]
		idx := modelIdx[gid]
		unbound := groupModels[gid]
		if idx != nil {
			unbound = nil
		} else {
			idx = make(map[modelKey]int)
		}
		for _, m := range unbound {
			key := modelKey{platform: m.Platform, name: m.Name}
			if _, seen := idx[key]; seen {
				continue
			}
			idx[key] = len(pg.Models)
			raw := g.GetModelPricing(m.Name)
			pricing := plazaVideoDisplayPricing(plazaImageDisplayPricing(raw, g), g)
			source := "group"
			if !plazaHasConfiguredPrice(pricing) {
				source = "unavailable"
			}
			pg.Models = append(pg.Models, PlazaModel{
				Name: m.Name, MediaCapabilities: mediaCapabilities(raw),
				Platform:         m.Platform,
				Pricing:          pricing,
				ReferencePricing: s.plazaReferencePricing(m.Name, pricing),
				PricingSource:    source,
			})
		}
		if len(pg.Models) == 0 {
			continue
		}
		sort.SliceStable(pg.Models, func(i, j int) bool {
			if pg.Models[i].Name != pg.Models[j].Name {
				return pg.Models[i].Name < pg.Models[j].Name
			}
			return pg.Models[i].Platform < pg.Models[j].Platform
		})
		out = append(out, *pg)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// A differently capitalized group override of a legacy single channel card does not
// invent a second model. If either scope explicitly names variants, preserve them all.
func plazaModelCandidates(channel, group []SupportedModel) []SupportedModel {
	if len(group) == 0 {
		return channel
	}
	type key struct{ platform, folded string }
	families := func(models []SupportedModel) map[key]modelSpellings {
		out := make(map[key]modelSpellings, len(models))
		for _, m := range models {
			k := key{m.Platform, strings.ToLower(m.Name)}
			out[k] = out[k].with(m.Name)
		}
		return out
	}
	cf, gf := families(channel), families(group)
	out := append([]SupportedModel(nil), channel...)
	for _, m := range group {
		k := key{m.Platform, strings.ToLower(m.Name)}
		if c := cf[k]; c.first != "" && !c.split && !gf[k].split {
			continue
		}
		out = append(out, m)
	}
	return out
}

// plazaImageDisplayPricing 为图片计费模型合成展示定价，使档位价与实收口径一致：
// 每档（1K/2K/4K）单价 = 分组图片价 > 渠道同档位价 > 渠道默认按次价，无价的档不展示。
// 分组未配任何图片价、或定价非图片模式时原样返回。返回克隆，不修改入参
// （渠道定价指针指向缓存共享数据）。
func plazaImageDisplayPricing(p *ChannelModelPricing, g *Group) *ChannelModelPricing {
	if p == nil || g == nil || p.BillingMode != BillingModeImage {
		return p
	}
	if g.ImagePrice1K == nil && g.ImagePrice2K == nil && g.ImagePrice4K == nil {
		return p
	}
	channelTierPrice := func(label string) *float64 {
		for i := range p.Intervals {
			if p.Intervals[i].TierLabel == label && p.Intervals[i].PerRequestPrice != nil {
				return p.Intervals[i].PerRequestPrice
			}
		}
		return p.PerRequestPrice
	}
	tiers := []struct {
		label      string
		groupPrice *float64
	}{
		{"1K", g.ImagePrice1K},
		{"2K", g.ImagePrice2K},
		{"4K", g.ImagePrice4K},
	}
	clone := *p
	clone.Intervals = make([]PricingInterval, 0, len(tiers))
	for i, t := range tiers {
		price := t.groupPrice
		if price == nil {
			price = channelTierPrice(t.label)
		}
		if price == nil {
			continue
		}
		v := *price
		clone.Intervals = append(clone.Intervals, PricingInterval{
			TierLabel:       t.label,
			PerRequestPrice: &v,
			SortOrder:       i,
		})
	}
	return &clone
}

// Video group prices override matching channel resolution tiers. Both are USD
// per second; never mix these with legacy per-request or per-image prices.
func plazaVideoDisplayPricing(p *ChannelModelPricing, g *Group) *ChannelModelPricing {
	if p == nil || g == nil || p.BillingMode != BillingModeVideo {
		return p
	}
	if g.VideoPrice480P == nil && g.VideoPrice720P == nil && g.VideoPrice1080P == nil {
		return p
	}
	clone := p.Clone()
	for _, tier := range []struct {
		label string
		price *float64
	}{
		{VideoBillingResolution480P, g.VideoPrice480P},
		{VideoBillingResolution720P, g.VideoPrice720P},
		{VideoBillingResolution1080P, g.VideoPrice1080P},
	} {
		found := false
		for i := range clone.Intervals {
			if !strings.EqualFold(clone.Intervals[i].TierLabel, tier.label) {
				continue
			}
			found = true
			price := tier.price
			if price == nil && clone.Intervals[i].PerRequestPrice == nil {
				price = p.PerRequestPrice
			}
			if price != nil {
				value := *price
				clone.Intervals[i].PerRequestPrice = &value
			}
			break
		}
		if found {
			continue
		}
		price := tier.price
		if price == nil {
			price = p.PerRequestPrice
		}
		if price != nil {
			value := *price
			clone.Intervals = append(clone.Intervals, PricingInterval{
				TierLabel: tier.label, PerRequestPrice: &value,
			})
		}
	}
	return &clone
}

// Explicit zeroes are prices. Image token inputs count as configuration too.
func plazaHasConfiguredPrice(p *ChannelModelPricing) bool {
	return p != nil && (p.ImageInputPrice != nil || !pricingNeedsFallback(p))
}

// plazaReferencePricing 从全局定价合成展示用参考价，供渠道未配置原价时填满原价列。
// existing 只用来继承渠道已选的计费模式；没有任何参考价时返回 nil。
func (s *ChannelService) plazaReferencePricing(name string, existing *ChannelModelPricing) *ChannelModelPricing {
	if s.pricingService == nil {
		return nil
	}
	lp := s.pricingService.GetModelPricing(name)
	if lp == nil {
		return nil
	}
	reference := synthesizePricingFromLiteLLM(lp, existing)
	if !plazaHasConfiguredPrice(reference) {
		return nil
	}
	if reference.BillingMode == "" {
		reference.BillingMode = BillingModeToken
	}
	return reference
}
