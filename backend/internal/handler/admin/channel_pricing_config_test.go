package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const emptyPricingFile = `{
  "version": 1,
  "billing_model_source": "upstream",
  "restrict_models": false,
  "apply_pricing_to_account_stats": false,
  "features_config": {},
  "group_ids": [],
  "model_mapping": {},
  "model_pricing": [],
  "account_stats_pricing_rules": []
}`
const transferURL = "/admin/channels/73/pricing-config"

type pricingConfigTestRepo struct {
	service.ChannelRepository // Unexpected calls fail; in particular PUT must not do GetByID+Update.
	channel                   *service.Channel
	submitted                 *service.Channel
	err                       error
	gets, replaces            int
}

// A real ChannelService refreshes the read cache after a committed change.
func (r *pricingConfigTestRepo) ListAll(context.Context) ([]service.Channel, error) { return nil, nil }
func (r *pricingConfigTestRepo) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	return nil, nil
}
func (r *pricingConfigTestRepo) GetByID(_ context.Context, id int64) (*service.Channel, error) {
	r.gets++
	if id != r.channel.ID {
		return nil, service.ErrChannelNotFound
	}
	return r.channel.Clone(), nil
}
func (r *pricingConfigTestRepo) ReplacePricingConfig(_ context.Context, id int64, config *service.Channel) (*service.Channel, *service.Channel, bool, error) {
	r.replaces++
	if r.err != nil {
		return nil, nil, false, r.err
	}
	if id != r.channel.ID {
		return nil, nil, false, service.ErrChannelNotFound
	}
	r.submitted = config.Clone()
	before := r.channel.Clone()
	r.channel = config.Clone()
	r.channel.ID = id
	return before, r.channel.Clone(), true, nil
}
func pricingRouter(r *pricingConfigTestRepo) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewChannelHandler(service.NewChannelService(r, nil, nil, nil), nil, nil)
	router := gin.New()
	router.GET("/admin/channels/:id/pricing-config", h.ExportPricingConfig)
	router.PUT("/admin/channels/:id/pricing-config", h.ImportPricingConfig)
	return router
}
func pricingHTTP(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

type pricingEnvelope struct {
	Code            int
	Data            json.RawMessage
	Message, Reason string
	Metadata        map[string]string
}

func pricingResponse(t *testing.T, w *httptest.ResponseRecorder, want int) pricingEnvelope {
	t.Helper()
	require.Equal(t, want, w.Code, w.Body.String())
	var e pricingEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &e))
	return e
}
func TestChannelPricingConfigHTTPRoundTrip(t *testing.T) {
	token, zero, perVideo := 0.00000125, 0.0, 2.5
	repo := &pricingConfigTestRepo{channel: &service.Channel{
		ID: 73, Name: "not portable", Status: "disabled", Description: "secret description", Features: "display-only", BillingModelSource: "channel_mapped", RestrictModels: true, ApplyPricingToAccountStats: true,
		FeaturesConfig: map[string]any{"opaque": map[string]any{"credential": "secret fixture"}, "pricing_currency": map[string]any{"composite": map[string]any{"official_cny": true, "discounted_cny": false}}, "codex_image_generation_bridge": map[string]any{"openai": false}, "web_search_emulation": map[string]any{"anthropic": true}, "bedrock_cc_compat": true},
		GroupIDs:       []int64{23}, ModelMapping: map[string]map[string]string{"composite": {"public": "legacy"}, "antigravity": {"old": "other"}},
		ModelPricing: []service.ChannelModelPricing{
			{ID: 701, ChannelID: 73, Platform: "antigravity", Models: []string{"old", "alias"}, BillingMode: service.BillingModeTokenPeak, InputPrice: &token, OutputPrice: &zero, ImageInputPrice: &token, TimeWindows: []service.TokenPriceWindow{{Start: "22:00", End: "06:00", CacheReadPrice: &zero}}},
			{ID: 702, ChannelID: 73, Platform: "custom", Models: []string{"clip"}, BillingMode: service.BillingModeVideoPerRequest, Intervals: []service.PricingInterval{{ID: 103, PricingID: 702, TierLabel: "720p", PerRequestPrice: &perVideo, SortOrder: 1}}},
		}, AccountStatsPricingRules: []service.AccountStatsPricingRule{{ID: 99, ChannelID: 73, Name: "rule display", GroupIDs: []int64{23}, AccountIDs: []int64{11}, Pricing: []service.ChannelModelPricing{{ID: 707, Platform: "", BillingMode: service.BillingModeToken, Models: []string{"legacy"}, OutputPrice: &token, Intervals: []service.PricingInterval{{ID: 246, MinTokens: 0, InputPrice: &zero}}}}}},
	}}
	router := pricingRouter(repo)
	w := pricingHTTP(router, "GET", transferURL, "")
	got := pricingResponse(t, w, 200)
	require.Zero(t, got.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	text := string(got.Data)
	for _, v := range []string{`"id":`, `"channel_id":`, `"pricing_id":`, "updated_at", "created_at", "secret", "opaque", "not portable", "display-only", "disabled"} {
		require.NotContains(t, text, v)
	}
	var doc channelPricingConfig
	require.NoError(t, json.Unmarshal(got.Data, &doc))
	require.Equal(t, 1, doc.Version)
	require.Len(t, doc.FeaturesConfig, 4)
	require.Equal(t, &token, doc.ModelPricing[0].InputPrice)
	require.Equal(t, &zero, doc.ModelPricing[0].TimeWindows[0].CacheReadPrice)
	require.Equal(t, "", doc.AccountStatsPricingRules[0].Pricing[0].Platform)
	for i := 0; i < 2; i++ {
		result := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, text), 200)
		require.JSONEq(t, `{"added":0,"modified":0,"removed":0}`, string(result.Data))
	}
	require.Equal(t, 1, repo.gets)
	require.Equal(t, 2, repo.replaces)
	require.Empty(t, repo.submitted.Name)
	require.Zero(t, repo.submitted.ID)
	require.NotContains(t, repo.submitted.FeaturesConfig, "opaque")
	require.Equal(t, &token, repo.submitted.AccountStatsPricingRules[0].Pricing[0].OutputPrice)
	// One edited price for a two-model card, one new group, and one removed mapping.
	doc.ModelPricing[0].InputPrice = &zero
	doc.GroupIDs = append(doc.GroupIDs, 24)
	delete(doc.ModelMapping, "antigravity")
	changed, err := json.Marshal(doc)
	require.NoError(t, err)
	result := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, string(changed)), 200)
	require.JSONEq(t, `{"added":1,"modified":2,"removed":1}`, string(result.Data))
}

