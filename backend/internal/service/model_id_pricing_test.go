//go:build unit

package service

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"testing"

	"github.com/stretchr/testify/require"
)

func casePrice(id string, price float64) ChannelModelPricing {
	return ChannelModelPricing{Platform: PlatformCustom, Models: []string{id}, BillingMode: BillingModePerRequest, PerRequestPrice: &price}
}

func TestModelIDCasePlazaAndBilling(t *testing.T) {
	group := Group{ID: 81, Name: "studio", Platform: PlatformComposite, RateMultiplier: 1.5, ModelPricing: []ChannelModelPricing{casePrice("Studio", 0.35)}}
	for _, reverse := range []bool{false, true} {
		cards := []ChannelModelPricing{casePrice("Studio", 0.45), casePrice("studio", 0.10)}
		if reverse {
			cards[0], cards[1] = cards[1], cards[0]
		}
		ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{group.ID}, ModelPricing: cards, ModelMapping: map[string]map[string]string{PlatformCustom: {"Film": "Studio", "film": "studio"}}, RestrictModels: true, BillingModelSource: BillingModelSourceChannelMapped}
		require.NoError(t, validateChannelConfig(cards, ch.ModelMapping))
		srv := newPlazaChannelService([]Channel{ch}, []Group{group}, nil)
		srv.cache.Store(populateChannelCache([]Channel{ch}, map[int64]string{group.ID: group.Platform}))
		plaza, err := srv.ListPlazaGroups(t.Context())
		require.NoError(t, err)
		require.Len(t, plaza, 1)
		models := plazaGroupPricingModelsByName(plaza[0])
		require.Len(t, models, 4)
		for _, tt := range []struct {
			id, target      string
			price, original float64
		}{{"Film", "Studio", 0.35, 0.45}, {"film", "studio", 0.10, 0.10}, {"Studio", "Studio", 0.35, 0.45}, {"studio", "studio", 0.10, 0.10}} {
			m := srv.ResolveChannelMapping(t.Context(), group.ID, tt.id)
			require.Equal(t, tt.target, m.MappedModel)
			p := models[tt.id]
			require.Equal(t, tt.id, p.Name)
			require.Equal(t, tt.original, *p.OfficialPricing.PerRequestPrice)
			require.Equal(t, tt.price, *p.Pricing.PerRequestPrice)
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			users := &openAIRecordUsageUserRepoStub{}
			gw := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, nil)
			gw.resolver = NewModelPricingResolver(srv, gw.billingService)
			err := gw.RecordUsage(t.Context(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: "case-" + tt.id, Model: tt.id, UpstreamModel: tt.target, Usage: OpenAIUsage{InputTokens: 1}}, APIKey: &APIKey{ID: 82, GroupID: &group.ID, Group: &group}, Account: &Account{ID: 83, Platform: PlatformCustom, Type: AccountTypeAPIKey}, User: &User{ID: 84}, ChannelUsageFields: m.ToUsageFields(tt.id, tt.target)})
			require.NoError(t, err)
			require.Equal(t, 1, users.deductCalls)
			require.InDelta(t, tt.price*group.RateMultiplier, users.lastAmount, 1e-10)
			require.InDelta(t, tt.price, logs.lastLog.TotalCost, 1e-10)
		}
		require.Nil(t, srv.GetChannelModelPricing(t.Context(), group.ID, "STUDIO"))
		require.True(t, srv.IsModelRestricted(t.Context(), group.ID, "STUDIO"))
		require.False(t, srv.ResolveChannelMapping(t.Context(), group.ID, "FILM").Mapped)
		b := &BillingService{}
		r := NewModelPricingResolver(srv, b)
		for _, id := range []string{"STUDIO", "FILM"} {
			input := PricingInput{GroupID: &group.ID, Group: &group, Model: id}
			require.False(t, r.Resolve(t.Context(), input).Billable())
			_, err = b.CalculateCostUnified(CostInput{Ctx: t.Context(), Model: id, Group: &group, GroupID: &group.ID, Resolver: r, RequestCount: 1, RateMultiplier: 1})
			require.ErrorIs(t, err, errAmbiguousModelID)
		}
	}
}

