package service

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// BillingMode 计费模式
type BillingMode = domain.BillingMode

const (
	BillingModeToken           = domain.BillingModeToken
	BillingModeTokenPeak       = domain.BillingModeTokenPeak
	BillingModePerRequest      = domain.BillingModePerRequest
	BillingModeImage           = domain.BillingModeImage
	BillingModeVideo           = domain.BillingModeVideo
	BillingModeVideoPerRequest = domain.BillingModeVideoPerRequest
)

const (
	BillingModelSourceRequested     = "requested"
	BillingModelSourceUpstream      = "upstream"
	BillingModelSourceChannelMapped = "channel_mapped"
)

// Channel 渠道实体
type Channel struct {
	ID                 int64
	Name               string
	Description        string
	Status             string
	BillingModelSource string         // "requested", "upstream", or "channel_mapped"
	RestrictModels     bool           // 是否限制模型（仅允许定价列表中的模型）
	Features           string         // 渠道特性描述（JSON 数组），用于支付页面展示
	FeaturesConfig     map[string]any // 渠道功能配置（如 web search emulation）
	CreatedAt          time.Time
	UpdatedAt          time.Time

	// 关联的分组 ID 列表
	GroupIDs []int64
	// 模型定价列表（每条含 Platform 字段）
	ModelPricing []ChannelModelPricing
	// 渠道级模型映射（按平台分组：platform → {src→dst}）
	ModelMapping map[string]map[string]string

	// 账号统计定价
	ApplyPricingToAccountStats bool                      // 是否应用渠道模型定价到账号统计
	AccountStatsPricingRules   []AccountStatsPricingRule // 自定义账号统计定价规则（按 SortOrder 排序，先命中为准）
}

