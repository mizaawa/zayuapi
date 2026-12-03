package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Parsers must agree on the paid model and parameters before any reservation.
func mediaRequestFieldsUnambiguous(contentType string, body []byte) bool {
	seen := map[string]struct{}{}
	remember := func(name string) bool {
		lower := strings.ToLower(name)
		switch lower {
		case "model", "n", "size", "resolution", "resolution_name", "duration", "seconds", "ratio", "aspect_ratio", "quality", "response_format":
			name = lower
		}
		if _, duplicate := seen[name]; duplicate {
			return false
		}
		seen[name] = struct{}{}
		return true
	}
	if strings.HasPrefix(strings.ToLower(contentType), "multipart/") {
		_, params, err := mime.ParseMediaType(contentType)
		if err != nil || params["boundary"] == "" {
			return false
		}
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				return true
			}
			if err != nil {
				return false
			}
			name := part.FormName()
			paidScalar := false
			switch strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "[]")) {
			case "model", "n", "size", "resolution", "resolution_name", "duration", "seconds", "ratio", "aspect_ratio", "quality", "response_format":
				paidScalar = true
			}
			// Paid fields cannot be files or array aliases that parsers interpret differently.
			if paidScalar && (part.FileName() != "" || name != strings.TrimSpace(name) || strings.HasSuffix(name, "[]")) {
				_ = part.Close()
				return false
			}
			repeatedReference := false
			switch strings.TrimSuffix(name, "[]") {
			case "referenceImages", "reference_images", "image_refs", "referenceVideos", "reference_videos", "video_refs", "referenceAudios", "reference_audios", "audio_refs", "reference_audio_urls", "referenceAudioURLs":
				repeatedReference = true
			}
			if part.FileName() == "" && !repeatedReference && !remember(name) {
				_ = part.Close()
				return false
			}
			if err := part.Close(); err != nil {
				return false
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return false
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || !remember(name) || !consumeUniqueJSONValue(decoder) {
			return false
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return false
	}
	_, err = decoder.Token()
	return err == io.EOF
}

func (h *OpenAIGatewayHandler) prechargeVideo(c *gin.Context, key *service.APIKey, subscription *service.UserSubscription, account *service.Account, requestModel string, mapping service.ChannelMappingResult, body []byte, result *service.OpenAIForwardResult) error {
	if existing := mediaPrecharge(c); existing != nil {
		if existing.Quote.Command.AccountID == account.ID {
			// A queued job must still produce the clip for which admission was paid,
			// even if an account's protocol or mapping changed while it waited.
			if existing.VideoClipQuoteLocked {
				u := existing.Quote.Usage
				if u.Model != result.Model || valueOrEmpty(u.VideoResolution) != result.VideoResolution || u.VideoDurationSeconds == nil || *u.VideoDurationSeconds != result.VideoDurationSeconds || valueOrEmpty(u.UpstreamModel) != result.UpstreamModel || u.VideoCount != result.VideoCount {
					return &service.MediaRequestValidationError{Err: errors.New("video parameters no longer match the prepaid clip")}
				}
			}
			return nil
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 15*time.Second)
		defer cancel()
		if err := h.gatewayService.RefundMedia(ctx, existing.ID); err != nil {
			return err
		}
		c.Set(mediaPrechargeContextKey, nil)
	}
	reservation, err := h.gatewayService.PrechargeMedia(c.Request.Context(), &service.OpenAIRecordUsageInput{
		WorkbenchKind: c.GetString(workbenchPrechargeKindContextKey),
		Result:        result, APIKey: key, User: key.User, Account: account, Subscription: subscription,
		InboundEndpoint: GetInboundEndpoint(c), UpstreamEndpoint: GetUpstreamEndpoint(c, account.Platform),
		RequestPayloadHash: service.HashUsageRequestPayload(body), APIKeyService: h.apiKeyService,
		QuotaPlatform:      service.QuotaPlatform(c.Request.Context(), key),
		ChannelUsageFields: clientRequestedUsageFields(c, mapping, requestModel, result.UpstreamModel),
	})
	if err == nil && reservation != nil {
		c.Set(mediaPrechargeContextKey, reservation)
	}
	return err
}

func valueOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
