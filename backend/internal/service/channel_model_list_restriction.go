package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// ModelListRestriction applies a channel's restrict_models switch to model
// catalogues fetched with an API key: only models a request could be admitted
// with (the channel prices them) are listed, matching the model plaza.
//
// A nil *ModelListRestriction means the group's channel does not restrict
// models and every catalogue entry is kept. Values are built per request and
// are not safe for concurrent use.
type ModelListRestriction struct {
	lk      *channelLookup
	groupID int64
	// group supplies group-level price cards. Only Custom/Composite counts them:
	// their requests skip the channel precheck and are billed at the group card,
	// and the model plaza lists those models too.
	group *Group
	// upstream: billing_model_source=upstream skips the request precheck and
	// requires an account whose mapped upstream model is priced.
	upstream bool
	// custom: Custom/Composite requests skip the precheck too; an account alias
	// to a priced upstream model is billed at that price, so it counts as priced.
	custom      bool
	loadAccount func() []Account
	accounts    []Account
	loaded      bool
	memo        map[string]bool
}

// ModelListRestriction returns nil when the group has no active channel with
// restrict_models enabled. A channel cache failure keeps the catalogue
// unfiltered, the same as request-time admission. group is optional; it is
// used only when it is the group identified by groupID.
func (s *ChannelService) ModelListRestriction(ctx context.Context, groupID *int64, group *Group, accounts func() []Account) *ModelListRestriction {
	if s == nil || groupID == nil {
		return nil
	}
	if group != nil && group.ID != *groupID {
		group = nil
	}
	lk, err := s.lookupGroupChannel(ctx, *groupID)
	if err != nil {
		slog.Warn("failed to load channel cache for model list restriction", "group_id", *groupID, "error", err)
		return nil
	}
	if lk == nil || !lk.channel.RestrictModels {
		return nil
	}
	return &ModelListRestriction{
		lk:          lk,
		groupID:     *groupID,
		group:       group,
		upstream:    lk.channel.BillingModelSource == BillingModelSourceUpstream,
		custom:      lk.platform == PlatformCustom || lk.platform == PlatformComposite,
		loadAccount: accounts,
		memo:        make(map[string]bool),
	}
}

// ModelListRestriction builds the restriction for a model list served by this
// gateway. group (the API key's group) is optional.
func (s *GatewayService) ModelListRestriction(ctx context.Context, groupID *int64, group *Group) *ModelListRestriction {
	if s == nil {
		return nil
	}
	return s.channelService.ModelListRestriction(ctx, groupID, group, func() []Account {
		return listRestrictionAccounts(ctx, s.accountRepo, s.cfg, groupID)
	})
}

// ModelListRestriction builds the restriction for a model list served by this
// gateway. group (the API key's group) is optional.
func (s *OpenAIGatewayService) ModelListRestriction(ctx context.Context, groupID *int64, group *Group) *ModelListRestriction {
	if s == nil {
		return nil
	}
	return s.channelService.ModelListRestriction(ctx, groupID, group, func() []Account {
		return listRestrictionAccounts(ctx, s.accountRepo, s.cfg, groupID)
	})
}

// listRestrictionAccounts lists the accounts a request from the group could be
// scheduled on: simple mode schedules across all accounts, otherwise the group's.
func listRestrictionAccounts(ctx context.Context, repo AccountRepository, cfg *config.Config, groupID *int64) []Account {
	if repo == nil || groupID == nil {
		return nil
	}
	var accounts []Account
	var err error
	if cfg != nil && cfg.RunMode == config.RunModeSimple {
		accounts, err = repo.ListSchedulable(ctx)
	} else {
		accounts, err = repo.ListSchedulableByGroupID(ctx, *groupID)
	}
	if err != nil {
		slog.Warn("failed to list accounts for model list restriction", "group_id", *groupID, "error", err)
		return nil
	}
	return accounts
}

// Active reports whether entries are filtered at all.
func (r *ModelListRestriction) Active() bool {
	return r != nil
}

// Allows reports whether a concrete client-facing model ID may be listed.
// Patterns are never listed while the restriction is active.
func (r *ModelListRestriction) Allows(model string) bool {
	if r == nil {
		return true
	}
	model = strings.TrimSpace(model)
	if model == "" || strings.HasSuffix(model, wildcardSuffix) {
		return false
	}
	if allowed, ok := r.memo[model]; ok {
		return allowed
	}
	allowed := r.allows(model)
	r.memo[model] = allowed
	return allowed
}

func (r *ModelListRestriction) allows(model string) bool {
	mapping := resolveMapping(r.lk, r.groupID, model)
	if r.custom {
		return r.customAllows(model, mapping)
	}
	if !r.upstream {
		// Same precheck as checkChannelPricingRestriction.
		billing := billingModelForRestriction(r.lk.channel.BillingModelSource, model, mapping.MappedModel)
		return !checkRestricted(r.lk, r.groupID, billing)
	}
	// billing_model_source=upstream: the scheduler keeps an account only if it
	// supports the client ID and maps that ID to a channel-priced upstream model
	// (isUpstreamModelRestrictedByChannel). Channel mapping is not applied first.
	accounts := r.accountList()
	for i := range accounts {
		account := &accounts[i]
		if !r.accountServesPlatform(account) || !r.accountSupports(account, model) {
			continue
		}
		upstream := accountUpstreamBillingModel(account, model)
		if upstream == "" || !checkRestricted(r.lk, r.groupID, upstream) {
			return true
		}
	}
	return false
}

