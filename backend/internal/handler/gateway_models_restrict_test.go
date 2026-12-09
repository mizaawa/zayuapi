package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func restrictedModelsChannelService(groupID int64, platform string, restrict bool, priced ...string) *service.ChannelService {
	in, out := 1e-6, 2e-6
	pricingPlatform := platform
	if platform == service.PlatformComposite {
		pricingPlatform = service.PlatformCustom
	}
	return service.NewChannelService(&openAIWSUsageHandlerChannelRepoStub{
		channels: []service.Channel{{
			ID: groupID, Name: "restricted", Status: service.StatusActive,
			GroupIDs:           []int64{groupID},
			RestrictModels:     restrict,
			BillingModelSource: service.BillingModelSourceChannelMapped,
			ModelPricing: []service.ChannelModelPricing{{
				Platform: pricingPlatform, Models: priced,
				BillingMode: service.BillingModeToken, InputPrice: &in, OutputPrice: &out,
			}},
		}},
		groupPlatforms: map[int64]string{groupID: platform},
	}, nil, nil, nil)
}

func requestGatewayModels(t *testing.T, h *GatewayHandler, groupID int64, platform, path string, config service.GroupModelsListConfig) []string {
	t.Helper()
	return requestGatewayModelsForGroup(t, h, &service.Group{ID: groupID, Platform: platform, ModelsListConfig: config}, path)
}

func requestGatewayModelsForGroup(t *testing.T, h *GatewayHandler, group *service.Group, path string) []string {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)
	groupID := group.ID
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{GroupID: &groupID, Group: group})
	h.Models(c)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var got gatewayModelsResponseForTest
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.NotNil(t, got.Data, "restricted lists are JSON arrays, never null")
	return modelIDsForTest(got.Data)
}

func TestGatewayModels_RestrictModelsListsOnlyPricedMappedModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9301)
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		groupID: {{ID: 1, Platform: service.PlatformOpenAI, Credentials: map[string]any{
			"model_mapping": map[string]any{"gpt-priced": "gpt-priced", "gpt-unpriced": "gpt-unpriced", "gpt-*": "gpt-priced"},
		}}},
	}}

	restricted := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformOpenAI, true, "gpt-priced"))
	require.Equal(t, []string{"gpt-priced"}, requestGatewayModels(t, restricted, groupID, service.PlatformOpenAI, "/v1/models", service.GroupModelsListConfig{}))

	open := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformOpenAI, false, "gpt-priced"))
	require.ElementsMatch(t, []string{"gpt-*", "gpt-priced", "gpt-unpriced"}, requestGatewayModels(t, open, groupID, service.PlatformOpenAI, "/v1/models", service.GroupModelsListConfig{}))
}

func TestGatewayModels_RestrictModelsFiltersDefaultCatalogue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9302)
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		groupID: {{ID: 1, Platform: service.PlatformGemini}},
	}}
	h := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformGemini, true, "gemini-2.5-flash"))
	require.Equal(t, []string{"gemini-2.5-flash"}, requestGatewayModels(t, h, groupID, service.PlatformGemini, "/v1/models", service.GroupModelsListConfig{}))
}

func TestGatewayModels_RestrictModelsAppliesAfterGroupCustomList(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9303)
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		groupID: {{ID: 1, Platform: service.PlatformAnthropic, Credentials: map[string]any{
			"model_mapping": map[string]any{"claude-priced": "claude-priced", "claude-unpriced": "claude-unpriced"},
		}}},
	}}
	h := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformAnthropic, true, "claude-priced"))
	got := requestGatewayModels(t, h, groupID, service.PlatformAnthropic, "/v1/models",
		service.GroupModelsListConfig{Enabled: true, Models: []string{"claude-priced", "claude-unpriced"}})
	require.Equal(t, []string{"claude-priced"}, got)
}

func TestGatewayModels_RestrictModelsKeepsCustomAliasesBilledAtPricedTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9304)
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		groupID: {{ID: 1, Platform: service.PlatformCustom, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"api_key": "test", "base_url": "https://example.invalid",
			"model_mapping": map[string]any{"client-alias": "upstream-priced", "unpriced-alias": "upstream-unpriced"},
		}}},
	}}
	h := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformComposite, true, "upstream-priced"))
	require.Equal(t, []string{"client-alias"}, requestGatewayModels(t, h, groupID, service.PlatformComposite, "/v1/models", service.GroupModelsListConfig{}))
}

func TestGatewayModels_RestrictModelsKeepsCustomGroupPricedModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9309)
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		groupID: {{ID: 1, Platform: service.PlatformCustom, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"api_key": "test", "base_url": "https://example.invalid",
			"model_mapping": map[string]any{"film-x": "film-x", "film-unpriced": "film-unpriced"},
		}}},
	}}
	in, out := 1e-6, 2e-6
	group := &service.Group{ID: groupID, Platform: service.PlatformComposite, ModelPricing: []service.ChannelModelPricing{{
		Platform: service.PlatformCustom, Models: []string{"film-x"},
		BillingMode: service.BillingModeToken, InputPrice: &in, OutputPrice: &out,
	}}}
	h := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformComposite, true, "channel-only"))
	require.Equal(t, []string{"film-x"}, requestGatewayModelsForGroup(t, h, group, "/v1/models"),
		"a model priced only on the group's own card is listed, as in the model plaza")
}

