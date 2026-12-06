//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type videoContentDownloadTransport func(*http.Request) (*http.Response, error)

func (f videoContentDownloadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func videoContentDownloadTestResponse(status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status, Header: http.Header{"Content-Type": {contentType}},
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)),
	}
}

func TestCustomVideoContentDownloadsCompletedMetadataURL(t *testing.T) {
	// Only sora defines the fallback that turns a failed content lookup into a
	// task-status metadata URL download.
	for _, protocol := range []string{"sora"} {
		t.Run("protocol="+protocol, func(t *testing.T) {
			account := customVideoTestAccount()
			account.Credentials["base_url"] = "https://relay.example/v1"
			account.Credentials["media_protocol"] = protocol
			upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
				videoContentDownloadTestResponse(403, "application/json", `{"error":{"message":"unsupported protocol"}}`),
				grokMediaContentStatusResponse(`{"status":"completed","metadata":{"url":"/v1/videos/internal-id/content"}}`),
				videoContentDownloadTestResponse(206, "video/mp4", "video-payload"),
			}}
			svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
			c, recorder := grokMediaContentTestContext(http.MethodGet, "/v1/videos/public-id/content", map[string]string{"Range": "bytes=0-12"})

			_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoContent, "public-id", nil, "")

			require.NoError(t, err)
			require.Equal(t, http.StatusPartialContent, recorder.Code)
			require.Equal(t, "video-payload", recorder.Body.String())
			require.Len(t, upstream.requests, 3)
			require.Equal(t, "https://relay.example/v1/videos/internal-id/content", upstream.requests[2].URL.String())
			for _, req := range upstream.requests {
				require.Equal(t, http.MethodGet, req.Method)
				require.Equal(t, "Bearer custom-secret", req.Header.Get("Authorization"))
				require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
			}
			require.Equal(t, "bytes=0-12", upstream.requests[2].Header.Get("Range"))
		})
	}
}

func TestCustomVideoContentBrokenProviderStillFails(t *testing.T) {
	account := customVideoTestAccount()
	account.Credentials["base_url"] = "https://relay.example/v1"
	account.Credentials["media_protocol"] = "sora"
	upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
		videoContentDownloadTestResponse(403, "application/json", `{"error":{"message":"unsupported protocol"}}`),
		grokMediaContentStatusResponse(`{"status":"completed","metadata":{"url":"/v1/videos/internal-id/content"}}`),
		videoContentDownloadTestResponse(404, "application/json", `{"error":{"message":"Task not found"}}`),
	}}
	svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
	c, recorder := grokMediaContentTestContext(http.MethodGet, "/v1/videos/public-id/content", nil)

	_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoContent, "public-id", nil, "")

	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, recorder.Code)
	require.Contains(t, recorder.Body.String(), "Task not found")
	require.False(t, c.GetBool(GrokMediaContentCompleteKey))
	require.Len(t, upstream.requests, 3)
	for _, req := range upstream.requests {
		require.Equal(t, http.MethodGet, req.Method)
	}
}