func TestChannelPricingConfigKnownFeatureWrongTypes(t *testing.T) {
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73}}
	router := pricingRouter(repo)
	for _, tc := range []struct{ feature, path string }{
		{`{"web_search_emulation":
"bad"}`, "features_config.web_search_emulation"},
		{`{"codex_image_generation_bridge":{"openai":
"bad"}}`, "features_config.codex_image_generation_bridge.openai"},
		{`{"bedrock_cc_compat":{"anthropic":
"bad"}}`, "features_config.bedrock_cc_compat.anthropic"},
		{`{"pricing_currency":
"bad"}`, "features_config.pricing_currency"},
		{`{"pricing_currency":{"grok":
"bad"}}`, "features_config.pricing_currency.grok"},
		{`{"pricing_currency":{"composite":{"official_cny":true,"discounted_cny":
"bad"}}}`, "features_config.pricing_currency.composite.discounted_cny"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			body := strings.Replace(emptyPricingFile, "{}", tc.feature, 1)
			body = strings.ReplaceAll(body, "\n", "\r\n")
			line := 1 + strings.Count(body[:strings.Index(body, `"bad"`)], "\n")
			e := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, body), 400)
			require.Equal(t, tc.path, e.Metadata["path"])
			require.Equal(t, strconv.Itoa(line), e.Metadata["line"])
		})
	}
	require.Zero(t, repo.replaces)
}

