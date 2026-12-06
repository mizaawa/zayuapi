package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// SeedanceTaskKey keeps Ark task ownership separate from the legacy Grok and
// OpenAI-compatible video task namespaces.
func SeedanceTaskKey(id string) string { return "seedance:" + strings.TrimSpace(id) }

// ParseSeedanceRequest validates the required Ark fields while extracting only
// the text/images needed by the existing moderation and routing pipeline.
// ForwardSeedance sends the original JSON back upstream, so unknown fields and
// the complete multimodal content array are preserved.
func ParseSeedanceRequest(body []byte) (GrokMediaRequestInfo, error) {
	var info GrokMediaRequestInfo
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return info, fmt.Errorf("request body must be a JSON object")
	}
	model := gjson.GetBytes(body, "model")
	if model.Type != gjson.String || strings.TrimSpace(model.String()) == "" {
		return info, fmt.Errorf("model is required")
	}
	content := gjson.GetBytes(body, "content")
	if !content.IsArray() || len(content.Array()) == 0 {
		return info, fmt.Errorf("content must be a non-empty array")
	}
	info.Model = strings.TrimSpace(model.String())
	media := ParseGrokMediaRequest("application/json", body)
	info.DurationSeconds, info.RawDurationSeconds = media.DurationSeconds, media.RawDurationSeconds
	info.Resolution, info.ResolutionValid = media.Resolution, media.ResolutionValid
	info.N = media.N
	info.AspectRatio = strings.TrimSpace(gjson.GetBytes(body, "ratio").String()) // Ark uses ratio, not aspect_ratio.
	var texts []string
	for _, item := range content.Array() {
		switch strings.TrimSpace(item.Get("type").String()) {
		case "text":
			if text := strings.TrimSpace(item.Get("text").String()); text != "" {
				texts = append(texts, text)
			}
		case "image_url":
			if imageURL := strings.TrimSpace(item.Get("image_url.url").String()); imageURL != "" {
				info.InputImageURLs = append(info.InputImageURLs, imageURL)
			}
		case "audio_url":
			info.ReferenceAudioURLs = append(info.ReferenceAudioURLs, item.Get("audio_url.url").String())
		case "video_url":
			info.ReferenceVideoURLs = append(info.ReferenceVideoURLs, grokMediaReferenceURL(item.Get("video_url")))
			info.HasReferenceVideo = true
		}
	}
	info.Prompt = strings.Join(texts, "\n")
	return info, nil
}

func buildSeedanceURL(base string, endpoint GrokMediaEndpoint, taskID string) (string, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return "", fmt.Errorf("seedance base URL is empty")
	}
	if !strings.HasSuffix(base, "/api/v3") && !strings.HasSuffix(base, "/v3") {
		base += "/api/v3"
	}
	base += "/contents/generations/tasks"
	if endpoint != SeedanceEndpointCreate {
		taskID = strings.TrimPrefix(strings.TrimSpace(taskID), "seedance:")
		if taskID == "" || validateUpstreamPathSegment("Seedance task ID", taskID) != nil {
			return "", fmt.Errorf("invalid seedance task ID")
		}
		base += "/" + taskID
	}
	return base, nil
}

// Native Ark sends the supplied seconds without Grok's 15-second cap.
func prepareSeedanceCreate(account *Account, body []byte) (*preparedMediaRequest, error) {
	if err := validateVideoBillingFieldsForEndpoint(body, "application/json", true); err != nil {
		return nil, err
	}
	info, err := ParseSeedanceRequest(body)
	if err != nil {
		return nil, err
	}
	if info.N != 1 {
		return nil, fmt.Errorf("video creation accepts one task per request")
	}
	model := info.Model
	info.Model = account.GetMappedModel(model)
	// Ark receives the native JSON intact. Non-native aliases (seconds,
	// size, resolution_name) do not establish what the provider will render.
	info.DurationSeconds = 0
	if gjson.GetBytes(body, "duration").Exists() {
		info.DurationSeconds = max(0, info.RawDurationSeconds)
	}
	info.GrokResolution, info.ResolutionValid = normalizeVideoBillingResolution(gjson.GetBytes(body, "resolution").String())
	info.Resolution = info.GrokResolution
	body, err = sjson.SetBytes(body, "model", info.Model)
	if err != nil {
		return nil, err
	}
	return &preparedMediaRequest{body: body, contentType: "application/json", requestModel: model, upstreamModel: info.Model, info: info}, nil
}