func TestModelIDCaseLegacyAndAmbiguousAdmission(t *testing.T) {
	for _, tt := range []struct {
		cards     []ChannelModelPricing
		ambiguous bool
	}{{[]ChannelModelPricing{casePrice("Studio", 0.25)}, false}, {[]ChannelModelPricing{casePrice("Studio", 0.25), casePrice("studio", 0.75)}, true}} {
		resolver := newModelPricingGateTestResolver(t, PlatformCustom, tt.cards)
		key := modelPricingGateTestAPIKey(PlatformCustom)
		id := "STUDIO"
		ctx := withModelPricingGate(t.Context(), nil, resolver, key, id, ChannelMappingResult{MappedModel: id})
		veto, _ := modelPricingGateVetoReason(ctx, modelPricingGateTestAccount(2, PlatformCustom, nil))
		require.Equal(t, tt.ambiguous, veto)
		if tt.ambiguous {
			require.ErrorIs(t, ModelPricingCaseError(ctx), errAmbiguousModelID)
		} else {
			require.Equal(t, 0.25, resolver.Resolve(ctx, PricingInput{Model: id, GroupID: key.GroupID}).DefaultPerRequestPrice)
		}
		media := &OpenAIGatewayService{resolver: resolver}
		err := media.validateImageResolution(ctx, key, []string{id}, "1K")
		if tt.ambiguous {
			require.ErrorIs(t, err, errAmbiguousModelID)
		} else {
			require.NoError(t, err)
		}
	}
	rules := []ChannelModelPricing{casePrice("Studio", 0.25), casePrice("studio", 0.75)}
	require.Equal(t, 0.75, *findPricingForModel(rules, PlatformCustom, "studio").PerRequestPrice)
	require.Nil(t, findPricingForModel(rules, PlatformCustom, "STUDIO"))
}

func TestModelIDCaseBillingBasis(t *testing.T) {
	for _, tt := range []struct{ source, want string }{{BillingModelSourceRequested, "Studio"}, {BillingModelSourceChannelMapped, "studio"}, {BillingModelSourceUpstream, "STUDIO"}} {
		in := &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{Model: "Studio", BillingModel: "Studio", UpstreamModel: "STUDIO"}, ChannelUsageFields: ChannelUsageFields{OriginalModel: "Studio", ChannelMappedModel: "studio", BillingModelSource: tt.source}}
		ids := openAIUsageBillingModels(in)
		require.Equal(t, tt.want, ids[0])
		require.ElementsMatch(t, []string{"Studio", "studio", "STUDIO"}, ids)
	}
}

func TestModelIDCaseUpstreamGate(t *testing.T) {
	r := newModelPricingGateTestResolver(t, PlatformCustom, []ChannelModelPricing{casePrice("Alias", 0.1), casePrice("Studio", 0.2), casePrice("studio", 0.3)})
	key := modelPricingGateTestAPIKey(PlatformCustom)
	ctx := withModelPricingGate(t.Context(), nil, r, key, "Alias", ChannelMappingResult{MappedModel: "Alias", BillingModelSource: BillingModelSourceUpstream})
	for _, tc := range []struct {
		id     string
		reject bool
	}{{"Studio", false}, {"studio", false}, {"STUDIO", true}} {
		blocked, _ := modelPricingGateVetoReason(ctx, modelPricingGateTestAccount(2, PlatformCustom, map[string]any{"Alias": tc.id}))
		require.Equal(t, tc.reject, blocked)
	}
}

