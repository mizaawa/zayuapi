package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// VideoTaskStatus is the lifecycle reported for a single upstream task. A
// missing status can still describe a URL-only envelope from a content endpoint.
// An unrecognized or contradictory status must not authorize delivery or billing.
type VideoTaskStatus string

const (
	videoStatusMissing   VideoTaskStatus = ""
	videoStatusUnknown   VideoTaskStatus = "unknown"
	videoStatusQueued    VideoTaskStatus = "queued"
	videoStatusRunning   VideoTaskStatus = "in_progress"
	VideoStatusCompleted VideoTaskStatus = "completed"
	VideoStatusFailed    VideoTaskStatus = "failed"
)

func parseVideoStatus(value string) VideoTaskStatus {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "queued", "pending", "waiting", "submitted", "created":
		return videoStatusQueued
	case "in_progress", "processing", "running", "generating", "started":
		return videoStatusRunning
	case "completed", "succeeded", "success", "done", "finished":
		return VideoStatusCompleted
	case "failed", "failure", "fail", "error", "cancelled", "canceled", "expired":
		return VideoStatusFailed
	default:
		return videoStatusUnknown
	}
}

// ReadVideoTaskStatus is shared by the wire adapter, client and background
// settlement, workbench, and content lookup. Failure wins; otherwise wait if
// any envelope is unknown or still in progress, even alongside a success.
func ReadVideoTaskStatus(body []byte) VideoTaskStatus {
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return videoStatusUnknown
	}
	state := videoStatusMissing
	for _, path := range []string{"status", "data.status", "video.status", "state", "data.state", "video.state", "data.0.status", "data.0.state"} {
		value := gjson.GetBytes(body, path)
		if !value.Exists() {
			continue
		}
		switch status := parseVideoStatus(value.String()); status {
		case VideoStatusFailed:
			return VideoStatusFailed
		case videoStatusUnknown:
			state = status
		case videoStatusRunning:
			if state != videoStatusUnknown {
				state = status
			}
		case videoStatusQueued:
			if state != videoStatusUnknown && state != videoStatusRunning {
				state = status
			}
		case VideoStatusCompleted:
			if state == videoStatusMissing {
				state = status
			}
		}
	}
	return state
}

func GrokMediaVideoStatusFailed(body []byte) bool {
	return ReadVideoTaskStatus(body) == VideoStatusFailed
}

// Task identifiers are case-sensitive. Prefer public IDs over trace/private
// aliases exactly as on creation. Within the authoritative family all echoed
// IDs must agree. A provider polling its bound URL need not echo an ID at all.
func validateVideoTaskResponse(body []byte, expected, protocol string) error {
	if expected == "" || !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return errors.New("video upstream returned invalid task JSON")
	}
	for _, key := range []string{"id", "request_id", "task_id"} {
		present := false
		for _, prefix := range []string{"", "data.", "video.", "data.0."} {
			v := gjson.GetBytes(body, prefix+key)
			if !v.Exists() {
				continue
			}
			// 8yes never publishes a pollable identifier in these aliases.
			if protocol == "8yes" && key != "id" {
				return errors.New("video upstream did not confirm the public task ID")
			}
			if (v.Type != gjson.String && v.Type != gjson.Number) || strings.TrimSpace(v.String()) != expected {
				return errors.New("video upstream returned a different task ID")
			}
			present = true
		}
		if present {
			return nil
		}
	}
	return nil
}

// A task response is private JSON, regardless of an upstream proxy's MIME or
// cache defaults. Drop entity headers for the original (possibly bridged) body.
func videoTaskResponseHeaders(src http.Header) http.Header {
	headers := src.Clone()
	if headers == nil {
		headers = make(http.Header)
	}
	headers.Set("Content-Type", "application/json")
	headers.Set("Cache-Control", "private, no-store")
	for _, name := range []string{"Content-Length", "Content-Encoding", "ETag", "Location", "Www-Authenticate", "Content-Disposition", "Set-Cookie"} {
		headers.Del(name)
	}
	return headers
}

// Some New API relays prepend their recovery error to an otherwise complete
// task response. Recover only that exact envelope for the task being queried.
func recoverNewAPIVideoStatus(body []byte, taskID string) ([]byte, bool) {
	if taskID == "" {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	var failure, task json.RawMessage
	if decoder.Decode(&failure) != nil || gjson.GetBytes(failure, "error.type").String() != "new_api_panic" || decoder.Decode(&task) != nil {
		return nil, false
	}
	var extra json.RawMessage
	if decoder.Decode(&extra) != io.EOF || gjson.GetBytes(task, "error").Exists() || gjson.GetBytes(task, "object").String() != "video" || gjson.GetBytes(task, "id").String() != taskID {
		return nil, false
	}
	if id := gjson.GetBytes(task, "task_id"); id.Exists() && id.String() != taskID {
		return nil, false
	}
	if parseVideoStatus(gjson.GetBytes(task, "status").String()) == videoStatusUnknown || validateVideoTaskResponse(task, taskID, "") != nil {
		return nil, false
	}
	return task, true
}

func (s *OpenAIGatewayService) normalizeCompatibleVideoStatusResponse(account *Account, taskID string, resp *http.Response) error {
	if account == nil || account.Platform != PlatformCustom || account.MediaProtocol() == "8yes" || resp == nil || resp.Body == nil || resp.StatusCode != http.StatusInternalServerError {
		return nil
	}
	body, err := readUpstreamResponseBodyLimited(resp.Body, resolveUpstreamResponseReadLimit(s.cfg))
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return err
	}
	if normalized, ok := recoverNewAPIVideoStatus(body, taskID); ok {
		resp.Body = io.NopCloser(bytes.NewReader(normalized))
		resp.StatusCode = http.StatusOK
		resp.Status = "200 OK"
		resp.ContentLength = int64(len(normalized))
		resp.TransferEncoding = nil
		if resp.Header == nil {
			resp.Header = make(http.Header)
		}
		resp.Header.Set("Content-Type", "application/json")
		resp.Header.Set("Content-Length", strconv.Itoa(len(normalized)))
		resp.Header.Del("Transfer-Encoding")
	}
	return nil
}
