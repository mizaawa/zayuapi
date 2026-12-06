package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"
)

// MediaProtocol is explicit because retrying a creation on another endpoint can
// create a second paid task after the first provider has already accepted it.
//
// "openai" was retired: it described the same video contract as the default
// passthrough protocol, so the account picker no longer offers it. Accounts
// that still store it fall back to the default protocol instead of failing
// validation on their next edit.
func (a *Account) MediaProtocol() string {
	if a == nil {
		return ""
	}
	protocol := strings.ToLower(strings.TrimSpace(a.GetCredential("media_protocol")))
	if protocol == legacyOpenAIMediaProtocol {
		return ""
	}
	return protocol
}

const legacyOpenAIMediaProtocol = "openai"

func validMediaProtocol(protocol string) bool {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "", "sora", "8yes":
		return true
	default:
		// Stored legacy values still read back as the default protocol.
		return strings.EqualFold(strings.TrimSpace(protocol), legacyOpenAIMediaProtocol)
	}
}

func mediaProtocolValidationMessage() string {
	return "unsupported media protocol; select default, sora or 8yes in account settings"
}

func VideoPrechargeRequestInfo(ctx context.Context, account *Account, body []byte, contentType string) (GrokMediaRequestInfo, error) {
	prepared, err := prepareCompatibleMediaRequest(ctx, account, GrokMediaEndpointVideosGenerations, body, contentType)
	if err != nil {
		return GrokMediaRequestInfo{}, &MediaRequestValidationError{Err: err}
	}
	return prepared.info, nil
}

// VideoGenerationBillingResult describes the paid request, not the client's
// pre-adaptation fields. In particular a Custom account does not map its model.
func VideoGenerationBillingResult(ctx context.Context, account *Account, endpoint GrokMediaEndpoint, body []byte, contentType string) (*OpenAIForwardResult, error) {
	var prepared *preparedMediaRequest
	var err error
	if endpoint == SeedanceEndpointCreate {
		prepared, err = prepareSeedanceCreate(account, body)
	} else {
		prepared, err = prepareCompatibleMediaRequest(ctx, account, endpoint, body, contentType)
	}
	if err != nil {
		return nil, &MediaRequestValidationError{Err: err}
	}
	return prepared.videoBillingResult(), nil
}

func (p *preparedMediaRequest) videoBillingResult() *OpenAIForwardResult {
	ratio := p.info.AspectRatio
	if ratio == "" {
		ratio = strings.ReplaceAll(strings.ToLower(p.info.Size), "x", ":")
	}
	if p.soraBridge.Ratio != "" {
		ratio = p.soraBridge.Ratio
	}
	return &OpenAIForwardResult{
		Model: p.requestModel, BillingModel: p.requestModel, UpstreamModel: p.upstreamModel,
		VideoCount: p.info.N, VideoResolution: p.info.GrokResolution, VideoDurationSeconds: p.info.DurationSeconds,
		VideoRatio:           ratio,
		VideoReferenceImages: len(p.info.InputImageURLs) + len(p.info.Uploads) + p.info.ImageFileReferences,
		VideoReferenceAudios: len(p.info.ReferenceAudioURLs) + p.info.AudioUploads,
		VideoReferenceVideos: len(p.info.ReferenceVideoURLs) + p.info.VideoUploads,
		VideoPriceMultiplier: VideoReferencePriceMultiplier(p.info.Model, p.info.HasReferenceVideo),
	}
}

func normalizeSoraVideoRequestInfo(info GrokMediaRequestInfo) GrokMediaRequestInfo {
	if info.RawDurationSeconds == 0 && strings.HasPrefix(strings.ToLower(info.Model), "sora-") {
		info.RawDurationSeconds, info.DurationSeconds = 4, 4
	}
	return info
}