func TestCustomVideoContentJSONURLAndRedirectDoNotLeakCredentials(t *testing.T) {
	for _, firstResponse := range []*http.Response{
		grokMediaContentStatusResponse(`{"url":"https://cdn.example/first.mp4"}`),
		{StatusCode: http.StatusFound, Header: http.Header{"Location": {"https://cdn.example/first.mp4"}}, Body: io.NopCloser(strings.NewReader(""))},
	} {
		account := customVideoTestAccount()
		account.Credentials["media_protocol"] = "sora"
		account.Credentials[credKeyHeaderOverrideEnabled] = true
		account.Credentials[credKeyHeaderOverrides] = map[string]any{"user-agent": "private-agent", "x-api-key": "private-key"}
		upstream := &grokMediaContentUpstreamStub{response: firstResponse}
		svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
		var downloads []*http.Request
		oldTransport := videoContentDownloadHTTPClient.Transport
		videoContentDownloadHTTPClient.Transport = videoContentDownloadTransport(func(req *http.Request) (*http.Response, error) {
			downloads = append(downloads, req)
			if len(downloads) == 1 {
				return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {"https://other-cdn.example/final.mp4"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return videoContentDownloadTestResponse(200, "video/mp4", "cdn-video"), nil
		})
		c, recorder := grokMediaContentTestContext(http.MethodGet, "/v1/videos/public-id/content", map[string]string{"Range": "bytes=0-12"})
		_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoContent, "public-id", nil, "")
		videoContentDownloadHTTPClient.Transport = oldTransport

		require.NoError(t, err)
		require.Equal(t, "cdn-video", recorder.Body.String())
		require.Len(t, upstream.requests, 1)
		require.Len(t, downloads, 2)
		for _, req := range downloads {
			require.Empty(t, req.Header.Get("Authorization"))
			require.Empty(t, req.Header.Get("X-API-Key"))
			require.Empty(t, req.Header.Get("User-Agent"))
			require.Equal(t, "bytes=0-12", req.Header.Get("Range"))
		}
	}
}

func TestCustomVideoContentRejectsUnsafeURLAndTraversal(t *testing.T) {
	canonical, err := url.Parse("https://relay.example/v1/videos/public-id/content")
	require.NoError(t, err)
	for _, raw := range []string{
		"http://cdn.example/video.mp4", "file:///etc/passwd", "https://localhost/video.mp4",
		"https://127.0.0.1/video.mp4", "https://169.254.169.254/video.mp4", "https://[::1]/video.mp4",
		"https://user:secret@relay.example/v1/videos/id/content", "/v1/videos/../admin/content",
		"/v1/videos/%2e%2e/content", "/v1/videos/%252e%252e/content", "/v1/videos/id%2f..%2fadmin/content",
		"/v1/videos/id%5c..%5cadmin/content", "https://cdn.example/video.mp4#fragment",
	} {
		t.Run(raw, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"status": "completed", "metadata": map[string]string{"url": raw}})
			require.NoError(t, err)
			_, _, err = customMediaVideoContentURL(body, canonical, "public-id", "sora", true)
			require.Error(t, err)
		})
	}
}

func TestCustomVideoContentRecognizesURLFieldsAndExactCredentialBoundary(t *testing.T) {
	canonical, err := url.Parse("https://relay.example/v1/videos/public-id/content")
	require.NoError(t, err)
	for _, body := range []string{
		`{"metadata":{"url":"/v1/videos/internal-id/content"}}`,
		`{"video":{"url":"/v1/videos/internal-id/content"}}`,
		`{"video_url":"/v1/videos/internal-id/content"}`,
		`{"download_url":"/v1/videos/internal-id/content"}`,
		`{"url":"/v1/videos/internal-id/content"}`,
		`{"data":{"metadata":{"url":"/v1/videos/internal-id/content"}}}`,
		`{"data":{"video":{"url":"/v1/videos/internal-id/content"}}}`,
		`{"data":{"download_url":"/v1/videos/internal-id/content"}}`,
		`{"data":[{"url":"/v1/videos/internal-id/content"}]}`,
	} {
		target, authenticated, err := customMediaVideoContentURL([]byte(body), canonical, "public-id", "sora", false)
		require.NoError(t, err)
		require.Equal(t, "https://relay.example/v1/videos/internal-id/content", target)
		require.True(t, authenticated)
	}
	for _, raw := range []string{"https://relay.example/asset/video.mp4", "https://relay.example:444/v1/videos/id/content", "https://cdn.example/v1/videos/id/content", "https://relay.example/v1/videos/id/content/"} {
		target, err := url.Parse(raw)
		require.NoError(t, err)
		require.False(t, isSameProviderVideoContentURL(target, canonical), raw)
	}
	_, _, err = customMediaVideoContentURL([]byte(`{"status":"failed","metadata":{"url":"https://cdn.example/video.mp4"}}`), canonical, "public-id", "sora", true)
	require.NoError(t, err)
}

func TestCustomVideoContentRedirectLoopIsRejected(t *testing.T) {
	account := customVideoTestAccount()
	account.Credentials["base_url"] = "https://relay.example/v1"
	upstream := &grokMediaContentUpstreamStub{response: &http.Response{
		StatusCode: http.StatusFound, Header: http.Header{"Location": {"/v1/videos/public-id/content"}}, Body: io.NopCloser(strings.NewReader("")),
	}}
	svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
	original, err := http.NewRequest(http.MethodGet, "https://relay.example/v1/videos/public-id/content", nil)
	require.NoError(t, err)

	_, err = svc.customMediaVideoContentDownload(context.Background(), account, "secret", "public-id", original, "/v1/videos/internal-id/content")

	require.ErrorContains(t, err, "repeated video content URL")
	require.Len(t, upstream.requests, 1)
}

