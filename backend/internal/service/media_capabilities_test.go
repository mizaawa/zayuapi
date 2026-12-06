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
	group := &Group{ID: 3, Platform: PlatformCustom, RateMultiplier: 1, ModelPricing: []ChannelModelPricing{{Models: []string{model}, Platform: PlatformCustom, BillingMode: BillingModeVideo, PerRequestPrice: new(9.0), MediaLimits: &MediaLimits{MaxImages: new(1), MaxAudios: new(0), MaxVideos: new(1), MinSeconds: new(6), MaxSeconds: new(6), Ratios: []string{"16:9"}}, Intervals: []PricingInterval{{TierLabel: "720p", PerRequestPrice: new(0.25)}}}}}
	s := newOpenAIRecordUsageServiceForTest(&openAIRecordUsageLogRepoStub{}, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	s.resolver = NewModelPricingResolver(nil, s.billingService)
	repo := &mediaOutcomeRepository{}
	s.usageBillingRepo, s.billingCacheService = repo, nil
	ac := customVideoTestAccount()
	key := &APIKey{ID: 1, Group: group, GroupID: &group.ID}
	body := map[string]any{"model": model, "duration": 6, "resolution": "720p", "ratio": "32:18", "referenceImages": []string{"https://example.com/a.jpg"}, "referenceVideos": []string{"https://example.com/v.mp4"}}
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
	}{{"duration", 5, "at least 6 seconds"}, {"duration", 7, "at most 6 seconds"}, {"referenceVideos", []string{"https://example.com/v1", "https://example.com/v2"}, "1 reference videos"}, {"referenceAudios", []string{"https://example.com/b.mp3"}, "0 reference audios"}, {"referenceImages", []string{"https://example.com/a", "https://example.com/b"}, "1 reference images"}, {"resolution", "1080p", "720p"}, {"ratio", "9:16", "16:9"}} {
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
	group.ModelPricing[0].MediaLimits.MinSeconds = nil
	group.ModelPricing[0].MediaLimits.MaxSeconds = nil
	group.ModelPricing[0].MediaLimits.MaxVideos = new(0)
	r, err = quote(body)
	require.ErrorContains(t, err, "0 reference videos")
	require.Nil(t, r)
	delete(body, "referenceVideos")
	r, err = quote(body)
	require.NoError(t, err)
	require.Equal(t, 0.25, r.Quote.Command.BalanceCost)
	group.ModelPricing[0].MediaLimits = nil
	body["duration"] = 30
	body["referenceAudios"] = []string{"https://example.com/a"}
	body["referenceVideos"] = []string{"https://example.com/v1", "https://example.com/v2"}
	body["ratio"] = "4:3"
	_, err = quote(body)
	require.NoError(t, err)
}