// AccountStatsPricingRule 账号统计定价规则
// 每条规则包含匹配条件（分组/账号）和独立的模型定价。
// 多条规则按 SortOrder 排序，先命中为准。
type AccountStatsPricingRule struct {
	ID         int64
	ChannelID  int64
	Name       string
	GroupIDs   []int64
	AccountIDs []int64
	SortOrder  int
	Pricing    []ChannelModelPricing // 规则内的模型定价（复用现有定价结构）
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ChannelModelPricing 渠道模型定价条目
type ChannelModelPricing = domain.ModelPricing
type MediaLimits = domain.MediaLimits

// PricingInterval 定价区间（token 区间 / 按次分层 / 图片分辨率分层）
type PricingInterval = domain.PricingInterval
type TokenPriceWindow = domain.TokenPriceWindow

// IsActive 判断渠道是否启用
func (c *Channel) IsActive() bool {
	return c.Status == StatusActive
}

// normalizeBillingModelSource 若 BillingModelSource 为空则回填默认值 ChannelMapped。
// 作为 *Channel 的实体方法集中管理默认值，service 层只需在 Channel 进入内存
// （缓存装填、repo 读出）时调用一次，下游读路径就无需重复兜底。
func (c *Channel) normalizeBillingModelSource() {
	if c == nil {
		return
	}
	if c.BillingModelSource == "" {
		c.BillingModelSource = BillingModelSourceChannelMapped
	}
}

// GetModelPricing 根据模型名查找渠道定价，未找到返回 nil。
// Exact ID first; a single configured spelling also serves legacy case variants.
func (c *Channel) GetModelPricing(model string) *ChannelModelPricing {
	if c == nil {
		return nil
	}
	m := scanModelPrices(c.ModelPricing, model, func(string) bool { return true })
	m.wildcard = nil
	return cloneModelCard(m.card(m.spellings))
}

// FindMatchingInterval 在区间列表中查找匹配 totalTokens 的区间。
// 区间为左开右闭 (min, max]：min 不含，max 包含。
// 第一个区间 min=0 时，0 token 不匹配任何区间（回退到默认价格）。
func FindMatchingInterval(intervals []PricingInterval, totalTokens int) *PricingInterval {
	return domain.FindMatchingPricingInterval(intervals, totalTokens)
}

// Clone 返回 Channel 的深拷贝
func (c *Channel) Clone() *Channel {
	if c == nil {
		return nil
	}
	cp := *c
	if c.GroupIDs != nil {
		cp.GroupIDs = make([]int64, len(c.GroupIDs))
		copy(cp.GroupIDs, c.GroupIDs)
	}
	if c.ModelPricing != nil {
		cp.ModelPricing = make([]ChannelModelPricing, len(c.ModelPricing))
		for i := range c.ModelPricing {
			cp.ModelPricing[i] = c.ModelPricing[i].Clone()
		}
	}
	if c.ModelMapping != nil {
		cp.ModelMapping = make(map[string]map[string]string, len(c.ModelMapping))
		for platform, mapping := range c.ModelMapping {
			inner := make(map[string]string, len(mapping))
			for k, v := range mapping {
				inner[k] = v
			}
			cp.ModelMapping[platform] = inner
		}
	}
	if c.FeaturesConfig != nil {
		cp.FeaturesConfig = deepCopyFeaturesConfig(c.FeaturesConfig)
	}
	if c.AccountStatsPricingRules != nil {
		cp.AccountStatsPricingRules = make([]AccountStatsPricingRule, len(c.AccountStatsPricingRules))
		for i, rule := range c.AccountStatsPricingRules {
			cp.AccountStatsPricingRules[i] = rule
			if rule.GroupIDs != nil {
				cp.AccountStatsPricingRules[i].GroupIDs = make([]int64, len(rule.GroupIDs))
				copy(cp.AccountStatsPricingRules[i].GroupIDs, rule.GroupIDs)
			}
			if rule.AccountIDs != nil {
				cp.AccountStatsPricingRules[i].AccountIDs = make([]int64, len(rule.AccountIDs))
				copy(cp.AccountStatsPricingRules[i].AccountIDs, rule.AccountIDs)
			}
			if rule.Pricing != nil {
				cp.AccountStatsPricingRules[i].Pricing = make([]ChannelModelPricing, len(rule.Pricing))
				for j := range rule.Pricing {
					cp.AccountStatsPricingRules[i].Pricing[j] = rule.Pricing[j].Clone()
				}
			}
		}
	}
	return &cp
}

// IsWebSearchEmulationEnabled 返回该渠道是否为指定平台启用了 web search 模拟。
func (c *Channel) IsWebSearchEmulationEnabled(platform string) bool {
	if c == nil || c.FeaturesConfig == nil {
		return false
	}
	wse, ok := c.FeaturesConfig[featureKeyWebSearchEmulation].(map[string]any)
	if !ok {
		return false
	}
	enabled, ok := wse[platform].(bool)
	return ok && enabled
}

// IsBedrockCCCompatEnabled 返回该渠道是否启用了 Bedrock CC 兼容模式。
// 一旦启用，该渠道下所有请求都会应用 CC 兼容转换，不区分账号 platform。
func (c *Channel) IsBedrockCCCompatEnabled(platform string) bool {
	if c == nil || c.FeaturesConfig == nil {
		return false
	}
	// 直接检查 bedrock_cc_compat 开关，不再检查 platform 子字段
	enabled, ok := c.FeaturesConfig[featureKeyBedrockCCCompat].(bool)
	return ok && enabled
}

// deepCopyFeaturesConfig creates a deep copy of FeaturesConfig to prevent cache pollution.
func deepCopyFeaturesConfig(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		if inner, ok := v.(map[string]any); ok {
			dst[k] = deepCopyFeaturesConfig(inner)
		} else {
			dst[k] = v
		}
	}
	return dst
}

// pricingIntervalError identifies the original (unsorted) interval and its JSON field.
type pricingIntervalError struct {
	Index  int
	Field  string
	reason string
}

func (e *pricingIntervalError) Error() string {
	return fmt.Sprintf("interval #%d: %s %s", e.Index+1, e.Field, e.reason)
}

// PricingIntervalErrorPath returns the failing interval field in a pricing configuration.
func PricingIntervalErrorPath(intervalsPath string, err error) string {
	if e, ok := err.(*pricingIntervalError); ok {
		return fmt.Sprintf("%s[%d].%s", intervalsPath, e.Index, e.Field)
	}
	return intervalsPath
}

// ValidateIntervals checks token bounds (min, max] or named request/media tiers.
// Only video_per_request accepts duration bounds [start_seconds, end_seconds].
func ValidateIntervals(intervals []PricingInterval, mode BillingMode) error {
	for i := range intervals {
		if err := validateSingleInterval(&intervals[i], i); err != nil {
			return err
		}
		if mode != BillingModeVideoPerRequest {
			if intervals[i].StartSeconds != nil {
				return &pricingIntervalError{i, "start_seconds", "requires video_per_request billing"}
			}
			if intervals[i].EndSeconds != nil {
				return &pricingIntervalError{i, "end_seconds", "requires video_per_request billing"}
			}
		}
	}
	if mode == BillingModeVideoPerRequest {
		return validateVideoPerRequestTiers(intervals)
	}
	if mode.IsRequestBased() || len(intervals) < 2 {
		return nil
	}
	// Sort indices rather than caller data; diagnostics must point into the source document.
	order := make([]int, len(intervals))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return intervals[order[i]].MinTokens < intervals[order[j]].MinTokens })
	for i := 1; i < len(order); i++ {
		prev, curr := order[i-1], order[i]
		upper := intervals[prev].MaxTokens
		if upper == nil {
			return &pricingIntervalError{prev, "max_tokens", "is unbounded; an unbounded interval must be last"}
		}
		if *upper > intervals[curr].MinTokens {
			return &pricingIntervalError{curr, "min_tokens", fmt.Sprintf("overlaps interval #%d", prev+1)}
		}
	}
	return nil
}