func TestVideoDownloadRejectsUnverifiedEnvelopesBeforeFetchingFiles(t *testing.T) {
	for _, tc := range []struct {
		name, body            string
		grok, contentEnvelope bool
	}{
		{"grok-other", `{"request_id":"other","status":"finished"}`, true, false},
		{"grok-pending", `{"status":"finished","video":{"state":"running"}}`, true, false},
		{"custom-status-other", `{"id":"other","status":"finished","url":"/v1/videos/private/content"}`, false, false},
		{"custom-status-failed", `{"status":"finished","data":{"state":"failed"},"url":"/v1/videos/private/content"}`, false, false},
		{"custom-content-other", `{"data":[{"id":"other","url":"/v1/videos/private/content"}]}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := customVideoTestAccount()
			account.Credentials["media_protocol"] = "sora"
			responses := []*http.Response{grokMediaContentStatusResponse(tc.body)}
			if tc.grok {
				account = grokMediaContentTestAccount()
			} else if !tc.contentEnvelope {
				responses = append([]*http.Response{videoContentDownloadTestResponse(404, "application/json", `{"error":"not available"}`)}, responses...)
			}
			expectedCalls := len(responses)
			upstream := &grokMediaContentUpstreamStub{responses: responses}
			svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
			c, w := grokMediaContentTestContext(http.MethodGet, "/v1/videos/public/content", nil)
			_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoContent, "public", nil, "")
			require.Error(t, err)
			require.Len(t, upstream.requests, expectedCalls)
			require.False(t, c.GetBool(GrokMediaContentCompleteKey))
			require.NotContains(t, w.Body.String(), "private/content")
		})
	}
}

func TestVideoDownloadDoesNotRegrantProviderCredentialsAfterCDNHop(t *testing.T) {
	upstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"url":"https://cdn.example/file"}`)}
	old := videoContentDownloadHTTPClient.Transport
	t.Cleanup(func() { videoContentDownloadHTTPClient.Transport = old })
	videoContentDownloadHTTPClient.Transport = videoContentDownloadTransport(func(req *http.Request) (*http.Response, error) {
		require.Empty(t, req.Header.Get("Authorization"))
		resp := videoContentDownloadTestResponse(302, "", "")
		resp.Header.Set("Location", "https://relay.example/v1/videos/internal/content")
		return resp, nil
	})
	account := customVideoTestAccount()
	account.Credentials["base_url"] = "https://relay.example/v1"
	account.Credentials["media_protocol"] = "sora"
	svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
	c, _ := grokMediaContentTestContext(http.MethodGet, "/v1/videos/public/content", nil)
	_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoContent, "public", nil, "")
	require.ErrorContains(t, err, "untrusted video content redirect")
	require.Len(t, upstream.requests, 1)
}

func TestVideoDownloadHeadersAndCompletion(t *testing.T) {
	for _, tc := range []struct {
		name, typ, length string
		code              int
		complete, wantErr bool
	}{
		{"untrusted mime", "text/html", "4", 200, true, false}, {"truncated", "video/mp4", "12", 200, false, true},
		{"partial range", "video/mp4", "4", 206, true, false}, {"unsatisfiable", "application/problem+json", "4", 416, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, w := grokMediaContentTestContext(http.MethodGet, "/v1/videos/id/content", nil)
			resp := videoContentDownloadTestResponse(tc.code, tc.typ, "data")
			resp.Header.Set("Content-Disposition", `inline; filename="page.html"`)
			resp.Header.Set("Content-Length", tc.length)
			err := writeGrokMediaContentResponse(c, resp)
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.complete, c.GetBool(GrokMediaContentCompleteKey))
			require.Equal(t, "attachment", w.Header().Get("Content-Disposition"))
			require.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
			if tc.typ != "video/mp4" {
				require.Equal(t, "application/octet-stream", w.Header().Get("Content-Type"))
			}
		})
	}
}