func TestChannelPricingConfigErrorsAndBoundaries(t *testing.T) {
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73}}
	router := pricingRouter(repo)
	for _, tc := range []struct{ name, old, new, path, marker string }{
		{"version", `"version": 1`, `"version": 2`, "version", `"version"`},
		{"missing full-replace field", `"model_pricing": [],`, "", "model_pricing", "{"},
		{"identity", `"version": 1`, "\"id\": 1,\n\"version\": 1", "id", `"id"`},
		{"case variant", `"version": 1`, `"Version": 1`, "Version", `"Version"`},
		{"null bool", `"restrict_models": false`, `"restrict_models": null`, "restrict_models", "null"},
		{"duplicate escaped", `"restrict_models": false`, "\"restrict_models\": false,\n\"\\u0072estrict_models\": true", "restrict_models", `"\u0072`},
		{"id overflow", `"group_ids": []`, "\"group_ids\": [\n9223372036854775808]", "group_ids[0]", "9223372036854775808"},
		{"duplicate ref", `"group_ids": []`, "\"group_ids\": [100,\n100]", "group_ids[1]", "100]"},
		{"feature injection", `"features_config": {}`, `"features_config": {"credentials":{}}`, "features_config.credentials", `"credentials"`},
		{"deep unknown key", `"model_pricing": []`, "\"model_pricing\": [{\"intervals\":[{\n\"pricing_id\": 1}]}]", "model_pricing[0].intervals[0].pricing_id", `"pricing_id"`},
		{"deep duplicate", `"model_mapping": {}`, "\"model_mapping\": {\"custom\":{\"src\":\"a\",\n\"src\":\"b\"}}", "model_mapping.custom.src", `"src":"b"`},
		{"mapping null target", `"model_mapping": {}`, "\"model_mapping\": {\"custom\":{\"a.b\":\nnull}}", `model_mapping.custom["a.b"]`, "null"},
		{"model pattern conflict", `"model_mapping": {}`, "\"model_mapping\": {\"grok\":{\"A*\":\"x\",\n\"abc\":\"y\"}}", "model_mapping.grok.abc", `"abc"`},
		{"bad rules array", `"account_stats_pricing_rules": []`, "\"account_stats_pricing_rules\": [\nfalse]", "account_stats_pricing_rules[0]", "false]"},
		{"rule scope", `"account_stats_pricing_rules": []`, "\"account_stats_pricing_rules\": [\n{}]", "account_stats_pricing_rules[0]", "{}]"},
		{"syntax wins over unknown", `"version": 1,`, "\"bogus\": 17,\n\"version\": @,", "version", "@"},
		{"syntax wins over duplicate", `"version": 1,`, "\"version\": 1,\n\"version\":1,\n\"nested\":[\n@],", "nested[0]", "@"},
		{"trailing document", "\n}", "\n}\n{}", "$", "{}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(emptyPricingFile, tc.old, tc.new, 1)
			ix := strings.Index(body, tc.marker)
			if tc.name == "trailing document" {
				ix = strings.LastIndex(body, tc.marker)
			}
			require.GreaterOrEqual(t, ix, 0)
			e := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, body), 400)
			require.Equal(t, tc.path, e.Metadata["path"])
			require.Equal(t, strconv.Itoa(1+strings.Count(body[:ix], "\n")), e.Metadata["line"])
			if strings.HasPrefix(tc.name, "syntax") || tc.name == "trailing document" {
				require.Equal(t, "INVALID_PRICING_JSON", e.Reason)
			}
		})
	}
	require.Zero(t, repo.replaces)
	exact := emptyPricingFile + strings.Repeat(" ", (2<<20)-len(emptyPricingFile))
	pricingResponse(t, pricingHTTP(router, "PUT", transferURL, exact), 200)
	pricingResponse(t, pricingHTTP(router, "PUT", transferURL, exact+" "), 413)
	require.Equal(t, 1, repo.replaces)
	repo.err = service.ErrGroupAlreadyInChannel.WithMetadata(map[string]string{"path": "group_ids[1]"})
	bad := strings.Replace(emptyPricingFile, `"group_ids": []`, "\"group_ids\": [12,\n\n 88]", 1)
	e := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, bad), 409)
	require.Equal(t, "group_ids[1]", e.Metadata["path"])
	require.Equal(t, "9", e.Metadata["line"])
	for _, m := range []string{"GET", "PUT"} {
		pricingResponse(t, pricingHTTP(router, m, strings.Replace(transferURL, "73", "0", 1), emptyPricingFile), 400)
		repo.err = nil
		pricingResponse(t, pricingHTTP(router, m, strings.Replace(transferURL, "73", "74", 1), emptyPricingFile), 404)
	}
}

