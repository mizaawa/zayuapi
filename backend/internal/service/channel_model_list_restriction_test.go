//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func restrictionTestService(ch Channel, platform string) *ChannelService {
	svc := &ChannelService{}
	groupPlatforms := map[int64]string{}
	for _, gid := range ch.GroupIDs {
		groupPlatforms[gid] = platform
	}
	svc.cache.Store(populateChannelCache([]Channel{ch}, groupPlatforms))
	return svc
}

func restrictionTestPrice(platform string, models ...string) ChannelModelPricing {
	in, out := 1e-6, 2e-6
	return ChannelModelPricing{Platform: platform, Models: models, BillingMode: BillingModeToken, InputPrice: &in, OutputPrice: &out}
}

func TestModelListRestriction_DisabledOrUnboundKeepsEverything(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: false,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformOpenAI, "gpt-priced")},
	}, PlatformOpenAI)

	r := svc.ModelListRestriction(context.Background(), &groupID, nil, nil)
	require.False(t, r.Active())
	require.True(t, r.Allows("gpt-unpriced"))
	require.Equal(t, []string{"gpt-unpriced", "gpt-*"}, r.Filter([]string{"gpt-unpriced", "gpt-*"}))

	other := int64(8)
	require.Nil(t, svc.ModelListRestriction(context.Background(), &other, nil, nil))
	require.Nil(t, svc.ModelListRestriction(context.Background(), nil, nil, nil))
	var nilSvc *ChannelService
	require.Nil(t, nilSvc.ModelListRestriction(context.Background(), &groupID, nil, nil))
}

func TestModelListRestriction_ChannelMappedListsOnlyPricedModels(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing: []ChannelModelPricing{
			restrictionTestPrice(PlatformOpenAI, "gpt-priced"),
			restrictionTestPrice(PlatformOpenAI, "family-*"),
			restrictionTestPrice(PlatformAnthropic, "claude-other-platform"),
		},
		ModelMapping: map[string]map[string]string{PlatformOpenAI: {"alias": "gpt-priced"}},
	}, PlatformOpenAI)

	r := svc.ModelListRestriction(context.Background(), &groupID, nil, nil)
	require.True(t, r.Active())
	require.True(t, r.Allows("gpt-priced"))
	require.True(t, r.Allows("GPT-PRICED"), "a single priced spelling also admits case variants, like request admission")
	require.True(t, r.Allows("alias"), "channel_mapped bills the mapped model")
	require.True(t, r.Allows("family-mini"), "wildcard pricing covers concrete IDs")
	require.False(t, r.Allows("gpt-unpriced"))
	require.False(t, r.Allows("claude-other-platform"), "pricing is isolated per platform")
	require.False(t, r.Allows(""))
	require.False(t, r.Allows("gpt-*"), "patterns are not requestable IDs")

	got := r.Filter([]string{"gpt-unpriced", "gpt-priced", "alias", "gpt-priced", " ", "gpt-*"})
	require.Equal(t, []string{"gpt-priced", "alias"}, got)
	require.NotNil(t, r.Filter(nil), "restricted lists never fall back to an unfiltered default")
	require.Empty(t, r.Filter(nil))
}

func TestModelListRestriction_RequestedSourceIgnoresChannelMapping(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceRequested,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformOpenAI, "gpt-priced")},
		ModelMapping:       map[string]map[string]string{PlatformOpenAI: {"alias": "gpt-priced"}},
	}, PlatformOpenAI)

	r := svc.ModelListRestriction(context.Background(), &groupID, nil, nil)
	require.True(t, r.Allows("gpt-priced"))
	require.False(t, r.Allows("alias"), "requested billing checks the client ID itself")
}

func TestModelListRestriction_WildcardEntriesExpandToPricedModels(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing: []ChannelModelPricing{
			restrictionTestPrice(PlatformGemini, "gemini-2.5-pro", "gemini-2.5-flash", "other-model"),
		},
	}, PlatformGemini)

	r := svc.ModelListRestriction(context.Background(), &groupID, nil, nil)
	got := r.Filter([]string{"gemini-2.5-*", "gemini-2.5-pro"})
	require.ElementsMatch(t, []string{"gemini-2.5-pro", "gemini-2.5-flash"}, got)
	require.Len(t, got, 2, "an ID listed by both the wildcard and directly appears once")
}

func TestModelListRestriction_UpstreamSourceNeedsAccountMappedToPricedModel(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceUpstream,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformAnthropic, "claude-upstream")},
	}, PlatformAnthropic)
	accounts := []Account{{
		ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{
			"client-a": "claude-upstream", "client-b": "claude-unpriced",
		}},
	}}
	loads := 0
	r := svc.ModelListRestriction(context.Background(), &groupID, nil, func() []Account { loads++; return accounts })

	require.True(t, r.Allows("client-a"))
	require.False(t, r.Allows("client-b"))
	require.False(t, r.Allows("client-c"), "no account serves it")
	require.False(t, r.Allows("claude-upstream"), "the mapping is a whitelist, so the upstream ID itself is not served")
	require.Equal(t, 1, loads, "accounts are listed once per model list")
}

func TestModelListRestriction_CustomAliasToPricedUpstreamIsListed(t *testing.T) {
	groupID := int64(10)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformCustom, "upstream-model", "direct-model")},
	}, PlatformComposite)
	accounts := []Account{{
		ID: 1, Platform: PlatformCustom, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{
			"client-alias": "upstream-model", "unpriced-alias": "unpriced-upstream",
		}},
	}}
	r := svc.ModelListRestriction(context.Background(), &groupID, nil, func() []Account { return accounts })

	require.True(t, r.Allows("direct-model"))
	require.True(t, r.Allows("client-alias"), "Custom requests are billed at the account target's price")
	require.False(t, r.Allows("unpriced-alias"))
	require.Equal(t, []string{"client-alias", "direct-model"}, r.Filter([]string{"client-alias", "unpriced-alias", "direct-model"}))
}

