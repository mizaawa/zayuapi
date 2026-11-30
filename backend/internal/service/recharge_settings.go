package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	// RechargeEntryMaxChannels bounds how many third-party recharge channels an
	// administrator may publish. The limit keeps the public settings payload and
	// the user page small enough to render on phones.
	RechargeEntryMaxChannels = 50
	// RechargeEntryAnnouncementMaxRunes bounds the Markdown announcement.
	RechargeEntryAnnouncementMaxRunes = 12000

	rechargeEntryNameMaxRunes        = 80
	rechargeEntryDescriptionMaxRunes = 500
	rechargeEntryURLMaxRunes         = 2048
	// rechargeEntryIconMaxRunes bounds the optional channel icon, which is either
	// a short http(s) URL or an inline data URL produced by the admin image
	// picker. The cap keeps the public settings payload small on phones.
	rechargeEntryIconMaxRunes = 96 * 1024
)

// rechargeEntryIconMIMETypes lists the inline image formats the admin picker may
// hand back. Anything else is rejected so an icon can never smuggle a
// non-image payload into the page.
var rechargeEntryIconMIMETypes = map[string]struct{}{
	"png":     {},
	"jpeg":    {},
	"jpg":     {},
	"gif":     {},
	"webp":    {},
	"avif":    {},
	"svg+xml": {},
}

// RechargeChannel is one third-party recharge channel published on the
// user-facing recharge entry page. Description and Icon are optional; Icon
// wins over the site favicon and the name monogram when present.
type RechargeChannel struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
}

// NormalizeRechargeChannels trims and validates administrator-provided channel
// entries. Fully empty rows are dropped so an accidentally added blank block
// never reaches the store, and every remaining row must carry a usable name and
// an http(s) URL.
func NormalizeRechargeChannels(channels []RechargeChannel) ([]RechargeChannel, error) {
	normalized := make([]RechargeChannel, 0, len(channels))
	for index, channel := range channels {
		channel.Name = strings.TrimSpace(channel.Name)
		channel.URL = strings.TrimSpace(channel.URL)
		channel.Description = strings.TrimSpace(channel.Description)
		channel.Icon = strings.TrimSpace(channel.Icon)
		if channel.Name == "" && channel.URL == "" && channel.Description == "" && channel.Icon == "" {
			continue
		}
		if channel.Name == "" {
			return nil, infraerrors.BadRequest(
				"INVALID_RECHARGE_CHANNEL",
				fmt.Sprintf("recharge channel %d: name is required", index+1),
			)
		}
		if utf8.RuneCountInString(channel.Name) > rechargeEntryNameMaxRunes {
			return nil, infraerrors.BadRequest(
				"INVALID_RECHARGE_CHANNEL",
				fmt.Sprintf("recharge channel %d: name is too long (max %d characters)", index+1, rechargeEntryNameMaxRunes),
			)
		}
		if channel.URL == "" {
			return nil, infraerrors.BadRequest(
				"INVALID_RECHARGE_CHANNEL",
				fmt.Sprintf("recharge channel %d: URL is required", index+1),
			)
		}
		if utf8.RuneCountInString(channel.URL) > rechargeEntryURLMaxRunes {
			return nil, infraerrors.BadRequest(
				"INVALID_RECHARGE_CHANNEL",
				fmt.Sprintf("recharge channel %d: URL is too long (max %d characters)", index+1, rechargeEntryURLMaxRunes),
			)
		}
		if !isValidRechargeURL(channel.URL) {
			return nil, infraerrors.BadRequest(
				"INVALID_RECHARGE_CHANNEL",
				fmt.Sprintf("recharge channel %d: URL must be an absolute http(s) URL", index+1),
			)
		}
		if utf8.RuneCountInString(channel.Description) > rechargeEntryDescriptionMaxRunes {
			return nil, infraerrors.BadRequest(
				"INVALID_RECHARGE_CHANNEL",
				fmt.Sprintf("recharge channel %d: description is too long (max %d characters)", index+1, rechargeEntryDescriptionMaxRunes),
			)
		}
		if channel.Icon != "" {
			if utf8.RuneCountInString(channel.Icon) > rechargeEntryIconMaxRunes {
				return nil, infraerrors.BadRequest(
					"INVALID_RECHARGE_CHANNEL",
					fmt.Sprintf("recharge channel %d: icon is too large (max %d characters)", index+1, rechargeEntryIconMaxRunes),
				)
			}
			if !isValidRechargeIcon(channel.Icon) {
				return nil, infraerrors.BadRequest(
					"INVALID_RECHARGE_CHANNEL",
					fmt.Sprintf("recharge channel %d: icon must be an absolute http(s) URL or an uploaded image", index+1),
				)
			}
		}
		normalized = append(normalized, channel)
	}
	if len(normalized) > RechargeEntryMaxChannels {
		return nil, infraerrors.BadRequest(
			"INVALID_RECHARGE_CHANNEL",
			fmt.Sprintf("at most %d recharge channels are allowed", RechargeEntryMaxChannels),
		)
	}
	return normalized, nil
}

// ParseRechargeChannels reads the persisted JSON array. Corrupt or legacy data
// degrades to an empty list instead of breaking every settings read.
func ParseRechargeChannels(raw string) []RechargeChannel {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || raw == "[]" {
		return []RechargeChannel{}
	}
	var channels []RechargeChannel
	if err := json.Unmarshal([]byte(raw), &channels); err != nil {
		return []RechargeChannel{}
	}
	if channels == nil {
		return []RechargeChannel{}
	}
	return channels
}

// MarshalRechargeChannels validates then serializes the channel list.
func MarshalRechargeChannels(channels []RechargeChannel) (string, error) {
	normalized, err := NormalizeRechargeChannels(channels)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal recharge channels: %w", err)
	}
	return string(payload), nil
}

func isValidRechargeURL(raw string) bool {
	if strings.ContainsAny(raw, "\r\n\t") {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return parsed.Host != ""
}

// isValidRechargeIcon accepts either an absolute http(s) URL or an inline
// data:image/<type>;base64 payload. Only image media types the admin picker can
// produce are allowed, so the value stays harmless when rendered in an <img>.
func isValidRechargeIcon(raw string) bool {
	if strings.ContainsAny(raw, "\r\n\t") {
		return false
	}
	if !strings.HasPrefix(raw, "data:") {
		return isValidRechargeURL(raw)
	}
	media, payload, ok := strings.Cut(strings.TrimPrefix(raw, "data:image/"), ";base64,")
	if !ok || payload == "" {
		return false
	}
	if _, allowed := rechargeEntryIconMIMETypes[media]; !allowed {
		return false
	}
	return true
}