func TestChannelPricingConfigRejectsMalformedStoredFeature(t *testing.T) {
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73, FeaturesConfig: map[string]any{"pricing_currency": map[string]any{"custom": map[string]any{"official_cny": true, "discounted_cny": false, "credential": "nested secret"}}}}}
	w := pricingHTTP(pricingRouter(repo), "GET", transferURL, "")
	pricingResponse(t, w, 409)
	require.NotContains(t, w.Body.String(), "nested secret")
	require.NotContains(t, w.Body.String(), "credential")
}

func TestChannelPricingConfigStableLogicalDiff(t *testing.T) {
	card := channelModelPricingRequest{Platform: "custom", Models: []string{"x", "y"}, BillingMode: "token"}
	r1 := accountStatsPricingRuleRequest{Name: "", GroupIDs: []int64{2, 1}, Pricing: []channelModelPricingRequest{card}}
	r2 := accountStatsPricingRuleRequest{Name: "", AccountIDs: []int64{7}, Pricing: []channelModelPricingRequest{card}}
	a := channelPricingConfig{GroupIDs: []int64{1, 2}, ModelPricing: []channelModelPricingRequest{card}, AccountStatsPricingRules: []accountStatsPricingRuleRequest{r1, r2}}
	b := a
	b.GroupIDs = []int64{2, 1}
	c1, c2 := card, card
	c1.Models = []string{"y"}
	c2.Models = []string{"x"}
	b.ModelPricing = []channelModelPricingRequest{c1, c2}
	require.Equal(t, pricingConfigChanges{}, diffPricingConfigs(a, b))
	b.AccountStatsPricingRules = []accountStatsPricingRuleRequest{r2, r1}
	require.Equal(t, pricingConfigChanges{Modified: 2}, diffPricingConfigs(a, b))
	r3 := r2
	r3.AccountIDs = []int64{8}
	b.AccountStatsPricingRules = slices.Insert(slices.Clone(a.AccountStatsPricingRules), 0, r3)
	require.Equal(t, pricingConfigChanges{Added: 1}, diffPricingConfigs(a, b))
}