func TestModelListRestriction_UpstreamSourceChecksClientIDLikeTheScheduler(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceUpstream,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformAnthropic, "claude-target")},
		ModelMapping:       map[string]map[string]string{PlatformAnthropic: {"claude-alias": "claude-target"}},
	}, PlatformAnthropic)
	accounts := []Account{{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}}
	r := svc.ModelListRestriction(context.Background(), &groupID, nil, func() []Account { return accounts })

	require.True(t, r.Allows("claude-target"))
	require.False(t, r.Allows("claude-alias"),
		"the scheduler maps the client ID per account without channel mapping, so the alias is refused")
}

func TestModelListRestriction_CustomChannelAliasUsesForwardedModel(t *testing.T) {
	groupID := int64(10)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformCustom, "vendor-x-priced")},
		ModelMapping:       map[string]map[string]string{PlatformCustom: {"pub": "vendor-x"}},
	}, PlatformComposite)
	accounts := []Account{{
		ID: 1, Platform: PlatformCustom, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{"vendor-x": "vendor-x-priced"}},
	}}
	r := svc.ModelListRestriction(context.Background(), &groupID, nil, func() []Account { return accounts })

	require.True(t, r.Allows("pub"), "forwarded as vendor-x, which the account maps to a priced model")
	require.False(t, r.Allows("other"))
}

func TestModelListRestriction_CustomRequestedPriceAdmitsAlias(t *testing.T) {
	groupID := int64(10)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformCustom, "public-priced")},
		ModelMapping:       map[string]map[string]string{PlatformCustom: {"public-priced": "vendor-unpriced"}},
	}, PlatformComposite)
	r := svc.ModelListRestriction(context.Background(), &groupID, nil, nil)
	require.True(t, r.Allows("public-priced"), "the pricing gate admits when the requested ID is billable")
}

func TestModelListRestriction_CustomCountsGroupPriceCards(t *testing.T) {
	groupID := int64(10)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformCustom, "channel-model")},
	}, PlatformComposite)
	group := &Group{ID: groupID, Platform: PlatformComposite, ModelPricing: []ChannelModelPricing{
		restrictionTestPrice(PlatformCustom, "film-x", "film-y"),
	}}

	r := svc.ModelListRestriction(context.Background(), &groupID, group, nil)
	require.True(t, r.Allows("film-x"), "the plaza lists group-priced Custom models and requests are billed at that card")
	require.True(t, r.Allows("channel-model"))
	require.False(t, r.Allows("unpriced"))
	require.ElementsMatch(t, []string{"film-x", "film-y"}, r.Filter([]string{"film-*"}))

	otherGroup := &Group{ID: groupID + 1, ModelPricing: group.ModelPricing}
	require.False(t, svc.ModelListRestriction(context.Background(), &groupID, otherGroup, nil).Allows("film-x"),
		"a group that is not the key's group is ignored")

	openAI := restrictionTestService(Channel{
		ID: 2, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformOpenAI, "gpt-priced")},
	}, PlatformOpenAI)
	openAIGroup := &Group{ID: groupID, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{restrictionTestPrice(PlatformOpenAI, "gpt-group-only")}}
	require.False(t, openAI.ModelListRestriction(context.Background(), &groupID, openAIGroup, nil).Allows("gpt-group-only"),
		"other platforms keep the channel-only request precheck")
}

func TestModelListRestriction_InactiveChannelDoesNotRestrict(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusDisabled, GroupIDs: []int64{groupID}, RestrictModels: true,
		ModelPricing: []ChannelModelPricing{restrictionTestPrice(PlatformOpenAI, "gpt-priced")},
	}, PlatformOpenAI)
	require.Nil(t, svc.ModelListRestriction(context.Background(), &groupID, nil, nil))
}

func TestRestrictCodexModelsManifest(t *testing.T) {
	groupID := int64(7)
	svc := restrictionTestService(Channel{
		ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true,
		BillingModelSource: BillingModelSourceChannelMapped,
		ModelPricing:       []ChannelModelPricing{restrictionTestPrice(PlatformOpenAI, "gpt-priced")},
	}, PlatformOpenAI)
	r := svc.ModelListRestriction(context.Background(), &groupID, nil, nil)
	manifest := &CodexModelsManifest{
		Body: []byte(`{"models":[{"slug":"gpt-priced","x":1},{"slug":"gpt-unpriced"}],"etag_hint":"keep"}`),
		ETag: `"upstream"`,
	}

	got, err := RestrictCodexModelsManifest(manifest, r, "")
	require.NoError(t, err)
	require.JSONEq(t, `{"models":[{"slug":"gpt-priced","x":1}],"etag_hint":"keep"}`, string(got.Body))
	require.Equal(t, codexModelsManifestBodyETag(got.Body), got.ETag)

	again, err := RestrictCodexModelsManifest(manifest, r, got.ETag)
	require.NoError(t, err)
	require.True(t, again.NotModified)

	unrestricted, err := RestrictCodexModelsManifest(manifest, nil, "")
	require.NoError(t, err)
	require.Same(t, manifest, unrestricted)

	_, err = RestrictCodexModelsManifest(&CodexModelsManifest{NotModified: true}, r, "")
	require.Error(t, err, "a 304 cannot be filtered")
	_, err = RestrictCodexModelsManifest(&CodexModelsManifest{Body: []byte(`not json`)}, r, "")
	require.Error(t, err, "an unparseable manifest is never published unfiltered")
}
