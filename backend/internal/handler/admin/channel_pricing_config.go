package admin

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// A portable replacement, not a serialized Channel or a partial Update request.
// The nested request DTOs likewise contain no generated IDs or timestamps.
type channelPricingConfig struct {
	Version                    int                              `json:"version"`
	BillingModelSource         string                           `json:"billing_model_source"`
	RestrictModels             bool                             `json:"restrict_models"`
	ApplyPricingToAccountStats bool                             `json:"apply_pricing_to_account_stats"`
	FeaturesConfig             map[string]any                   `json:"features_config"`
	GroupIDs                   []int64                          `json:"group_ids"`
	ModelMapping               map[string]map[string]string     `json:"model_mapping"`
	ModelPricing               []channelModelPricingRequest     `json:"model_pricing"`
	AccountStatsPricingRules   []accountStatsPricingRuleRequest `json:"account_stats_pricing_rules"`
}

func portableChannelPricing(ch *service.Channel) channelPricingConfig {
	f := channelPricingConfig{Version: 1, BillingModelSource: ch.BillingModelSource,
		RestrictModels: ch.RestrictModels, ApplyPricingToAccountStats: ch.ApplyPricingToAccountStats,
		FeaturesConfig: make(map[string]any), GroupIDs: nonNilPricingSlice(ch.GroupIDs),
		ModelMapping: ch.ModelMapping, ModelPricing: portablePriceCards(ch.ModelPricing, false),
		AccountStatsPricingRules: make([]accountStatsPricingRuleRequest, 0, len(ch.AccountStatsPricingRules)),
	}
	if f.BillingModelSource == "" {
		f.BillingModelSource = service.BillingModelSourceChannelMapped
	}
	// Use exactly the keys owned by the transactional replacement. Opaque
	// features stay in the database and never enter either the export or the diff.
	for _, key := range service.PricingConfigFeatureKeys() {
		if v, ok := ch.FeaturesConfig[key]; ok {
			f.FeaturesConfig[key] = v
		}
	}
	if f.ModelMapping == nil {
		f.ModelMapping = map[string]map[string]string{}
	}
	for _, r := range ch.AccountStatsPricingRules {
		f.AccountStatsPricingRules = append(f.AccountStatsPricingRules, accountStatsPricingRuleRequest{
			Name: r.Name, GroupIDs: nonNilPricingSlice(r.GroupIDs), AccountIDs: nonNilPricingSlice(r.AccountIDs), Pricing: portablePriceCards(r.Pricing, true),
		})
	}
	return f
}