func TestChannelPricingConfigNestedRangeDiagnostics(t *testing.T) {
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73}}
	router := pricingRouter(repo)
	// The marker is replaced by a newline, so the offending value has its own
	// identifiable source line even when its member name is on a different line.
	for _, tc := range []struct{ name, mode, more, path string }{
		{"unknown mode", "hour", `"input_price":0`, "billing_mode"},
		{"negative", "token", `"image_input_price":@-1`, "image_input_price"},
		{"price overflow", "token", `"input_price":@1e10`, "input_price"},
		{"fraction lost by storage", "token", `"input_price":@1e-13`, "input_price"},
		{"price underflow", "token", `"output_price":@1e-999`, "output_price"},
		{"tier integer overflow", "token", `"intervals":[{"min_tokens":@2147483648,"input_price":0}]`, "intervals[0].min_tokens"},
		{"tier range", "token", `"intervals":[{"min_tokens":15,"max_tokens":@7,"output_price":0}]`, "intervals[0].max_tokens"},
		{"tier overlap", "token", `"intervals":[{"min_tokens":0,"max_tokens":9,"output_price":0},{"min_tokens":@8,"output_price":0}]`, "intervals[1].min_tokens"},
		{"no tier price", "token", `"intervals":[@{"min_tokens":0}]`, "intervals[0]"},
		{"unbounded tier not last", "token", `"intervals":[{"max_tokens":@null,"min_tokens":0,"input_price":0},{"min_tokens":7,"input_price":0}]`, "intervals[0].max_tokens"},
		{"media tier labels", "image", `"intervals":[{"min_tokens":0,"tier_label":"HD","per_request_price":1},{"min_tokens":0,"tier_label":@"hd","per_request_price":2}]`, "intervals[1].tier_label"},
		{"invalid resolution", "video_per_request", `"intervals":[{"min_tokens":0,"tier_label":@"100p","per_request_price":1}]`, "intervals[0].tier_label"},
		{"range outside video-per-request", "video", `"intervals":[{"min_tokens":0,"tier_label":"720p","per_request_price":0,"start_seconds":@1,"end_seconds":2}]`, "intervals[0].start_seconds"},
		{"duration in token peak", "token_peak", `"intervals":[{"min_tokens":0,"input_price":0,"end_seconds":@1}]`, "intervals[0].end_seconds"},
		{"omitted start", "video_per_request", `"intervals":[@{"min_tokens":0,"tier_label":"720p","per_request_price":0,"end_seconds":5}]`, "intervals[0].start_seconds"},
		{"explicit null end", "video_per_request", `"intervals":[{"min_tokens":0,"tier_label":"720p","per_request_price":0,"start_seconds":1,"end_seconds":@null}]`, "intervals[0].end_seconds"},
		{"zero start", "video_per_request", `"intervals":[{"min_tokens":0,"tier_label":"720p","per_request_price":0,"start_seconds":@0,"end_seconds":1}]`, "intervals[0].start_seconds"},
		{"end before start", "video_per_request", `"intervals":[{"min_tokens":0,"tier_label":"720p","per_request_price":0,"start_seconds":5,"end_seconds":@4}]`, "intervals[0].end_seconds"},
		{"end overflows postgres", "video_per_request", `"intervals":[{"min_tokens":0,"tier_label":"720p","per_request_price":0,"start_seconds":1,"end_seconds":@2147483648}]`, "intervals[0].end_seconds"},
		{"fractional duration", "video_per_request", `"intervals":[{"min_tokens":0,"tier_label":"720p","per_request_price":0,"start_seconds":@1.5,"end_seconds":2}]`, "intervals[0].start_seconds"},
		{"overlap reversed order", "video_per_request", `"intervals":[{"min_tokens":0,"per_request_price":0,"tier_label":"720p","start_seconds":5,"end_seconds":8},{"min_tokens":0,"per_request_price":0,"tier_label":"720P","start_seconds":@1,"end_seconds":5}]`, "intervals[1].start_seconds"},
		{"range after unbounded", "video_per_request", `"intervals":[{"min_tokens":0,"per_request_price":0,"tier_label":"720p"},{"min_tokens":0,"per_request_price":0,"tier_label":"720P","start_seconds":@1,"end_seconds":5}]`, "intervals[1].start_seconds"},
		{"unbounded after range", "video_per_request", `"intervals":[{"min_tokens":0,"per_request_price":0,"tier_label":"720p","start_seconds":1,"end_seconds":5},{"min_tokens":0,"per_request_price":0,"tier_label":@"720P"}]`, "intervals[1].tier_label"},
		{"wrong window mode", "token", `"time_windows":@[{"start":"08:00","end":"09:00","input_price":1}]`, "time_windows"},
		{"missing fallback", "token_peak", `"input_price":1,"output_price":@null`, "output_price"},
		{"bad clock", "token_peak", `"input_price":0,"output_price":0,"time_windows":[{"start":@"24:30","end":"00:30","input_price":0}]`, "time_windows[0].start"},
		{"midnight overlap", "token_peak", `"input_price":0,"output_price":0,"time_windows":[{"start":"22:00","end":"06:00","input_price":0},{"start":@"05:59","end":"07:00","input_price":0}]`, "time_windows[1].start"},
		{"weekday duplicate", "token_peak", `"input_price":0,"output_price":0,"time_windows":[{"start":"23:00","end":"02:00","weekdays":@[1,1],"input_price":0}]`, "time_windows[0].weekdays"},
		{"weekday empty", "token_peak", `"input_price":0,"output_price":0,"time_windows":[{"start":"23:00","end":"02:00","weekdays":@[],"input_price":0}]`, "time_windows[0].weekdays"},
		{"weekday null", "token_peak", `"input_price":0,"output_price":0,"time_windows":[{"start":"23:00","end":"02:00","weekdays":@null,"input_price":0}]`, "time_windows[0].weekdays"},
		{"window limit", "token_peak", `"input_price":0,"output_price":0,"time_windows":[{"start":"07:00","end":"08:00","input_price":@1001}]`, "time_windows[0].input_price"},
		{"null rule card primitive", "token", `"intervals":[{"sort_order":@null,"min_tokens":0,"input_price":0}]`, "intervals[0].sort_order"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			card := `{"platform":"custom","models":["example"],"billing_mode":"` + tc.mode + `",` + tc.more + "}"
			if tc.name == "unknown mode" {
				card = strings.Replace(card, `"hour"`, `@"hour"`, 1)
			}
			for _, rules := range []bool{false, true} {
				body := emptyPricingFile
				prefix := "model_pricing[0]."
				if rules {
					body = strings.Replace(body, `"account_stats_pricing_rules": []`, `"account_stats_pricing_rules":[{"account_ids":[3],"pricing":[`+card+`]}]`, 1)
					prefix = "account_stats_pricing_rules[0].pricing[0]."
				} else {
					body = strings.Replace(body, `"model_pricing": []`, `"model_pricing":[`+card+"]", 1)
				}
				mark := strings.IndexByte(body, '@')
				require.NotEqual(t, -1, mark)
				line := 2 + strings.Count(body[:mark], "\n")
				body = strings.Replace(body, "@", "\n", 1)
				e := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, body), 400)
				require.Equal(t, prefix+tc.path, e.Metadata["path"])
				require.Equal(t, strconv.Itoa(line), e.Metadata["line"])
			}
		})
	}
	require.Zero(t, repo.replaces)
}

