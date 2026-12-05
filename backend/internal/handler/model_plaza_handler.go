package handler

import (
	"context"
	"log/slog"
	"sort"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// ModelPlazaHandler 处理「模型广场」查询。
//
// 广场路由挂 OptionalJWT 中间件：匿名可访问（除非 require_auth 开启），带 token 则
// 识别用户。可见性规则（橱窗语义，与「可用渠道」的可绑定语义不同）：
//   - 匿名：仅非专属分组（订阅型照常展示）；
//   - 登录：非专属分组 + user_allowed_groups 授权的标准专属分组，或用户持有有效
//     订阅的订阅型专属分组；订阅型分组始终要求当前有效订阅。
type ModelPlazaHandler struct {
	channelService    *service.ChannelService
	apiKeyService     *service.APIKeyService
	settingService    *service.SettingService
	modelAvailability plazaModelAvailability
}

type plazaModelAvailability interface {
	GetAvailableModels(ctx context.Context, groupID *int64, platform string) []string
	GetSchedulablePlatforms(ctx context.Context, groupID *int64) map[string]struct{}
}

// NewModelPlazaHandler 创建模型广场 handler。
func NewModelPlazaHandler(
	channelService *service.ChannelService,
	apiKeyService *service.APIKeyService,
	settingService *service.SettingService,
	gatewayService *service.GatewayService,
) *ModelPlazaHandler {
	return &ModelPlazaHandler{
		channelService:    channelService,
		apiKeyService:     apiKeyService,
		settingService:    settingService,
		modelAvailability: gatewayService,
	}
}

// modelPlazaOfficialPricing exposes the channel's undiscounted price card.
type modelPlazaOfficialPricing = userSupportedModelPricing

// modelPlazaModel exposes effective billing prices and separate channel originals.
type modelPlazaModel struct {
	MediaCapabilities *service.MediaCapabilities `json:"media_capabilities,omitempty"`
	Name              string                     `json:"name"`
	Platform          string                     `json:"platform"`
	Pricing           *userSupportedModelPricing `json:"pricing"`
	OfficialPricing   *modelPlazaOfficialPricing `json:"official_pricing"`
	// ReferencePricing 是渠道未配置原价时的全局参考价,广场直接展示给用户。
	ReferencePricing *modelPlazaOfficialPricing     `json:"reference_pricing"`
	PricingSource    string                         `json:"pricing_source"`
	PricingCurrency  service.ChannelPricingCurrency `json:"pricing_currency"`
}

// modelPlazaGroup 广场分组条目（白名单字段）。
type modelPlazaGroup struct {
	ImageWorkbenchEnabled   bool     `json:"image_workbench_enabled,omitempty"`
	VideoWorkbenchEnabled   bool     `json:"video_workbench_enabled,omitempty"`
	ID                      int64    `json:"id"`
	Name                    string   `json:"name"`
	Description             string   `json:"description"`
	Platform                string   `json:"platform"`
	SubscriptionType        string   `json:"subscription_type"`
	RateMultiplier          float64  `json:"rate_multiplier"`
	FastRateEnabled         bool     `json:"fast_rate_enabled"`
	FastRateMultiplier      float64  `json:"fast_rate_multiplier"`
	UltraFastRateMultiplier float64  `json:"ultrafast_rate_multiplier"`
	ForcedFastMode          string   `json:"forced_fast_mode"`
	UserRateMultiplier      *float64 `json:"user_rate_multiplier,omitempty"`
	PeakRateEnabled         bool     `json:"peak_rate_enabled"`
	PeakStart               string   `json:"peak_start"`
	PeakEnd                 string   `json:"peak_end"`
	PeakRateMultiplier      float64  `json:"peak_rate_multiplier"`
	IsExclusive             bool     `json:"is_exclusive"`
	// SortOrder 为分组管理里的展示顺序，前端据此排列分组。
	SortOrder int `json:"sort_order"`
	// 生图独立倍率：为 true 时图片计费模型的实付倍率取 ImageRateMultiplier，
	// 不取分组/用户专属倍率。
	ImageRateIndependent bool              `json:"image_rate_independent"`
	ImageRateMultiplier  float64           `json:"image_rate_multiplier"`
	VideoRateIndependent bool              `json:"video_rate_independent"`
	VideoRateMultiplier  float64           `json:"video_rate_multiplier"`
	Models               []modelPlazaModel `json:"models"`
}

// modelPlazaResponse 广场页响应。
type modelPlazaResponse struct {
	Description string            `json:"description"`
	Groups      []modelPlazaGroup `json:"groups"`
}

// Get 返回模型广场数据。
// GET /api/v1/model-plaza
func (h *ModelPlazaHandler) Get(c *gin.Context) {
	// The response is personalized for authenticated users (exclusive groups and
	// user-specific rates), so never let a browser or shared proxy reuse it.
	c.Header("Cache-Control", "private, no-store")

	if h.settingService == nil {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}
	rt := h.settingService.GetModelPlazaRuntime(c.Request.Context())
	if !rt.Enabled {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}

	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if rt.RequireAuth && !authed {
		response.Unauthorized(c, "Authentication required")
		return
	}

	groups, err := h.channelService.ListPlazaGroups(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	// allowedGroups == nil 表示匿名；登录用户恒为非 nil（可能为空集合）。
	// 订阅授权只对当前仍为订阅型的分组生效，避免分组类型变更后泄露旧订阅。
	var allowedGroups map[int64]struct{}
	var blockedGroups map[int64]struct{}
	var userRates map[int64]float64
	if authed {
		currentSubscriptionGroups := make(map[int64]struct{})
		for _, group := range groups {
			if group.SubscriptionType == service.SubscriptionTypeSubscription {
				currentSubscriptionGroups[group.ID] = struct{}{}
			}
		}
		allowedGroups, err = h.apiKeyService.GetUserPlazaAllowedGroupIDSet(
			c.Request.Context(), subject.UserID, currentSubscriptionGroups,
		)
		if err != nil {
			// 可见性数据拿不到时不能静默降级成匿名视图（会错漏专属分组），直接报错。
			response.ErrorFrom(c, err)
			return
		}
		blockedGroups, err = h.apiKeyService.GetUserBlockedGroupIDSet(c.Request.Context(), subject.UserID)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		userRates, err = h.apiKeyService.GetUserGroupRates(c.Request.Context(), subject.UserID)
		if err != nil {
			// 专属倍率仅是展示增强，失败降级为分组默认倍率。
			slog.Warn("model_plaza_user_rates_failed", "error", err, "user_id", subject.UserID)
			userRates = nil
		}
	}

	visible := filterPlazaVisibleGroups(groups, allowedGroups, blockedGroups)
	visible = excludeRetiredPlazaPlatforms(visible)
	visible = h.filterGroupsByAccountModels(c.Request.Context(), visible)

	out := make([]modelPlazaGroup, 0, len(visible))
	for i := range visible {
		out = append(out, toModelPlazaGroupDTO(&visible[i], userRates))
	}
	response.Success(c, modelPlazaResponse{
		Description: rt.Description,
		Groups:      out,
	})
}

// filterGroupsByAccountModels keeps the plaza catalogue aligned with what an API
// key bound to the group can discover from /v1/models. Group and channel pricing
// cannot introduce models that no account in the group exposes.
func (h *ModelPlazaHandler) filterGroupsByAccountModels(ctx context.Context, groups []service.PlazaGroup) []service.PlazaGroup {
	if h == nil || h.modelAvailability == nil {
		return groups
	}

	filtered := make([]service.PlazaGroup, 0, len(groups))
	for i := range groups {
		group := groups[i]
		groupID := group.ID
		schedulablePlatforms := h.modelAvailability.GetSchedulablePlatforms(ctx, &groupID)
		if len(schedulablePlatforms) == 0 {
			continue
		}

		platform := group.Platform
		if platform == service.PlatformComposite {
			platform = service.PlatformCustom
		}
		if _, ok := schedulablePlatforms[platform]; !ok {
			continue
		}
		allowedModels := h.modelsForGroupPlatform(ctx, &groupID, platform, group.ModelsListConfig)

		models := availablePlazaModels(group.Models, platform, allowedModels)
		if len(models) == 0 {
			continue
		}
		group.Models = models
		filtered = append(filtered, group)
	}
	return filtered
}

// Publish only spellings an account (and any group allowlist) actually exposes.
// For a legacy single price spelling, show its price under the routable ID,
// without widening the allowlist or guessing when two distinct cards exist.
func availablePlazaModels(cards []service.PlazaModel, platform string, allowed []string) []service.PlazaModel {
	names := map[string][]string{}
	for _, raw := range allowed {
		id := strings.TrimSpace(raw)
		if id != "" && !strings.HasSuffix(id, "*") {
			key := strings.ToLower(id)
			names[key] = append(names[key], id)
		}
	}
	counts := map[string]int{}
	for _, m := range cards {
		if m.Platform == platform {
			counts[strings.ToLower(m.Name)]++
		}
	}
	seen := map[string]bool{}
	var out []service.PlazaModel
	add := func(m service.PlazaModel, name string) {
		if !seen[name] {
			seen[name] = true
			m.Name = name
			out = append(out, m)
		}
	}
	for _, m := range cards {
		if m.Platform != platform {
			continue
		}
		if modelIDAllowed(allowed, m.Name) {
			add(m, m.Name)
		}
		key := strings.ToLower(m.Name)
		if counts[key] == 1 {
			for _, id := range names[key] {
				add(m, id)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (h *ModelPlazaHandler) modelsForGroupPlatform(
	ctx context.Context,
	groupID *int64,
	platform string,
	config service.GroupModelsListConfig,
) []string {
	models := h.modelAvailability.GetAvailableModels(ctx, groupID, platform)
	fallback := defaultModelIDsForPlatform(platform)
	if config.Enabled && len(config.Models) > 0 {
		return filterModelsByCustomList(customModelsListSource(platform, models, fallback), fallback, config.Models)
	}
	if len(models) == 0 {
		return fallback
	}
	return models
}

func modelIDAllowed(patterns []string, model string) bool {
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	return customModelsListAllowsModel(patterns, model)
}

// retiredPlazaPlatforms are no longer offered to users, so the model plaza
// never lists their groups or models even if legacy groups still exist.
var retiredPlazaPlatforms = map[string]struct{}{
	service.PlatformAntigravity: {},
}

// excludeRetiredPlazaPlatforms drops groups on retired platforms and any model
// entries tagged with a retired platform.
func excludeRetiredPlazaPlatforms(groups []service.PlazaGroup) []service.PlazaGroup {
	kept := make([]service.PlazaGroup, 0, len(groups))
	for _, group := range groups {
		if _, retired := retiredPlazaPlatforms[group.Platform]; retired {
			continue
		}
		models := make([]service.PlazaModel, 0, len(group.Models))
		for _, model := range group.Models {
			if _, retired := retiredPlazaPlatforms[model.Platform]; !retired {
				models = append(models, model)
			}
		}
		group.Models = models
		kept = append(kept, group)
	}
	return kept
}

// filterPlazaVisibleGroups 按登录态裁剪分组可见性。
// allowedGroups == nil 表示匿名（仅非专属）；非 nil 表示登录（非专属 +
// user_allowed_groups 授权或当前订阅型分组的有效订阅）。
func filterPlazaVisibleGroups(
	groups []service.PlazaGroup,
	allowedGroups map[int64]struct{},
	blockedGroupsArg ...map[int64]struct{},
) []service.PlazaGroup {
	var blockedGroups map[int64]struct{}
	if len(blockedGroupsArg) > 0 {
		blockedGroups = blockedGroupsArg[0]
	}
	visible := make([]service.PlazaGroup, 0, len(groups))
	for _, g := range groups {
		if blockedGroups != nil && !g.IsExclusive && g.SubscriptionType != service.SubscriptionTypeSubscription {
			if _, blocked := blockedGroups[g.ID]; blocked {
				continue
			}
		}
		if g.IsExclusive {
			if allowedGroups == nil {
				continue
			}
			if _, ok := allowedGroups[g.ID]; !ok {
				continue
			}
		}
		visible = append(visible, g)
	}
	return visible
}

// toModelPlazaGroupDTO 将 service 层广场分组映射为白名单 DTO,并合并用户专属倍率。
func toModelPlazaGroupDTO(g *service.PlazaGroup, userRates map[int64]float64) modelPlazaGroup {
	models := make([]modelPlazaModel, 0, len(g.Models))
	for i := range g.Models {
		m := &g.Models[i]
		models = append(models, modelPlazaModel{
			Name:     m.Name,
			Platform: m.Platform,
			Pricing:  toUserPricing(m.Pricing), MediaCapabilities: m.MediaCapabilities,
			OfficialPricing:  toModelPlazaOfficialPricing(m.OfficialPricing),
			ReferencePricing: toModelPlazaOfficialPricing(m.ReferencePricing),
			PricingCurrency:  m.PricingCurrency,
			PricingSource:    m.PricingSource,
		})
	}
	dto := modelPlazaGroup{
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
		Models:                  models,
	}
	if rate, ok := userRates[g.ID]; ok {
		dto.UserRateMultiplier = &rate
	}
	return dto
}

// Nil stays null; the frontend reports that no channel original is configured.
func toModelPlazaOfficialPricing(p *service.PlazaOfficialPricing) *modelPlazaOfficialPricing {
	return toUserPricing(p)
}