func nonNilPricingSlice[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func portablePriceCards(prices []service.ChannelModelPricing, stats bool) []channelModelPricingRequest {
	result := make([]channelModelPricingRequest, 0, len(prices))
	for _, p := range prices {
		card := channelModelPricingRequest{
			Platform: p.Platform, Models: nonNilPricingSlice(p.Models), BillingMode: string(p.BillingMode),
			InputPrice: p.InputPrice, OutputPrice: p.OutputPrice, CacheWritePrice: p.CacheWritePrice, CacheReadPrice: p.CacheReadPrice,
			ImageInputPrice: p.ImageInputPrice, ImageOutputPrice: p.ImageOutputPrice, PerRequestPrice: p.PerRequestPrice,
			MediaLimits: p.MediaLimits, TimeWindows: p.TimeWindows, Intervals: make([]pricingIntervalRequest, 0, len(p.Intervals)),
		}
		// The empty legacy stats platform matches all platforms; do not rewrite it.
		if card.Platform == "" && !stats {
			card.Platform = service.PlatformAnthropic
		}
		if card.BillingMode == "" {
			card.BillingMode = string(service.BillingModeToken)
		}
		for _, iv := range p.Intervals {
			card.Intervals = append(card.Intervals, pricingIntervalRequest{
				MinTokens: iv.MinTokens, MaxTokens: iv.MaxTokens, TierLabel: iv.TierLabel, SortOrder: iv.SortOrder,
				StartSeconds: iv.StartSeconds, EndSeconds: iv.EndSeconds,
				InputPrice: iv.InputPrice, OutputPrice: iv.OutputPrice, CacheWritePrice: iv.CacheWritePrice, CacheReadPrice: iv.CacheReadPrice, PerRequestPrice: iv.PerRequestPrice,
			})
		}
		result = append(result, card)
	}
	return result
}

func (f *channelPricingConfig) updateInput() *service.UpdateChannelInput {
	prices := pricingRequestToService(f.ModelPricing)
	rules := make([]service.AccountStatsPricingRule, len(f.AccountStatsPricingRules))
	for i, r := range f.AccountStatsPricingRules {
		rules[i] = accountStatsPricingRuleRequestToService(r)
		rules[i].SortOrder = i // First matching rule wins; array order is authoritative.
	}
	return &service.UpdateChannelInput{
		BillingModelSource: f.BillingModelSource, RestrictModels: &f.RestrictModels, ApplyPricingToAccountStats: &f.ApplyPricingToAccountStats,
		FeaturesConfig: f.FeaturesConfig, GroupIDs: &f.GroupIDs, ModelMapping: f.ModelMapping, ModelPricing: &prices, AccountStatsPricingRules: &rules,
	}
}

func channelPricingConfigID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ErrorFrom(c, infraerrors.BadRequest("INVALID_CHANNEL_ID", "Invalid channel ID"))
		return 0, false
	}
	return id, true
}

func (h *ChannelHandler) ExportPricingConfig(c *gin.Context) {
	id, ok := channelPricingConfigID(c)
	if !ok {
		return
	}
	ch, err := h.channelService.GetByID(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	f := portableChannelPricing(ch)
	// Legacy create/update accept opaque feature JSON. Fail closed instead of leaking
	// an unrecognized value or handing out a lossy file for full replacement.
	if _, msg, _ := pricingFeatureIssue(f.FeaturesConfig); msg != "" {
		response.ErrorFrom(c, infraerrors.Conflict("UNSUPPORTED_PRICING_FEATURES", "Stored features_config cannot be represented safely in pricing config version 1"))
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, f)
}

func (h *ChannelHandler) ImportPricingConfig(c *gin.Context) {
	id, ok := channelPricingConfigID(c)
	if !ok {
		return
	}
	// Never call multipart/form binding: keep the bounded original bytes only in memory.
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxPricingConfigBytes))
	if err != nil {
		var limit *http.MaxBytesError
		status, reason, msg := http.StatusBadRequest, "INVALID_PRICING_CONFIG", "Could not read pricing config"
		if errors.As(err, &limit) {
			status, reason, msg = http.StatusRequestEntityTooLarge, "PRICING_CONFIG_TOO_LARGE", pricingSizeMessage
		}
		response.ErrorFrom(c, pricingErrorAt(body, len(body), "$", status, reason, msg))
		return
	}
	f, src, err := decodePricingConfig(body)
	if response.ErrorFrom(c, err) {
		return
	}
	input := f.updateInput()
	if err := src.validate(f, input, h.billingService); response.ErrorFrom(c, err) {
		return
	}
	before, after, err := h.channelService.ReplacePricingConfig(c.Request.Context(), id, input)
	if err != nil {
		// Reference checks run with the write transaction. Resolve the service's field
		// path against this exact upload, never against re-marshaled JSON.
		status, detail := infraerrors.ToHTTP(err)
		if status == http.StatusBadRequest || status == http.StatusConflict {
			path := strings.TrimPrefix(detail.Metadata["path"], "$.")
			if path == "" && detail.Reason == "GROUP_ALREADY_IN_CHANNEL" {
				path = "group_ids"
			}
			if path == "" {
				path = "$"
			}
			response.ErrorFrom(c, pricingErrorAt(body, src.offset(path), path, status, detail.Reason, detail.Message))
			return
		}
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, diffPricingConfigs(portableChannelPricing(before), portableChannelPricing(after)))
}