// ForwardSeedance preserves the native Ark response and only rewrites model
// for an account-level model mapping. Async creation is buffered so the handler
// can bind the task before exposing success.
func (s *OpenAIGatewayService) ForwardSeedance(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	endpoint GrokMediaEndpoint,
	taskID string,
	body []byte,
) (*OpenAIForwardResult, error) {
	if account == nil || !endpoint.IsSeedance() {
		return nil, fmt.Errorf("seedance account and endpoint are required")
	}
	if account.Platform != PlatformOpenAI && account.Platform != PlatformCustom {
		return nil, fmt.Errorf("account platform %s is not supported for seedance", account.Platform)
	}
	if !account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilitySeedance) {
		return nil, fmt.Errorf("seedance is not enabled for this account")
	}
	baseURL := account.GetOpenAIBaseURL()
	validatedBaseURL, err := s.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	targetURL, err := buildSeedanceURL(validatedBaseURL, endpoint, taskID)
	if err != nil {
		return nil, err
	}

	method := endpoint.httpMethod()
	requestBody := []byte(nil)
	requestModel := ""
	upstreamModel := ""
	var prepared *preparedMediaRequest
	if endpoint == SeedanceEndpointCreate {
		prepared, err = prepareSeedanceCreate(account, body)
		if err != nil {
			return nil, err
		}
		requestModel, upstreamModel, requestBody = prepared.requestModel, prepared.upstreamModel, prepared.body
	}

	token, _, err := s.getRequestCredential(ctx, c, account)
	if err != nil {
		return nil, err
	}
	upstreamCtx, releaseUpstreamCtx := detachUpstreamContext(ctx)
	defer releaseUpstreamCtx()
	var bodyReader *bytes.Reader
	if endpoint == SeedanceEndpointCreate {
		bodyReader = bytes.NewReader(requestBody)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	upstreamReq, err := http.NewRequestWithContext(WithHTTPUpstreamRedirectsDisabled(upstreamCtx), method, targetURL, bodyReader)
	if err != nil {
		return nil, err
	}
	upstreamReq.Header.Set("Authorization", "Bearer "+token)
	upstreamReq.Header.Set("Accept", "application/json")
	if endpoint == SeedanceEndpointCreate {
		upstreamReq.Header.Set("Content-Type", "application/json")
	}
	account.ApplyHeaderOverrides(upstreamReq.Header)
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	started := time.Now()
	resp, err := s.httpUpstream.Do(upstreamReq, proxyURL, account.ID, account.Concurrency)
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		return nil, s.handleOpenAIUpstreamTransportError(ctx, c, account, err, false)
	}
	originalResponseBody := resp.Body
	defer func() { _ = originalResponseBody.Close() }()
	requestIDHeader := firstNonEmpty(resp.Header.Get("x-request-id"), resp.Header.Get("xai-request-id"))
	responseBody, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, fmt.Errorf("video task redirect is not allowed")
	}
	if resp.StatusCode >= 400 {
		s.writeCustomSanitizedErrorResponse(c, resp.StatusCode, resp.Header, responseBody, account)
		return nil, fmt.Errorf("seedance upstream status %d", resp.StatusCode)
	}

	resp.Header = videoTaskResponseHeaders(resp.Header)
	result := &OpenAIForwardResult{
		RequestID:       requestIDHeader,
		Model:           requestModel,
		BillingModel:    requestModel,
		UpstreamModel:   upstreamModel,
		ResponseHeaders: resp.Header.Clone(),
		Duration:        time.Since(started),
	}
	if endpoint == SeedanceEndpointCreate {
		id := strings.TrimSpace(gjson.GetBytes(responseBody, "id").String())
		// A 2xx may already represent paid work. Let the common creation
		// handler retain the hold unless the provider explicitly reports failure.
		if id != "" && validateUpstreamPathSegment("Seedance task ID", id) == nil {
			result.ResponseID = SeedanceTaskKey(id)
		}
		units := prepared.videoBillingResult()
		result.VideoCount, result.VideoDurationSeconds, result.VideoResolution, result.VideoPriceMultiplier = units.VideoCount, units.VideoDurationSeconds, units.VideoResolution, units.VideoPriceMultiplier
	} else {
		publicID := strings.TrimPrefix(strings.TrimSpace(taskID), "seedance:")
		if endpoint == SeedanceEndpointStatus || len(bytes.TrimSpace(responseBody)) > 0 {
			if err := validateVideoTaskResponse(responseBody, publicID, ""); err != nil {
				return nil, err
			}
		}
		result.ResponseID = SeedanceTaskKey(publicID)
		result.UpstreamModel = strings.TrimSpace(gjson.GetBytes(responseBody, "model").String())
		if endpoint == SeedanceEndpointStatus && ReadVideoTaskStatus(responseBody) == VideoStatusCompleted {
			result.Usage.OutputTokens = max(0, int(gjson.GetBytes(responseBody, "usage.completion_tokens").Int()))
		}
	}

	if endpoint == SeedanceEndpointCreate || endpoint == SeedanceEndpointStatus && c.GetBool("media_billing_buffer") {
		result.BufferedResponseStatus = resp.StatusCode
		result.BufferedResponseHeaders = resp.Header.Clone()
		result.BufferedResponseBody = append([]byte(nil), responseBody...)
		return result, nil
	}
	writeGrokMediaResponse(c, resp, responseBody, s.responseHeaderFilter)
	return result, nil
}