// customAllows decides for Custom/Composite groups. Their requests skip the
// channel precheck, are forwarded with the channel-mapped model, and are
// billed at a group or channel card, so any of the billing ID, the forwarded
// ID or an account's upstream target being priced makes the model priced.
func (r *ModelListRestriction) customAllows(model string, mapping ChannelMappingResult) bool {
	forward := model
	if mapped := strings.TrimSpace(mapping.MappedModel); mapping.Mapped && mapped != "" {
		forward = mapped
	}
	// The pricing gate admits a request when the requested or the forwarded
	// model is billable (model_pricing_gate.go primaryPriced).
	if r.customPriced(model) || r.customPriced(forward) {
		return true
	}
	// The Custom scheduler never applies IsModelSupported: any Custom account
	// may take the request and maps the forwarded ID itself.
	accounts := r.accountList()
	for i := range accounts {
		account := &accounts[i]
		if account.Platform != PlatformCustom {
			continue
		}
		if upstream := accountUpstreamBillingModel(account, forward); upstream != "" && upstream != forward && r.customPriced(upstream) {
			return true
		}
	}
	return false
}

// customPriced reports whether a channel or group card prices model.
func (r *ModelListRestriction) customPriced(model string) bool {
	if strings.TrimSpace(model) == "" {
		return false
	}
	if !checkRestricted(r.lk, r.groupID, model) {
		return true
	}
	matches := groupPriceMatches(r.group, model)
	return matches.card(matches.spellings) != nil
}

// accountServesPlatform mirrors the scheduler's account pool for the group's
// platform: the platform's own accounts, plus mixed-scheduling antigravity
// accounts for Anthropic and Gemini groups.
func (r *ModelListRestriction) accountServesPlatform(account *Account) bool {
	if account.Platform == r.lk.platform {
		return true
	}
	return account.Platform == PlatformAntigravity && account.IsMixedSchedulingEnabled() &&
		(r.lk.platform == PlatformAnthropic || r.lk.platform == PlatformGemini)
}

// accountSupports mirrors the scheduler's model support filter for the
// group's platform: OpenAI groups use the plain account whitelist, the other
// gateways use isModelSupportedByAccount (antigravity, Bedrock and Anthropic
// OAuth normalisation, OpenAI passthrough).
func (r *ModelListRestriction) accountSupports(account *Account, model string) bool {
	if r.lk.platform == PlatformOpenAI {
		return account.IsModelSupported(model)
	}
	return accountSupportsRequestedModel(account, model)
}

func (r *ModelListRestriction) accountList() []Account {
	if !r.loaded {
		r.loaded = true
		if r.loadAccount != nil {
			r.accounts = r.loadAccount()
		}
	}
	return r.accounts
}

// Filter keeps allowed entries in order. A trailing-* entry, which no client
// can request literally, is replaced by the channel's priced models it covers.
// The result is non-nil so callers never fall back to an unfiltered default list.
func (r *ModelListRestriction) Filter(models []string) []string {
	if r == nil {
		return models
	}
	out := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	add := func(model string) {
		if _, ok := seen[model]; ok || !r.Allows(model) {
			return
		}
		seen[model] = struct{}{}
		out = append(out, model)
	}
	var priced []string
	for _, model := range models {
		model = strings.TrimSpace(model)
		if !strings.HasSuffix(model, wildcardSuffix) {
			add(model)
			continue
		}
		if priced == nil {
			priced = r.pricedModels()
		}
		for _, candidate := range priced {
			if matchWildcard(model, candidate) {
				add(candidate)
			}
		}
	}
	return out
}

// pricedModels lists the concrete model IDs priced for the group's platform
// (plus the group's own cards for Custom/Composite).
func (r *ModelListRestriction) pricedModels() []string {
	out := []string{}
	seen := make(map[string]struct{})
	collect := func(entries []ChannelModelPricing, accepts func(string) bool) {
		for _, pricing := range entries {
			if !accepts(pricing.Platform) {
				continue
			}
			for _, model := range pricing.Models {
				model = strings.TrimSpace(model)
				if model == "" || strings.HasSuffix(model, wildcardSuffix) {
					continue
				}
				if _, ok := seen[model]; !ok {
					seen[model] = struct{}{}
					out = append(out, model)
				}
			}
		}
	}
	collect(r.lk.channel.ModelPricing, func(p string) bool { return p == "" || isPlatformPricingMatch(r.lk.platform, p) })
	if r.custom && r.group != nil {
		collect(r.group.ModelPricing, func(p string) bool { return p == "" || isPlatformPricingMatch(r.group.Platform, p) })
	}
	return out
}