func TestChannelPricingConfigRespectsDistinctPriceColumnScales(t *testing.T) {
	// Main input_price uses NUMERIC(20,12); account-stats input_price uses NUMERIC(20,10).
	const card = `{"platform":"custom","models":["m"],"billing_mode":"token","input_price":1e8}`
	r := pricingRouter(&pricingConfigTestRepo{channel: &service.Channel{ID: 73}})
	main := strings.Replace(emptyPricingFile, `"model_pricing": []`, `"model_pricing":[`+card+`]`, 1)
	e := pricingResponse(t, pricingHTTP(r, "PUT", transferURL, main), 400)
	require.Equal(t, "model_pricing[0].input_price", e.Metadata["path"])
	stats := strings.Replace(emptyPricingFile, `"account_stats_pricing_rules": []`, `"account_stats_pricing_rules":[{"account_ids":[3],"pricing":[`+card+`]}]`, 1)
	pricingResponse(t, pricingHTTP(r, "PUT", transferURL, stats), 200)
}

func TestChannelPricingConfigVideoDurationRoundTripAndDiff(t *testing.T) {
	cards := []service.ChannelModelPricing{{Platform: "custom", Models: []string{"clip"}, BillingMode: service.BillingModeVideoPerRequest, Intervals: []service.PricingInterval{
		{TierLabel: "720p", StartSeconds: new(1), EndSeconds: new(5), PerRequestPrice: new(0.0)},
		{TierLabel: "720p", StartSeconds: new(6), EndSeconds: new(6), PerRequestPrice: new(2.0)},
		{TierLabel: "1080p", PerRequestPrice: new(3.0)},
	}}}
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73, ModelPricing: cards, AccountStatsPricingRules: []service.AccountStatsPricingRule{{AccountIDs: []int64{3}, Pricing: cards}}}}
	router := pricingRouter(repo)
	exported := pricingResponse(t, pricingHTTP(router, "GET", transferURL, ""), 200)
	var doc channelPricingConfig
	require.NoError(t, json.Unmarshal(exported.Data, &doc))
	for _, card := range []channelModelPricingRequest{doc.ModelPricing[0], doc.AccountStatsPricingRules[0].Pricing[0]} {
		require.Len(t, card.Intervals, 3)
		require.Equal(t, new(1), card.Intervals[0].StartSeconds)
		require.Equal(t, new(5), card.Intervals[0].EndSeconds)
		require.Equal(t, new(6), card.Intervals[1].StartSeconds)
		require.Equal(t, new(6), card.Intervals[1].EndSeconds)
		legacy, err := json.Marshal(card.Intervals[2])
		require.NoError(t, err)
		require.NotContains(t, string(legacy), "start_seconds")
		require.NotContains(t, string(legacy), "end_seconds")
		card.Intervals[0], card.Intervals[1] = card.Intervals[1], card.Intervals[0]
	}
	put := func(want string) {
		t.Helper()
		body, err := json.Marshal(doc)
		require.NoError(t, err)
		result := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, string(body)), 200)
		require.JSONEq(t, want, string(result.Data))
	}
	put(`{"added":0,"modified":0,"removed":0}`)
	doc.ModelPricing[0].Intervals[1].StartSeconds = new(2)
	doc.AccountStatsPricingRules[0].Pricing[0].Intervals[1].EndSeconds = new(4)
	put(`{"added":0,"modified":2,"removed":0}`)
	// Ordinary admin responses use another DTO for both channel and stats tiers.
	for _, tc := range []struct {
		iv         service.PricingInterval
		start, end int
	}{
		{repo.submitted.ModelPricing[0].Intervals[1], 2, 5},
		{repo.submitted.AccountStatsPricingRules[0].Pricing[0].Intervals[1], 1, 4},
	} {
		response := intervalToResponse(tc.iv)
		require.Equal(t, &tc.start, response.StartSeconds)
		require.Equal(t, &tc.end, response.EndSeconds)
	}
	put(`{"added":0,"modified":0,"removed":0}`)
}