func TestGatewayModels_RestrictModelsFiltersImageWorkbench(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9305)
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		groupID: {{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Schedulable: true, Status: service.StatusActive, Credentials: map[string]any{
			"api_key": "test", "base_url": "https://example.invalid",
			"model_mapping": map[string]any{"gpt-image-priced": "gpt-image-priced", "gpt-image-unpriced": "gpt-image-unpriced"},
		}}},
	}}
	h := newGatewayModelsHandlerForTest(repo, restrictedModelsChannelService(groupID, service.PlatformOpenAI, true, "gpt-image-priced"))
	got := requestGatewayModels(t, h, groupID, service.PlatformOpenAI, "/v1/models?workbench=image", service.GroupModelsListConfig{})
	require.NotContains(t, got, "gpt-image-unpriced")
	for _, model := range got {
		require.Equal(t, "gpt-image-priced", model)
	}
}

func TestAntigravityModels_RestrictModelsListsOnlyPricedModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9306)
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{}, restrictedModelsChannelService(groupID, service.PlatformAnthropic, true, "claude-sonnet-4-5"))
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/antigravity/models", nil)
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
		GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformAnthropic},
	})
	h.AntigravityModels(c)
	require.Equal(t, http.StatusOK, rec.Code)
	var got gatewayModelsResponseForTest
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	for _, id := range modelIDsForTest(got.Data) {
		require.Equal(t, "claude-sonnet-4-5", id)
	}
}

func TestGeminiV1BetaListModels_RestrictModelsFiltersAntigravityList(t *testing.T) {
	gin.SetMode(gin.TestMode)
	groupID := int64(9307)
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{}, restrictedModelsChannelService(groupID, service.PlatformAntigravity, true, "gemini-3-pro-preview"))
	key := &service.APIKey{GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformGemini}}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/antigravity/v1beta/models", nil)
	c.Set(string(middleware2.ContextKeyAPIKey), key)
	middleware2.ForcePlatform(service.PlatformAntigravity)(c)
	h.GeminiV1BetaListModels(c)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list.Models, 1)
	require.Equal(t, "models/gemini-3-pro-preview", list.Models[0].Name)

	rec = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/antigravity/v1beta/models/gemini-3-pro-image", nil)
	c.Params = gin.Params{{Key: "model", Value: "gemini-3-pro-image"}}
	c.Set(string(middleware2.ContextKeyAPIKey), key)
	middleware2.ForcePlatform(service.PlatformAntigravity)(c)
	h.GeminiV1BetaGetModel(c)
	require.Equal(t, http.StatusNotFound, rec.Code, "an unpriced model is not discoverable by name either")
}

func TestFilterGeminiModelsListBodyKeepsMetadataAndPaging(t *testing.T) {
	groupID := int64(9308)
	svc := service.NewGatewayService(nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, restrictedModelsChannelService(groupID, service.PlatformGemini, true, "gemini-priced"), nil, nil, nil, nil,
	)
	restriction := svc.ModelListRestriction(httptest.NewRequest(http.MethodGet, "/", nil).Context(), &groupID, nil)
	require.True(t, restriction.Active())

	body, err := filterGeminiModelsListBody([]byte(`{"models":[{"name":"models/gemini-priced","inputTokenLimit":7},{"name":"models/gemini-unpriced"}],"nextPageToken":"p2"}`), restriction)
	require.NoError(t, err)
	require.JSONEq(t, `{"models":[{"name":"models/gemini-priced","inputTokenLimit":7}],"nextPageToken":"p2"}`, string(body))

	body, err = filterGeminiModelsListBody([]byte(`{}`), restriction)
	require.NoError(t, err)
	require.JSONEq(t, `{"models":[]}`, string(body))

	_, err = filterGeminiModelsListBody([]byte(`<html>`), restriction)
	require.Error(t, err)
	_, err = filterGeminiModelsListBody([]byte(`null`), restriction)
	require.Error(t, err, "a null body is refused, not a nil-map panic")
}

func TestCodexModels_RestrictModelsFiltersManifest(t *testing.T) {
	handler, upstream, groupID := newCodexModelsFailoverTestHandler(http.StatusOK)
	upstream.firstBody = `{"models":[{"slug":"gpt-priced"},{"slug":"gpt-unpriced"}]}`
	restricted := restrictedModelsChannelService(groupID, service.PlatformOpenAI, true, "gpt-priced")
	handler.gatewayService = service.NewOpenAIGatewayService(
		codexModelsFailoverAccountRepo{accounts: codexModelsRestrictTestAccounts()},
		nil, nil, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple}, nil, nil, nil, nil, nil,
		upstream,
		nil, nil, nil, nil, restricted, nil, nil, nil,
	)

	recorder := performCodexModelsRequest(t, handler, groupID)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.JSONEq(t, `{"models":[{"slug":"gpt-priced"}]}`, recorder.Body.String())
	etag := recorder.Header().Get("ETag")
	require.NotEmpty(t, etag)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/models?client_version=0.144.0", nil)
	c.Request.Header.Set("If-None-Match", etag)
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
		GroupID: &groupID, Group: &service.Group{ID: groupID, Platform: service.PlatformOpenAI},
	})
	handler.CodexModels(c)
	// c.Status only stages the code; gin flushes it after the handler returns.
	require.Equal(t, http.StatusNotModified, c.Writer.Status())
	require.Equal(t, etag, rec.Header().Get("ETag"))
	require.Empty(t, rec.Body.String())
}

func codexModelsRestrictTestAccounts() []service.Account {
	return []service.Account{{
		ID: 1, Name: "upstream-1", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Status: service.StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{"api_key": "sk-1", "base_url": "https://upstream-1.example/v1"},
	}}
}
