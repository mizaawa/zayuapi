package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/tidwall/gjson"
)

// The quote and the forwarder both validate the original wire fields before any
// protocol adapter can collapse duplicates or rewrite the provider's payload.
func validateVideoBillingFields(body []byte, contentType string) error {
	return validateVideoBillingFieldsForEndpoint(body, contentType, false)
}

func validateVideoBillingFieldsForEndpoint(body []byte, contentType string, seedance bool) error {
	fields := make(videoBillingFields)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "multipart/") {
		if err := fields.readMultipart(body, contentType); err != nil {
			return err
		}
	} else if err := fields.readJSON(body); err != nil {
		return err
	}
	parsed := make(map[string]int)
	for _, name := range []string{"duration", "seconds", "n"} {
		value, present := fields[name]
		if !present {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if seedance && name == "duration" && err == nil && n == -1 {
			if _, alias := fields["seconds"]; alias {
				return fmt.Errorf("conflicting video duration and seconds")
			}
			continue // Ark auto duration is not a known clip length.
		}
		if err != nil || n < 1 || n > 86400 {
			return fmt.Errorf("video %s must be a positive whole number within its allowed range", name)
		}
		parsed[name] = n
	}
	if duration, seconds := parsed["duration"], parsed["seconds"]; duration > 0 && seconds > 0 && duration != seconds {
		return fmt.Errorf("conflicting video duration and seconds")
	}
	// Compare explicit tiers, not model suffixes, automatic defaults or
	// provider-specific labels. Legacy adapters still resolve those themselves.
	if a, b := fields["ratio"], fields["aspect_ratio"]; a != "" && b != "" && a != b && (domain.RatioKey(a) == "" || domain.RatioKey(a) != domain.RatioKey(b)) {
		return fmt.Errorf("conflicting video aspect ratios")
	}
	var resolution string
	for _, name := range []string{"resolution", "resolution_name", "size"} {
		if tier, ok := normalizeVideoBillingResolution(fields[name]); ok {
			if resolution != "" && resolution != tier {
				return fmt.Errorf("conflicting video resolutions")
			}
			resolution = tier
		}
	}
	return nil
}

type videoBillingFields map[string]string

// Only these top-level scalar names are reserved. Keep vendor metadata and
// repeated reference uploads out of the seen set. Do not normalize wire names:
// an adapter or provider may fold case, trim a name, or unpack form brackets.
func (fields videoBillingFields) claim(name string) (bool, error) {
	base, _, _ := strings.Cut(name, "[")
	base = strings.TrimSpace(base)
	for _, key := range [...]string{"model", "n", "duration", "seconds", "resolution", "resolution_name", "size", "ratio", "aspect_ratio"} {
		if strings.EqualFold(base, key) {
			if _, duplicate := fields[key]; name != key || duplicate {
				return false, fmt.Errorf("video %s must be a unique scalar", key)
			}
			fields[key] = ""
			return true, nil
		}
	}
	return false, nil
}

func (fields videoBillingFields) readJSON(body []byte) error {
	if !json.Valid(body) {
		return fmt.Errorf("invalid video request object")
	}
	object := gjson.ParseBytes(body)
	if !object.IsObject() {
		return fmt.Errorf("invalid video request object")
	}
	// Iterate members (including escaped key names), not a last-value-wins map.
	var err error
	object.ForEach(func(key, value gjson.Result) bool {
		name := key.Str
		var paid bool
		if paid, err = fields.claim(name); err != nil || !paid {
			return err == nil
		}
		if value.Type == gjson.String {
			fields[name] = value.Str
			return true
		}
		if value.Type == gjson.Number {
			switch name {
			case "n", "duration", "seconds":
				fields[name] = value.Raw // Do not round floats/exponents to integer strings.
				return true
			case "resolution", "resolution_name", "size":
				if _, ok := normalizeVideoBillingResolution(value.Raw); ok {
					fields[name] = value.Raw // Legacy numeric resolution shorthand.
					return true
				}
			}
		}
		err = fmt.Errorf("invalid video %s scalar", name)
		return false
	})
	return err
}

func (fields videoBillingFields) readMultipart(body []byte, contentType string) error {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return fmt.Errorf("invalid video multipart request")
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			return nil
		}
		if err != nil || len(part.Header["Content-Disposition"]) != 1 {
			return fmt.Errorf("invalid video multipart request")
		}
		disposition, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil || disposition != "form-data" || params["name"] == "" {
			return fmt.Errorf("invalid video multipart field")
		}
		name := params["name"]
		paid, err := fields.claim(name)
		if err != nil {
			return err
		}
		if !paid {
			continue // NextRawPart drains this part without buffering the upload.
		}
		// FileName() conflates filename="" with no filename. Neither a file nor
		// a transfer-encoded value has a portable scalar interpretation.
		if _, file := params["filename"]; file {
			return fmt.Errorf("video %s must be a unique scalar", name)
		}
		switch strings.ToLower(part.Header.Get("Content-Transfer-Encoding")) {
		case "", "7bit", "8bit", "binary":
		default:
			return fmt.Errorf("invalid video %s encoding", name)
		}
		if name == "model" {
			// Their contents are adapter-specific; just rule out truncation by the media reader.
			n, err := io.Copy(io.Discard, io.LimitReader(part, openAIImageMaxUploadPartSize+1))
			if err != nil || n > openAIImageMaxUploadPartSize {
				return fmt.Errorf("invalid video %s", name)
			}
			continue
		}
		value, err := io.ReadAll(io.LimitReader(part, 65))
		if err != nil || len(value) > 64 {
			return fmt.Errorf("invalid video %s", name)
		}
		fields[name] = string(value)
	}
}