func TestModelIDCaseMediaRequestPreservesUploadedBytesAndPublicOwnership(t *testing.T) {
	g := &Group{ID: 3, Platform: PlatformComposite, ModelsListConfig: GroupModelsListConfig{Enabled: true, Models: []string{"Film", "film"}}}
	p := casePrice("Studio", 0.25)
	p.BillingMode = BillingModeVideo
	ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{3}, ModelPricing: []ChannelModelPricing{p}, ModelMapping: map[string]map[string]string{PlatformCustom: {"Film": "Studio", "film": "studio"}}}
	svc := &ChannelService{}
	svc.cache.Store(populateChannelCache([]Channel{ch}, map[int64]string{3: PlatformComposite}))
	gateway := &OpenAIGatewayService{channelService: svc}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("model", "Film"))
	f, err := w.CreateFormFile("input_reference", "sample.png")
	require.NoError(t, err)
	input := []byte{0, 1, 2, 255}
	_, err = f.Write(input)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	m, b, ct, err := gateway.MapMediaRequest(t.Context(), &g.ID, "Film", buf.Bytes(), w.FormDataContentType())
	require.NoError(t, err)
	require.Equal(t, "Studio", m.MappedModel)
	_, params, err := mime.ParseMediaType(ct)
	require.NoError(t, err)
	mr := multipart.NewReader(bytes.NewReader(b), params["boundary"])
	part, err := mr.NextPart()
	require.NoError(t, err)
	data, err := io.ReadAll(part)
	require.NoError(t, err)
	require.Equal(t, "Studio", string(data))
	part, err = mr.NextPart()
	require.NoError(t, err)
	data, err = io.ReadAll(part)
	require.NoError(t, err)
	require.Equal(t, "sample.png", part.FileName())
	require.Equal(t, input, data)
	_, unchanged, typ, err := gateway.MapMediaRequest(t.Context(), &g.ID, "other", buf.Bytes(), w.FormDataContentType())
	require.NoError(t, err)
	require.Equal(t, buf.Bytes(), unchanged)
	require.Equal(t, w.FormDataContentType(), typ)
	price := svc.workbenchPrice(t.Context(), g, "Film")
	require.Equal(t, "Studio", price.id)
	require.True(t, workbenchVideoSourcesAllowModel(g, &ch, nil, "Film", price))
	require.False(t, workbenchVideoSourcesAllowModel(g, &ch, nil, "Studio", price), "routing a public alias must not bypass the group list")
}

func TestModelIDCaseMediaCatalogFallbackMatchesSettlement(t *testing.T) {
	group := Group{ID: 81, Platform: PlatformComposite, RateMultiplier: 1}
	for _, tc := range []struct{ source, configured, want string }{
		{BillingModelSourceChannelMapped, "Film", "Film"},
		{BillingModelSourceRequested, "Studio", "Studio"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			images := 2
			p := casePrice(tc.configured, 0.5)
			p.BillingMode = BillingModeVideoPerRequest
			p.MediaLimits = &MediaLimits{MaxImages: &images, MaxVideos: new(0)}
			ch := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{group.ID}, BillingModelSource: tc.source, ModelPricing: []ChannelModelPricing{p}, ModelMapping: map[string]map[string]string{PlatformCustom: {"Film": "Studio"}}}
			srv := newPlazaChannelService([]Channel{ch}, []Group{group}, nil)
			srv.cache.Store(populateChannelCache([]Channel{ch}, map[int64]string{group.ID: group.Platform}))
			plaza, err := srv.ListPlazaGroups(t.Context())
			require.NoError(t, err)
			model := plazaGroupPricingModelsByName(plaza[0])["Film"]
			require.NotNil(t, model.Pricing)
			require.Equal(t, p.PerRequestPrice, model.Pricing.PerRequestPrice)
			catalog := &GatewayService{channelService: srv}
			caps := catalog.WorkbenchMediaCapabilities(t.Context(), &group, "Film")
			require.NotNil(t, caps)
			require.Equal(t, images, *caps.MaxImages)
			require.Equal(t, new(0), caps.MaxVideos)
			require.Equal(t, caps, model.MediaCapabilities)
			gateway := &OpenAIGatewayService{resolver: NewModelPricingResolver(srv, &BillingService{})}
			mapping := srv.ResolveChannelMapping(t.Context(), group.ID, "Film")
			req := &OpenAIRecordUsageInput{APIKey: &APIKey{GroupID: &group.ID, Group: &group}, Result: &OpenAIForwardResult{Model: "Studio", UpstreamModel: "Studio"}, ChannelUsageFields: mapping.ToUsageFields("Film", "Studio")}
			card := gateway.resolveVideoPricing(t.Context(), req.APIKey, openAIUsageBillingModels(req), nil)
			require.Equal(t, tc.want, card.model)
			require.Equal(t, card.model, srv.workbenchPrice(t.Context(), &group, "Film").id)
		})
	}
}