// Each remaining protocol rewrites the request into the shape its provider
// documents. The default protocol stays a transparent passthrough, so a relay
// keeps receiving exactly the fields its documentation describes.
func normalizeVideoProtocolBody(ctx context.Context, account *Account, body []byte) ([]byte, error) {
	protocol := account.MediaProtocol()
	if protocol == "8yes" {
		return normalizeEightYesVideoJSON(body)
	}
	if protocol != "sora" {
		return normalizeMiniMaxVideoWorkbenchBody(ctx, body)
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(body, &values); err != nil {
		// Native Sora multipart bodies remain byte-for-byte intact.
		return body, nil
	}
	readString := func(keys ...string) string {
		for _, key := range keys {
			var v string
			if json.Unmarshal(values[key], &v) == nil && v != "" {
				return v
			}
		}
		return ""
	}
	set := func(key string, value any) { values[key], _ = json.Marshal(value) }
	ratio := readString("ratio", "aspect_ratio")
	if ratio == "" {
		parts := strings.Split(readString("size"), "x")
		if len(parts) == 2 {
			w, e1 := strconv.Atoi(parts[0])
			h, e2 := strconv.Atoi(parts[1])
			if e1 == nil && e2 == nil && w > 0 && h > 0 {
				ratio = fmt.Sprintf("%d:%d", w, h)
			}
		}
	}
	if ratio == "" {
		ratio = "1:1"
	}
	for _, field := range []string{"resolution", "resolution_name"} {
		var value string
		if raw := values[field]; len(raw) > 0 && json.Unmarshal(raw, &value) != nil {
			return nil, fmt.Errorf("invalid video resolution")
		}
	}
	resolution, err := soraVideoResolution(readString("resolution"), readString("resolution_name"))
	if err != nil {
		return nil, err
	}
	delete(values, "resolution_name")
	if resolution != "" {
		set("resolution", resolution)
	}
	readSeconds := func(key string) (int, error) {
		raw := values[key]
		if len(raw) == 0 {
			return 0, nil
		}
		value := string(raw)
		if raw[0] == '"' {
			value = readString(key)
		}
		seconds, err := strconv.Atoi(value)
		if err != nil || seconds < 1 || seconds > 86400 {
			return 0, fmt.Errorf("video duration must be a positive integer no greater than 86400")
		}
		return seconds, nil
	}
	duration, err := readSeconds("duration")
	if err != nil {
		return nil, err
	}
	seconds, err := readSeconds("seconds")
	if err != nil {
		return nil, err
	}
	if duration > 0 && seconds > 0 && duration != seconds {
		return nil, fmt.Errorf("conflicting video duration and seconds")
	}
	if duration == 0 {
		duration = seconds
	}
	if duration == 0 {
		duration = VideoBillingDefaultDurationSeconds
		if protocol == "sora" && strings.HasPrefix(strings.ToLower(readString("model")), "sora-") {
			duration = 4
		}
	}
	set("seconds", strconv.Itoa(duration))
	delete(values, "duration")
	var images []string
	for _, field := range []string{"referenceImages", "reference_images", "image_refs"} {
		if raw := values[field]; len(raw) > 0 {
			var refs []string
			if err := json.Unmarshal(raw, &refs); err != nil {
				return nil, fmt.Errorf("invalid Sora reference images")
			}
			if len(images) > 0 && len(refs) > 0 {
				return nil, fmt.Errorf("conflicting Sora reference image fields")
			}
			images = append(images, refs...)
			delete(values, field)
		}
	}
	if len(images) > 1 {
		return nil, fmt.Errorf("sora supports one input reference image")
	}
	if len(images) == 1 {
		if _, exists := values["input_reference"]; exists {
			return nil, fmt.Errorf("conflicting Sora reference image fields")
		}
		set("input_reference", map[string]string{"image_url": images[0]})
	}
	for _, field := range []string{"referenceVideos", "reference_videos", "video_refs", "referenceAudios", "reference_audios", "audio_refs", "reference_audio_urls", "referenceAudioURLs"} {
		if raw := values[field]; len(raw) > 0 && string(raw) != "[]" && string(raw) != "null" {
			return nil, fmt.Errorf("sora creation does not support reference video or audio")
		}
		delete(values, field)
	}
	if readString("size") == "" && resolution != "" {
		size, err := videoProtocolPixelSize(ratio, resolution)
		if err != nil {
			return nil, err
		}
		set("size", size)
	}
	// Relay models (including Grok) accept these extensions even when size
	// is automatic. Native Sora uses only its documented pixel size.
	if strings.HasPrefix(strings.ToLower(readString("model")), "sora-") {
		if readString("size") == "" {
			size, err := videoProtocolPixelSize(ratio, "720p")
			if err != nil {
				return nil, err
			}
			set("size", size)
		}
		switch readString("size") {
		case "720x1280", "1280x720", "1024x1792", "1792x1024", "1080x1920", "1920x1080":
		default:
			return nil, fmt.Errorf("sora requires a supported landscape or portrait size")
		}
		delete(values, "resolution")
		delete(values, "aspect_ratio")
	} else {
		set("aspect_ratio", ratio)
	}
	delete(values, "ratio")
	return json.Marshal(values)
}

// JSON and native multipart inputs must agree on any explicit resolution aliases.
func soraVideoResolution(primary, alias string) (string, error) {
	var resolution string
	var auto bool
	for _, value := range []string{primary, alias} {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if strings.EqualFold(value, "auto") {
			auto = true
			continue
		}
		tier, valid := normalizeVideoBillingResolution(value)
		if !valid {
			return "", fmt.Errorf("invalid video resolution")
		}
		if resolution != "" && resolution != tier {
			return "", fmt.Errorf("conflicting video resolutions")
		}
		resolution = tier
	}
	if resolution == "" && auto {
		return "720p", nil
	}
	return resolution, nil
}

func validateSoraVideoInput(body []byte, contentType string) error {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err == nil && strings.EqualFold(mediaType, "multipart/form-data") {
		if params["boundary"] == "" {
			return fmt.Errorf("invalid video multipart request")
		}
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		aliases := map[string]string{}
		for {
			part, nextErr := reader.NextPart()
			if nextErr == io.EOF {
				_, err := soraVideoResolution(aliases["resolution"], aliases["resolution_name"])
				return err
			}
			if nextErr != nil {
				return fmt.Errorf("invalid video multipart request")
			}
			if name := part.FormName(); name == "resolution" || name == "resolution_name" {
				value, readErr := io.ReadAll(io.LimitReader(part, 65))
				_ = part.Close()
				if _, duplicate := aliases[name]; duplicate || part.FileName() != "" || readErr != nil || len(value) > 64 {
					return fmt.Errorf("invalid video resolution")
				}
				aliases[name] = string(value)
				continue
			}
			if !isSoraVideoAudioReferenceField(part.FormName()) {
				_ = part.Close()
				continue
			}
			if part.FileName() != "" {
				_ = part.Close()
				return fmt.Errorf("selected video format does not support reference audio")
			}
			value, readErr := io.ReadAll(io.LimitReader(part, 2))
			_ = part.Close()
			if readErr != nil {
				return fmt.Errorf("invalid video multipart request")
			}
			if len(bytes.TrimSpace(value)) > 0 {
				return fmt.Errorf("selected video format does not support reference audio")
			}
		}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return nil
	}
	for name, raw := range fields {
		if !isSoraVideoAudioReferenceField(name) {
			continue
		}
		value := strings.TrimSpace(string(raw))
		if value == "" || value == "null" || value == "[]" || value == `""` {
			continue
		}
		return fmt.Errorf("selected video format does not support reference audio")
	}
	return nil
}

func isSoraVideoAudioReferenceField(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "[]"))
	switch name {
	case "referenceaudios", "reference_audios", "audio_refs", "reference_audio_urls", "referenceaudiourls":
		return true
	default:
		return false
	}
}

func videoProtocolPixelSize(ratio, resolution string) (string, error) {
	parts := strings.Split(ratio, ":")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid aspect ratio")
	}
	w, e1 := strconv.Atoi(parts[0])
	h, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || w < 1 || h < 1 || w > 10000 || h > 10000 {
		return "", fmt.Errorf("invalid aspect ratio")
	}
	short := map[string]int{"480p": 480, "720p": 720, "768p": 768, "1080p": 1080, "2k": 1440, "4k": 2160}[resolution]
	if short == 0 {
		return "", fmt.Errorf("invalid resolution")
	}
	width, height := short, short
	if w > h {
		width = int(math.Round(float64(short*w)/float64(h)/2)) * 2
	} else {
		height = int(math.Round(float64(short*h)/float64(w)/2)) * 2
	}
	if width > 16384 || height > 16384 {
		return "", fmt.Errorf("video dimensions exceed provider limits")
	}
	return fmt.Sprintf("%dx%d", width, height), nil
}