func validateVideoPerRequestTiers(intervals []PricingInterval) error {
	type tier struct {
		resolution        string
		index, start, end int // start == 0 denotes the legacy all-duration tier
	}
	tiers := make([]tier, 0, len(intervals))
	for i, iv := range intervals {
		resolution, ok := normalizeVideoBillingResolution(iv.TierLabel)
		if !ok || !strings.EqualFold(strings.TrimSpace(iv.TierLabel), resolution) {
			return &pricingIntervalError{i, "tier_label", "must be a resolution (480p, 720p, 768p, 1080p, 2k or 4k)"}
		}
		if iv.PerRequestPrice == nil {
			return &pricingIntervalError{i, "per_request_price", "is required for each video tier"}
		}
		t := tier{resolution: resolution, index: i}
		switch {
		case iv.StartSeconds == nil && iv.EndSeconds == nil:
			// A single all-duration tier per resolution remains valid.
		case iv.StartSeconds == nil:
			return &pricingIntervalError{i, "start_seconds", "is required with end_seconds"}
		case iv.EndSeconds == nil:
			return &pricingIntervalError{i, "end_seconds", "is required with start_seconds"}
		default:
			t.start, t.end = *iv.StartSeconds, *iv.EndSeconds
			if t.start <= 0 || t.start > math.MaxInt32 {
				return &pricingIntervalError{i, "start_seconds", "must be a positive 32-bit integer"}
			}
			if t.end <= 0 || t.end > math.MaxInt32 {
				return &pricingIntervalError{i, "end_seconds", "must be a positive 32-bit integer"}
			}
			if t.end < t.start {
				return &pricingIntervalError{i, "end_seconds", "must be >= start_seconds"}
			}
		}
		tiers = append(tiers, t)
	}
	slices.SortStableFunc(tiers, func(a, b tier) int {
		return cmp.Or(cmp.Compare(a.resolution, b.resolution), cmp.Compare(a.start, b.start))
	})
	for i := 1; i < len(tiers); i++ {
		a, b := tiers[i-1], tiers[i]
		if a.resolution != b.resolution || (a.start != 0 && a.end < b.start) {
			continue
		}
		// Report the later row in the file, not the later start time.
		row, other := max(a.index, b.index), min(a.index, b.index)
		if a.start == 0 {
			field := "tier_label"
			if intervals[row].StartSeconds != nil {
				field = "start_seconds"
			}
			return &pricingIntervalError{row, field, fmt.Sprintf("conflicts with interval #%d: an all-duration tier must be the only %s tier", other+1, a.resolution)}
		}
		return &pricingIntervalError{row, "start_seconds", fmt.Sprintf("overlaps interval #%d for %s (duration endpoints are inclusive)", other+1, a.resolution)}
	}
	return nil
}

// validateSingleInterval 校验单个区间的字段合法性
func validateSingleInterval(iv *PricingInterval, idx int) error {
	if iv.MinTokens < 0 {
		return &pricingIntervalError{idx, "min_tokens", "must be >= 0"}
	}
	if iv.MaxTokens != nil {
		if *iv.MaxTokens <= 0 {
			return &pricingIntervalError{idx, "max_tokens", "must be > 0"}
		}
		if *iv.MaxTokens <= iv.MinTokens {
			return &pricingIntervalError{idx, "max_tokens", "must be > min_tokens"}
		}
	}
	return validateIntervalPrices(iv, idx)
}

// validateIntervalPrices 校验区间内所有价格字段 >= 0
func validateIntervalPrices(iv *PricingInterval, idx int) error {
	prices := []struct {
		name string
		val  *float64
	}{
		{"input_price", iv.InputPrice},
		{"output_price", iv.OutputPrice},
		{"cache_write_price", iv.CacheWritePrice},
		{"cache_read_price", iv.CacheReadPrice},
		{"per_request_price", iv.PerRequestPrice},
	}
	for _, p := range prices {
		if p.val != nil && *p.val < 0 {
			return &pricingIntervalError{idx, p.name, "must be >= 0"}
		}
	}
	return nil
}