func TestChannelPricingConfigMediaLimitsRoundTrip(t *testing.T) {
	cards := []service.ChannelModelPricing{{Platform: "custom", Models: []string{"video"}, BillingMode: service.BillingModeVideo, PerRequestPrice: new(0.5), MediaLimits: &service.MediaLimits{MaxImages: new(0), MinSeconds: new(3), MaxSeconds: new(6), Ratios: []string{"16:9", "9:16"}}}}
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73, ModelPricing: cards, AccountStatsPricingRules: []service.AccountStatsPricingRule{{AccountIDs: []int64{3}, Pricing: cards}}}}
	router := pricingRouter(repo)
	export := pricingResponse(t, pricingHTTP(router, "GET", transferURL, ""), 200)
	require.NotContains(t, string(export.Data), "max_audios")
	require.NotContains(t, string(export.Data), "max_videos")
	var doc channelPricingConfig
	require.NoError(t, json.Unmarshal(export.Data, &doc))
	require.Equal(t, cards[0].MediaLimits, doc.ModelPricing[0].MediaLimits)
	require.Equal(t, cards[0].MediaLimits, doc.AccountStatsPricingRules[0].Pricing[0].MediaLimits)
	doc.ModelPricing[0].MediaLimits.MinSeconds = new(6)
	doc.ModelPricing[0].MediaLimits.MaxAudios = new(0)
	doc.ModelPricing[0].MediaLimits.MaxVideos = new(0)
	body, err := json.Marshal(doc)
	require.NoError(t, err)
	result := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, string(body)), 200)
	require.JSONEq(t, `{"added":0,"modified":1,"removed":0}`, string(result.Data))
	require.Equal(t, new(6), repo.submitted.ModelPricing[0].MediaLimits.MinSeconds)
	require.Equal(t, new(3), repo.submitted.AccountStatsPricingRules[0].Pricing[0].MediaLimits.MinSeconds)
	require.Equal(t, new(0), repo.submitted.ModelPricing[0].MediaLimits.MaxAudios)
	require.Nil(t, repo.submitted.AccountStatsPricingRules[0].Pricing[0].MediaLimits.MaxAudios)
	require.Equal(t, new(0), repo.submitted.ModelPricing[0].MediaLimits.MaxVideos)
	require.Nil(t, repo.submitted.AccountStatsPricingRules[0].Pricing[0].MediaLimits.MaxVideos)
	for _, invalid := range []string{"-1", "1.5", "7", "2147483648"} {
		bad := strings.Replace(string(body), `"min_seconds":6`, `"min_seconds":`+invalid, 1)
		pricingResponse(t, pricingHTTP(router, "PUT", transferURL, bad), 400)
	}
	for _, invalid := range []string{"-1", "1.5", "2147483648"} {
		bad := strings.Replace(string(body), `"max_videos":0`, `"max_videos":`+invalid, 1)
		pricingResponse(t, pricingHTTP(router, "PUT", transferURL, bad), 400)
	}
}