func TestMediaCapabilitiesGroupIntersectionAndImageAllowlist(t *testing.T) {
	a := &ChannelModelPricing{BillingMode: BillingModeVideo, MediaLimits: &MediaLimits{MaxImages: new(3), MaxVideos: new(2), Ratios: []string{"32:18", "4:3"}}, Intervals: []PricingInterval{{TierLabel: "720p"}}}
	b := &ChannelModelPricing{BillingMode: BillingModeVideoPerRequest, MediaLimits: &MediaLimits{MaxImages: new(0), MaxVideos: new(1), Ratios: []string{"16:9"}}, Intervals: []PricingInterval{{TierLabel: "1080p"}}}
	c := effectiveMediaCapabilities(a, b)
	require.NotNil(t, c.Resolutions)
	require.Empty(t, c.Resolutions)
	require.Equal(t, []string{"32:18"}, c.Ratios)
	require.Equal(t, 0, *c.MaxImages)
	require.Equal(t, new(1), c.MaxVideos)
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

func TestMediaCapabilitiesDurationIntersection(t *testing.T) {
	group := &ChannelModelPricing{BillingMode: BillingModeVideo, MediaLimits: &MediaLimits{MinSeconds: new(7), MaxSeconds: new(12)}}
	channel := &ChannelModelPricing{BillingMode: BillingModeVideo, MediaLimits: &MediaLimits{MinSeconds: new(4), MaxSeconds: new(10)}}
	for _, c := range []*MediaCapabilities{effectiveMediaCapabilities(group, channel), effectiveMediaCapabilities(channel, group)} {
		require.Equal(t, new(7), c.MinSeconds)
		require.Equal(t, new(10), c.MaxSeconds)
		for _, seconds := range []int{0, 6, 11} {
			require.Error(t, c.validateVideo("video", &OpenAIForwardResult{VideoDurationSeconds: seconds}))
		}
		for _, seconds := range []int{7, 10} {
			require.NoError(t, c.validateVideo("video", &OpenAIForwardResult{VideoDurationSeconds: seconds}))
		}
	}
	clip := &ChannelModelPricing{BillingMode: BillingModeVideoPerRequest, Intervals: []PricingInterval{
		{TierLabel: "720p", StartSeconds: new(1), EndSeconds: new(4)},
		{TierLabel: "1080p", StartSeconds: new(5), EndSeconds: new(9)},
		{TierLabel: "1080p", StartSeconds: new(11), EndSeconds: new(15)},
	}}
	for _, c := range []*MediaCapabilities{effectiveMediaCapabilities(clip, group), effectiveMediaCapabilities(group, clip)} {
		require.Equal(t, []string{"1080p"}, c.Resolutions)
		require.Equal(t, []MediaDurationTier{{"1080p", new(7), new(9)}, {"1080p", new(11), new(12)}}, c.DurationTiers)
		require.Error(t, c.validateVideo("video", &OpenAIForwardResult{VideoResolution: "1080p", VideoDurationSeconds: 10}))
	}
}

func TestMediaCapabilitiesWireInputs(t *testing.T) {
	for _, tc := range []struct {
		protocol               string
		endpoint               GrokMediaEndpoint
		json                   string
		images, audios, videos int
		ratio                  string
	}{
		{"sora", GrokMediaEndpointVideosGenerations, `{"model":"sora-2","size":"1280x720","seconds":"4","input_reference":{"image_url":"https://example.com/a"}}`, 1, 0, 0, "16:9"},
		{"sora", GrokMediaEndpointVideosGenerations, `{"model":"sora-2","size":"1280x720","seconds":"4","input_reference":{"file_id":"fixture-image"}}`, 1, 0, 0, "16:9"},
		{"8yes", GrokMediaEndpointVideosGenerations, `{"model":"videos-mini-720p","referenceImages":["https://example.com/a"],"referenceAudios":["https://example.com/b"],"referenceVideos":["https://example.com/v1","https://example.com/v2"],"ratio":"16:9"}`, 1, 1, 2, "16:9"},
		{"", SeedanceEndpointCreate, `{"model":"ark","ratio":"4:3","content":[{"type":"image_url","image_url":{"url":"https://example.com/a"}},{"type":"audio_url","audio_url":{"url":"https://example.com/b"}},{"type":"video_url","video_url":{"url":"https://example.com/v1"}},{"type":"video_url","video_url":{"url":"https://example.com/v2"}}]}`, 1, 1, 2, "4:3"},
		{"", GrokMediaEndpointVideosGenerations, `{"model":"MiniMax-H3","ratio":"16:9","duration":5,"referenceVideos":["https://example.com/v1","https://example.com/v2"]}`, 0, 0, 2, "16:9"},
	} {
		a := customVideoTestAccount()
		a.Credentials["media_protocol"] = tc.protocol
		r, err := VideoGenerationBillingResult(WithVideoWorkbenchContext(t.Context()), a, tc.endpoint, []byte(tc.json), "application/json")
		require.NoError(t, err)
		require.Equal(t, tc.images, r.VideoReferenceImages)
		require.Equal(t, tc.audios, r.VideoReferenceAudios)
		require.Equal(t, tc.videos, r.VideoReferenceVideos)
		require.Equal(t, domain.RatioKey(tc.ratio), domain.RatioKey(r.VideoRatio))
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("model", "relay"))
	require.NoError(t, w.WriteField("ratio", "4:3"))
	for _, name := range []string{"referenceImages[]", "reference_audios[]", "referenceVideos[]", "reference_videos[1]"} {
		p, err := w.CreateFormFile(name, "ref.bin")
		require.NoError(t, err)
		_, err = p.Write([]byte("x"))
		require.NoError(t, err)
	}
	require.NoError(t, w.WriteField("referenceVideos[]", `["https://example.com/v1","https://example.com/v2"]`))
	require.NoError(t, w.Close())
	r, err := VideoGenerationBillingResult(context.Background(), customVideoTestAccount(), GrokMediaEndpointVideosGenerations, buf.Bytes(), w.FormDataContentType())
	require.NoError(t, err)
	require.Equal(t, 1, r.VideoReferenceImages)
	require.Equal(t, 1, r.VideoReferenceAudios)
	require.Equal(t, 4, r.VideoReferenceVideos)
	require.Equal(t, "4:3", r.VideoRatio)
}