// ChannelUsageFields 渠道相关的使用记录字段（嵌入到各平台的 RecordUsageInput 中）
type ChannelUsageFields struct {
	ChannelID          int64  // 渠道 ID（0 = 无渠道）
	OriginalModel      string // 用户原始请求模型（渠道映射前）
	ChannelMappedModel string // 渠道映射后的模型名（无映射时等于 OriginalModel）
	BillingModelSource string // 计费模型来源："requested" / "upstream" / "channel_mapped"
	ModelMappingChain  string // 映射链描述，如 "a→b→c"
}

// SupportedModel 渠道的一个支持模型条目（无通配符、可直接展示给用户）
type SupportedModel struct {
	Name     string               // 用户侧模型名
	Platform string               // 所属平台
	Pricing  *ChannelModelPricing // 定价详情（nil 表示未配置定价）
}

// wildcardSuffix 是模型模式中的通配符后缀标记（仅支持尾部匹配）。
const wildcardSuffix = "*"

// splitWildcardSuffix 将模型模式拆分为 (prefix, isWildcard)。
//
//	"claude-opus-*"  → ("claude-opus-", true)
//	"claude-opus-4"  → ("claude-opus-4", false)
//	"*"              → ("", true)
//
// 注意：返回的 prefix 保持原始大小写，由调用方按需 ToLower。
func splitWildcardSuffix(pattern string) (prefix string, isWildcard bool) {
	if strings.HasSuffix(pattern, wildcardSuffix) {
		return strings.TrimSuffix(pattern, wildcardSuffix), true
	}
	return pattern, false
}

// GetModelPricingByPlatform 在指定平台下查找精确模型的定价，未找到返回 nil。
// 与 GetModelPricing 的区别：按 Platform 隔离，避免跨平台同名模型误匹配。
func (c *Channel) GetModelPricingByPlatform(platform, model string) *ChannelModelPricing {
	if c == nil {
		return nil
	}
	m := scanModelPrices(c.ModelPricing, model, func(p string) bool { return p == platform })
	m.wildcard = nil
	return cloneModelCard(m.card(m.spellings))
}

// SupportedModels lists concrete public mapping sources and price-card IDs.
// Patterns never invent IDs. Use the same lookup as live billing, but keep the
// displayed spelling independent of the target used to price that request.
func (c *Channel) SupportedModels() []SupportedModel {
	if c == nil {
		return nil
	}
	names := map[string]map[string]struct{}{}
	add := func(platform, model string) {
		model = strings.TrimSpace(model)
		if model == "" || strings.HasSuffix(model, wildcardSuffix) {
			return
		}
		if names[platform] == nil {
			names[platform] = map[string]struct{}{}
		}
		names[platform][model] = struct{}{}
	}
	for _, p := range c.ModelPricing {
		for _, model := range p.Models {
			add(p.Platform, model)
		}
	}
	for platform, mapping := range c.ModelMapping {
		for src := range mapping {
			add(platform, src)
		}
	}
	var result []SupportedModel
	for platform, models := range names {
		cache := newEmptyChannelCache()
		expandPricingToCache(cache, c, 0, platform)
		expandMappingToCache(cache, c, 0, platform)
		for model := range models {
			// In a legacy one-price/one-alias family, display the configured price spelling once.
			// An explicit pair of price IDs or mapping sources is never merged.
			family := cache.pricingSpellings[channelModelKey{0, platform, strings.ToLower(PricingModelID(model))}]
			mapFamily := cache.mappingSpellings[channelModelKey{0, platform, strings.ToLower(model)}]
			if _, isSource := c.ModelMapping[platform][model]; isSource && family.first != "" && !family.split && !mapFamily.split && family.first != PricingModelID(model) {
				continue
			}
			id := model
			if c.BillingModelSource != BillingModelSourceRequested {
				if target := lookupMappingAcrossPlatforms(cache, 0, platform, model); target != "" && !strings.HasSuffix(target, wildcardSuffix) {
					id = target
				}
			}
			result = append(result, SupportedModel{Name: model, Platform: platform, Pricing: cloneModelCard(lookupPricingAcrossPlatforms(cache, 0, platform, id))})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Platform != result[j].Platform {
			return result[i].Platform < result[j].Platform
		}
		return result[i].Name < result[j].Name
	})
	return result
}
