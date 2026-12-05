package service

import (
	"context"
	"sort"
	"strings"
)

// Image workbench catalogues are authorization-sensitive too: disabling
// scheduling on an account must drop its models immediately instead of being
// served from the generic /v1/models cache, and a Custom account that declares
// its own model mapping must not inherit every model of its group.
func (s *GatewayService) GetWorkbenchImageAccountModels(ctx context.Context, group *Group, platform string) []string {
	if s == nil || s.accountRepo == nil || group == nil {
		return nil
	}
	if platform == PlatformComposite {
		platform = PlatformCustom
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupID(ctx, group.ID)
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	for i := range accounts {
		account := &accounts[i]
		if platform != "" && account.Platform != platform {
			continue
		}
		for model := range account.GetModelMapping() {
			model = strings.TrimSpace(model)
			if model != "" {
				seen[model] = struct{}{}
			}
		}
	}
	models := make([]string, 0, len(seen))
	for model := range seen {
		models = append(models, model)
	}
	sort.Strings(models)
	return models
}

// A Custom account is a transparent proxy, but only when it is mapping-free:
// once it declares its own model mapping that mapping defines the part of the
// group catalogue the account actually serves.
func imageWorkbenchAccountServesModel(account *Account, model, mappedModel string) bool {
	if account == nil || account.Type != AccountTypeAPIKey ||
		strings.TrimSpace(account.GetOpenAIApiKey()) == "" || strings.TrimSpace(account.GetOpenAIBaseURL()) == "" {
		return false
	}
	// A mapping assigns this account a specific part of the group's catalogue;
	// only mapping-free Custom accounts accept arbitrary model names.
	if account.Platform != PlatformCustom || len(account.GetModelMapping()) == 0 {
		return true
	}
	if account.IsModelSupported(model) {
		return true
	}
	return mappedModel != "" && mappedModel != model && account.IsModelSupported(mappedModel)
}

// Video workbench catalogues are authorization-sensitive and must reflect
// account mapping edits immediately rather than the generic /v1/models cache.
func (s *GatewayService) GetWorkbenchVideoAccountModels(ctx context.Context, group *Group, platform string) []string {
	if s == nil || s.accountRepo == nil || group == nil {
		return nil
	}
	if platform == PlatformComposite {
		platform = PlatformCustom
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupID(ctx, group.ID)
	if err != nil {
		return nil
	}
	var channel *Channel
	if s.channelService != nil {
		channel, err = s.channelService.GetChannelForGroup(ctx, group.ID)
		if err != nil {
			return nil
		}
	}
	seen := make(map[string]struct{})
	for i := range accounts {
		if accounts[i].Platform != platform {
			continue
		}
		for model := range accounts[i].GetModelMapping() {
			model = strings.TrimSpace(model)
			if workbenchVideoSourcesAllowModel(group, channel, accounts, model, s.channelService.workbenchPrice(ctx, group, model)) {
				seen[model] = struct{}{}
			}
		}
		if group.ModelsListConfig.Enabled {
			for _, selected := range group.ModelsListConfig.Models {
				selected = strings.TrimSpace(selected)
				if workbenchVideoSourcesAllowModel(group, channel, accounts, selected, s.channelService.workbenchPrice(ctx, group, selected)) && accounts[i].IsModelSupported(selected) {
					seen[selected] = struct{}{}
				}
			}
		}
	}
	models := make([]string, 0, len(seen))
	for model := range seen {
		models = append(models, model)
	}
	sort.Strings(models)
	return models
}

// Pricing can declare media models on Custom accounts that accept arbitrary names.
func (s *GatewayService) GetWorkbenchPricedModels(ctx context.Context, group *Group, platform, kind string) []string {
	if s == nil || s.accountRepo == nil || group == nil || (kind != "image" && kind != "video") {
		return nil
	}
	if platform == PlatformComposite {
		platform = PlatformCustom
	}
	pricing := append([]ChannelModelPricing(nil), group.ModelPricing...)
	var channel *Channel
	if s.channelService != nil {
		var err error
		channel, err = s.channelService.GetChannelForGroup(ctx, group.ID)
		if err != nil && kind == "video" {
			return nil
		}
		if err == nil && channel != nil {
			pricing = append(pricing, channel.ModelPricing...)
		}
	}
	candidates := map[string]struct{}{}
	for _, entry := range pricing {
		if entry.Platform != platform || !workbenchPricingMatchesKind(entry.BillingMode, kind) {
			continue
		}
		for _, model := range entry.Models {
			model = strings.TrimSpace(model)
			if model != "" && !strings.ContainsAny(model, "*?") {
				candidates[model] = struct{}{}
			}
		}
	}
	if channel != nil && kind == "video" {
		for alias := range channel.ModelMapping[platform] {
			if alias != "" && !strings.ContainsAny(alias, "*?") {
				candidates[alias] = struct{}{}
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupID(ctx, group.ID)
	if err != nil {
		return nil
	}
	models := make([]string, 0, len(candidates))
	for model := range candidates {
		price := s.channelService.workbenchPrice(ctx, group, model)
		if kind == "video" && !workbenchVideoSourcesAllowModel(group, channel, accounts, model, price) {
			continue
		}
		if card := price.effective(); price.ambiguous || card == nil || !workbenchPricingMatchesKind(card.BillingMode, kind) {
			continue
		}
		routingModel := model
		if s.channelService != nil {
			mapping, restricted := s.channelService.ResolveChannelMappingAndRestrict(ctx, &group.ID, model)
			if restricted {
				continue
			}
			if mapping.MappedModel != "" {
				routingModel = mapping.MappedModel
			}
		}
		for _, account := range accounts {
			if account.Platform != platform {
				continue
			}
			supported := account.IsModelSupported(routingModel)
			if platform == PlatformCustom {
				supported = account.Type == AccountTypeAPIKey &&
					strings.TrimSpace(account.GetOpenAIApiKey()) != "" && strings.TrimSpace(account.GetOpenAIBaseURL()) != ""
				if kind == "image" {
					// Pricing declares the model, but a Custom account with its own
					// mapping only serves that mapping. Otherwise one schedulable
					// mapping-free account would re-publish models declared for an
					// account whose scheduling is switched off.
					supported = supported && imageWorkbenchAccountServesModel(&account, model, routingModel)
				}
				if kind == "video" && channel != nil && len(channel.GroupIDs) > 1 && !GroupHasWorkbenchModelPricing(group, group.Platform, "video") &&
					!group.ModelsListConfig.Enabled && len(account.GetModelMapping()) > 0 {
					supported = supported && account.IsModelSupported(model)
				}
			}
			if supported {
				models = append(models, model)
				break
			}
		}
	}
	sort.Strings(models)
	return models
}

// GroupHasWorkbenchModelPricing reports whether a group explicitly declares
// models for this workbench. Such declarations scope its video catalogue when
// multiple groups share a channel with a broader pricing list.
func GroupHasWorkbenchModelPricing(group *Group, platform, kind string) bool {
	if group == nil {
		return false
	}
	return hasWorkbenchModelPricing(group.ModelPricing, platform, kind)
}

func workbenchPricingMatchesKind(mode BillingMode, kind string) bool {
	if kind == "video" {
		return mode.IsVideo()
	}
	return string(mode) == kind
}

func hasWorkbenchModelPricing(pricing []ChannelModelPricing, platform, kind string) bool {
	if platform == PlatformComposite {
		platform = PlatformCustom
	}
	for _, entry := range pricing {
		if entry.Platform == platform && workbenchPricingMatchesKind(entry.BillingMode, kind) {
			for _, model := range entry.Models {
				if strings.TrimSpace(model) != "" {
					return true
				}
			}
		}
	}
	return false
}

func (p catalogModelPrice) groupAllowsVideo(group *Group) bool {
	return !p.ambiguous && (group == nil || !GroupHasWorkbenchModelPricing(group, group.Platform, "video") || p.group != nil && p.group.BillingMode.IsVideo())
}

// Keep pricing lookup on the request's billing snapshot. Public allowlists and
// shared-account ownership are checked separately, against the client-facing ID.
func (s *ChannelService) workbenchPrice(ctx context.Context, group *Group, model string) catalogModelPrice {
	if group == nil {
		return catalogModelPrice{id: model}
	}
	if s != nil {
		if lk, _ := s.billingChannel(ctx, group.ID); lk != nil {
			return lk.cache.catalogPrice(group, group.ID, lk.platform, model, lk.channel.BillingModelSource)
		}
	}
	return (*channelCache)(nil).catalogPrice(group, group.ID, group.Platform, model, "")
}

func (s *GatewayService) WorkbenchGroupAllowsVideoModel(ctx context.Context, group *Group, model string) bool {
	return s.channelService.workbenchPrice(ctx, group, model).groupAllowsVideo(group)
}

// Both catalogues and task admission use the same model ownership rules.
func workbenchVideoSourcesAllowModel(group *Group, channel *Channel, accounts []Account, model string, price catalogModelPrice) bool {
	if group == nil || model == "" || strings.ContainsAny(model, "*?") || !price.groupAllowsVideo(group) {
		return false
	}
	if group.ModelsListConfig.Enabled {
		selected := false
		for _, name := range group.ModelsListConfig.Models {
			if strings.TrimSpace(name) == model {
				selected = true
				break
			}
		}
		if !selected {
			return false
		}
	}
	if GroupHasWorkbenchModelPricing(group, group.Platform, "video") {
		return true
	}
	if channel != nil && hasWorkbenchModelPricing(channel.ModelPricing, group.Platform, "video") {
		if price.channel == nil || !price.channel.BillingMode.IsVideo() {
			return false
		}
	}
	if group.ModelsListConfig.Enabled || channel == nil || len(channel.GroupIDs) < 2 {
		return true
	}
	// A shared channel or shared account cannot assign its whole catalogue to
	// every group. Only an exclusive account's exact key establishes ownership.
	for i := range accounts {
		account := &accounts[i]
		if account.Platform == PlatformCustom && len(account.GroupIDs) == 1 && account.GroupIDs[0] == group.ID {
			if _, ok := account.GetModelMapping()[model]; ok {
				return true
			}
		}
	}
	return false
}

func (s *OpenAIGatewayService) workbenchVideoModelAllowed(ctx context.Context, group *Group, model string) bool {
	if group == nil {
		return false
	}
	var channel *Channel
	if s.channelService != nil {
		var err error
		channel, err = s.channelService.GetChannelForGroup(ctx, group.ID)
		if err != nil {
			return false
		}
	}
	var accounts []Account
	if channel != nil && len(channel.GroupIDs) > 1 && !GroupHasWorkbenchModelPricing(group, group.Platform, "video") && !group.ModelsListConfig.Enabled {
		if s.accountRepo == nil {
			return false
		}
		var err error
		accounts, err = s.accountRepo.ListSchedulableByGroupID(ctx, group.ID)
		if err != nil {
			return false
		}
	}
	return workbenchVideoSourcesAllowModel(group, channel, accounts, strings.TrimSpace(model), s.channelService.workbenchPrice(ctx, group, model))
}