func TestChannelPricingConfigWeekdayDiff(t *testing.T) {
	doc := func(days ...[]int) channelPricingConfig {
		card := channelModelPricingRequest{Platform: "custom", Models: []string{"week-price"}, BillingMode: "token_peak", InputPrice: new(2e-6), OutputPrice: new(5e-6)}
		for _, d := range days {
			card.TimeWindows = append(card.TimeWindows, service.TokenPriceWindow{Start: "23:30", End: "02:15", Weekdays: d, InputPrice: new(0.)})
		}
		return channelPricingConfig{ModelPricing: []channelModelPricingRequest{card}}
	}
	require.Equal(t, pricingConfigChanges{}, diffPricingConfigs(doc(nil), doc([]int{7, 6, 5, 4, 3, 2, 1})))
	require.Equal(t, pricingConfigChanges{}, diffPricingConfigs(doc([]int{1, 7}, []int{2}), doc([]int{2}, []int{7, 1})))
	require.Equal(t, pricingConfigChanges{Modified: 1}, diffPricingConfigs(doc([]int{1, 7}), doc([]int{1, 5})))
}

func TestChannelPricingConfigCaseVariantRoundTripAndDiff(t *testing.T) {
	repo := &pricingConfigTestRepo{channel: &service.Channel{ID: 73, BillingModelSource: "requested", ModelMapping: map[string]map[string]string{"custom": {"Film": "Studio", "film": "studio"}}, ModelPricing: []service.ChannelModelPricing{
		{Platform: "custom", Models: []string{"Studio"}, BillingMode: service.BillingModeVideo, PerRequestPrice: new(0.25)},
		{Platform: "custom", Models: []string{"studio"}, BillingMode: service.BillingModeVideo, PerRequestPrice: new(0.75)},
	}}}
	router := pricingRouter(repo)
	first := pricingResponse(t, pricingHTTP(router, "GET", transferURL, ""), 200).Data
	imported := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, string(first)), 200)
	require.JSONEq(t, `{"added":0,"modified":0,"removed":0}`, string(imported.Data))
	require.JSONEq(t, string(first), string(pricingResponse(t, pricingHTTP(router, "GET", transferURL, ""), 200).Data))
	var doc channelPricingConfig
	require.NoError(t, json.Unmarshal(first, &doc))
	for i := range doc.ModelPricing {
		if doc.ModelPricing[i].Models[0] == "Studio" {
			doc.ModelPricing[i].PerRequestPrice = new(0.35)
		}
	}
	doc.ModelMapping["custom"]["Film"] = "Edited"
	body, err := json.Marshal(doc)
	require.NoError(t, err)
	edited := pricingResponse(t, pricingHTTP(router, "PUT", transferURL, string(body)), 200)
	require.JSONEq(t, `{"added":0,"modified":2,"removed":0}`, string(edited.Data))
	require.Equal(t, "studio", repo.submitted.ModelMapping["custom"]["film"])
}
