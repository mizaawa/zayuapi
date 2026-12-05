//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"mime/multipart"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestMediaCapabilitiesEnforcedBeforeReservation(t *testing.T) {
	ctx := context.Background()
	const model = "test-video"
	group := &Group{ID: 3, Platform: PlatformCustom, RateMultiplier: 1, ModelPricing: []ChannelModelPricing{{Models: []string{model}, Platform: PlatformCustom, BillingMode: BillingModeVideo, PerRequestPrice: new(9.0), MediaLimits: &MediaLimits{MaxImages: new(1), MaxAudios: new(0), MaxSeconds: new(6), Ratios: []string{"16:9"}}, Intervals: []PricingInterval{{TierLabel: "720p", PerRequestPrice: new(0.25)}}}}}
	s := newOpenAIRecordUsageServiceForTest(&openAIRecordUsageLogRepoStub{}, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	s.resolver = NewModelPricingResolver(nil, s.billingService)
	repo := &mediaOutcomeRepository{}
	s.usageBillingRepo, s.billingCacheService = repo, nil
	ac := customVideoTestAccount()
	key := &APIKey{ID: 1, Group: group, GroupID: &group.ID}
	body := map[string]any{"model": model, "duration": 6, "resolution": "720p", "ratio": "32:18", "referenceImages": []string{"https://example.com/a.jpg"}}
	quote := func(fields map[string]any) (*MediaBillingReservation, error) {
		raw, err := json.Marshal(fields)
		require.NoError(t, err)
		units, err := VideoGenerationBillingResult(ctx, ac, GrokMediaEndpointVideosGenerations, raw, "application/json")
		require.NoError(t, err)
		return s.PrechargeMedia(ctx, &OpenAIRecordUsageInput{Result: units, APIKey: key, Account: ac, User: &User{ID: 2}})
	}
	for _, tc := range []struct {
		field  string
		bad    any
		reason string
	}{{"duration", 7, "6 seconds"}, {"referenceAudios", []string{"https://example.com/b.mp3"}, "0 reference audios"}, {"referenceImages", []string{"https://example.com/a", "https://example.com/b"}, "1 reference images"}, {"resolution", "1080p", "720p"}, {"ratio", "9:16", "16:9"}} {
		candidate := maps.Clone(body)
		candidate[tc.field] = tc.bad
		r, err := quote(candidate)
		require.ErrorContains(t, err, tc.reason)
		require.Nil(t, r)
		require.Nil(t, repo.reserved)
	}
	r, err := quote(body)
	require.NoError(t, err)
	require.Equal(t, 1.5, r.Quote.Command.BalanceCost)
	group.ModelPricing[0].BillingMode = BillingModeVideoPerRequest
	group.ModelPricing[0].MediaLimits.MaxSeconds = nil
	r, err = quote(body)
	require.NoError(t, err)
	require.Equal(t, 0.25, r.Quote.Command.BalanceCost)
	group.ModelPricing[0].MediaLimits = nil
	body["duration"] = 30
	body["referenceAudios"] = []string{"https://example.com/a"}
	body["ratio"] = "4:3"
	_, err = quote(body)
	require.NoError(t, err)
}

func TestMediaCapabilitiesGroupIntersectionAndImageAllowlist(t *testing.T) {
	a := &ChannelModelPricing{BillingMode: BillingModeVideo, MediaLimits: &MediaLimits{MaxImages: new(3), Ratios: []string{"32:18", "4:3"}}, Intervals: []PricingInterval{{TierLabel: "720p"}}}
	b := &ChannelModelPricing{BillingMode: BillingModeVideoPerRequest, MediaLimits: &MediaLimits{MaxImages: new(0), Ratios: []string{"16:9"}}, Intervals: []PricingInterval{{TierLabel: "1080p"}}}
	c := effectiveMediaCapabilities(a, b)
	require.NotNil(t, c.Resolutions)
	require.Empty(t, c.Resolutions)
	require.Equal(t, []string{"32:18"}, c.Ratios)
	require.Equal(t, 0, *c.MaxImages)
	group := &Group{ID: 7, ModelPricing: []ChannelModelPricing{{Models: []string{"gpt-image-2"}, BillingMode: BillingModeImage, PerRequestPrice: new(0.1), Intervals: []PricingInterval{{TierLabel: "1K", PerRequestPrice: new(0.5)}}}}}
	s := newOpenAIRecordUsageServiceForTest(&openAIRecordUsageLogRepoStub{}, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	s.resolver = NewModelPricingResolver(nil, s.billingService)
	key := &APIKey{Group: group}
	models := []string{"gpt-image-2"}
	for _, size := range []string{"2K", "3840x2160", "auto", ""} {
		require.ErrorContains(t, s.validateImageResolution(context.Background(), key, models, size), "1K")
	}
	require.NoError(t, s.validateImageResolution(context.Background(), key, models, "1024x1024"))
	group.ModelPricing[0].Intervals = nil
	require.NoError(t, s.validateImageResolution(context.Background(), key, models, "auto"))
}

func TestMediaCapabilitiesWireInputs(t *testing.T) {
	for _, tc := range []struct {
		protocol       string
		endpoint       GrokMediaEndpoint
		json           string
		images, audios int
		ratio          string
	}{
		{"sora", GrokMediaEndpointVideosGenerations, `{"model":"sora-2","size":"1280x720","seconds":"4","input_reference":{"image_url":"https://example.com/a"}}`, 1, 0, "16:9"},
		{"sora", GrokMediaEndpointVideosGenerations, `{"model":"sora-2","size":"1280x720","seconds":"4","input_reference":{"file_id":"fixture-image"}}`, 1, 0, "16:9"},
		{"8yes", GrokMediaEndpointVideosGenerations, `{"model":"videos-mini-720p","referenceImages":["https://example.com/a"],"referenceAudios":["https://example.com/b"],"ratio":"16:9"}`, 1, 1, "16:9"},
		{"", SeedanceEndpointCreate, `{"model":"ark","ratio":"4:3","content":[{"type":"image_url","image_url":{"url":"https://example.com/a"}},{"type":"audio_url","audio_url":{"url":"https://example.com/b"}}]}`, 1, 1, "4:3"},
	} {
		a := customVideoTestAccount()
		a.Credentials["media_protocol"] = tc.protocol
		r, err := VideoGenerationBillingResult(context.Background(), a, tc.endpoint, []byte(tc.json), "application/json")
		require.NoError(t, err)
		require.Equal(t, tc.images, r.VideoReferenceImages)
		require.Equal(t, tc.audios, r.VideoReferenceAudios)
		require.Equal(t, domain.RatioKey(tc.ratio), domain.RatioKey(r.VideoRatio))
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("model", "relay"))
	require.NoError(t, w.WriteField("ratio", "4:3"))
	for _, name := range []string{"referenceImages[]", "reference_audios[]"} {
		p, err := w.CreateFormFile(name, "ref.bin")
		require.NoError(t, err)
		_, err = p.Write([]byte("x"))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	r, err := VideoGenerationBillingResult(context.Background(), customVideoTestAccount(), GrokMediaEndpointVideosGenerations, buf.Bytes(), w.FormDataContentType())
	require.NoError(t, err)
	require.Equal(t, 1, r.VideoReferenceImages)
	require.Equal(t, 1, r.VideoReferenceAudios)
	require.Equal(t, "4:3", r.VideoRatio)
}
