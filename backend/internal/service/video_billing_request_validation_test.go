//go:build unit

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestVideoBillingFieldsRejectDurationAmbiguity(t *testing.T) {
	for _, protocol := range []string{"", "sora", "8yes"} {
		account := customVideoTestAccount()
		account.Credentials["media_protocol"] = protocol
		for _, fields := range []string{
			`"duration":1,"seconds":"12"`,
			`"duration":1.5`, `"duration":"1.5"`, `"duration":true`,
			`"duration":null`, `"seconds":-1`, `"seconds":0`,
			`"duration":86401`, `"n":1.5`,
		} {
			t.Run(protocol+"/"+fields, func(t *testing.T) {
				body := []byte(`{"model":"video-720p",` + fields + `}`)
				_, err := VideoPrechargeRequestInfo(context.Background(), account, body, "application/json")
				require.Error(t, err)
				upstream := &httpUpstreamRecorder{}
				svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(body))
				_, err = svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideosGenerations, "", body, "application/json")
				require.Error(t, err)
				require.Empty(t, upstream.requests)
			})
		}
		for _, seconds := range []string{"12", "1", "1.5", "-1", "0", "86401", "invalid"} {
			t.Run(fmt.Sprintf("%s/multipart/%s", protocol, seconds), func(t *testing.T) {
				var body bytes.Buffer
				writer := multipart.NewWriter(&body)
				require.NoError(t, writer.WriteField("model", "video-720p"))
				require.NoError(t, writer.WriteField("seconds", seconds))
				require.NoError(t, writer.WriteField("duration", "12"))
				require.NoError(t, writer.Close())
				info, err := VideoPrechargeRequestInfo(context.Background(), account, body.Bytes(), writer.FormDataContentType())
				if seconds == "12" {
					require.NoError(t, err)
					require.Equal(t, 12, info.RawDurationSeconds)
				} else {
					require.Error(t, err)
				}
			})
		}
		info, err := VideoPrechargeRequestInfo(context.Background(), account, []byte(`{"model":"video-720p","duration":"12"}`), "application/json")
		require.NoError(t, err)
		require.Equal(t, 12, info.RawDurationSeconds, protocol)
	}
}

func TestVideoMultipartArrayReferencesRetainSurcharge(t *testing.T) {
	for _, name := range []string{"referenceVideos", "reference_videos", "video_refs"} {
		for _, file := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/file=%t", name, file), func(t *testing.T) {
				var body bytes.Buffer
				writer := multipart.NewWriter(&body)
				require.NoError(t, writer.WriteField("model", "seedance-2-5-720p"))
				if file {
					part, err := writer.CreateFormFile(name+"[]", "clip.mp4")
					require.NoError(t, err)
					_, err = io.WriteString(part, "fixture")
					require.NoError(t, err)
				} else {
					require.NoError(t, writer.WriteField(name+"[]", "https://cdn.example.com/clip.mp4"))
				}
				require.NoError(t, writer.Close())
				info := ParseGrokMediaRequest(writer.FormDataContentType(), body.Bytes())
				require.True(t, info.HasReferenceVideo)
				require.InDelta(t, 1.4, VideoReferencePriceMultiplier(info.Model, info.HasReferenceVideo), 1e-12)
			})
		}
	}
}

func TestSoraMultipartDefaultDurationMatchesPrechargeAndUsage(t *testing.T) {
	account := customVideoTestAccount()
	account.Credentials["media_protocol"] = "sora"
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("model", "sora-2"))
	require.NoError(t, writer.WriteField("prompt", "waves"))
	require.NoError(t, writer.WriteField("size", "1280x720"))
	require.NoError(t, writer.Close())
	info, err := VideoPrechargeRequestInfo(context.Background(), account, body.Bytes(), writer.FormDataContentType())
	require.NoError(t, err)
	require.Equal(t, 4, info.RawDurationSeconds)
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusAccepted, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"id":"sora-task","status":"queued"}`)),
	}}
	svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(body.Bytes()))
	result, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideosGenerations, "", body.Bytes(), writer.FormDataContentType())
	require.NoError(t, err)
	require.Equal(t, info.RawDurationSeconds, result.VideoDurationSeconds)
	require.Equal(t, info.Resolution, result.VideoResolution)
	require.Equal(t, body.Bytes(), upstream.lastBody)
}

func videoBillingTestMultipart(t *testing.T, write func(*multipart.Writer)) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	write(w)
	require.NoError(t, w.Close())
	return body.Bytes(), w.FormDataContentType()
}

func TestVideoBillingIngressRejectsDuplicateScalars(t *testing.T) {
	for _, name := range []string{"model", "n", "duration", "seconds", "resolution", "resolution_name", "size", "ratio", "aspect_ratio"} {
		t.Run(name, func(t *testing.T) {
			want := "video " + name + " must be a unique scalar"
			// Even identical repeated values must not become a provider-side list.
			body := []byte(fmt.Sprintf(`{%q:"1",%q:"1"}`, name, name))
			require.ErrorContains(t, validateVideoBillingFields(body, "application/json"), want)
			form, ct := videoBillingTestMultipart(t, func(w *multipart.Writer) {
				require.NoError(t, w.WriteField(name, "1"))
				require.NoError(t, w.WriteField(name, "2"))
			})
			require.ErrorContains(t, validateVideoBillingFields(form, ct), want)
			for _, filename := range []string{"field.txt", ""} {
				form, ct := videoBillingTestMultipart(t, func(w *multipart.Writer) {
					p, err := w.CreateFormFile(name, filename)
					require.NoError(t, err)
					_, err = io.WriteString(p, "1")
					require.NoError(t, err)
				})
				require.ErrorContains(t, validateVideoBillingFields(form, ct), want)
			}
		})
	}
	for _, name := range []string{"Model", " duration ", "n[]", "size[0]"} {
		body := []byte(fmt.Sprintf(`{%q:"1"}`, name))
		require.ErrorContains(t, validateVideoBillingFields(body, "application/json"), "unique scalar", name)
		form, ct := videoBillingTestMultipart(t, func(w *multipart.Writer) { require.NoError(t, w.WriteField(name, "1")) })
		require.ErrorContains(t, validateVideoBillingFields(form, ct), "unique scalar", name)
	}
}

func TestVideoBillingIngressRejectsAmbiguousValues(t *testing.T) {
	for _, body := range []string{
		`{"model":{}}`, `{"n":[2]}`, `{"seconds":1e1}`, `{"size":false}`, `{"resolution":null}`, `{"resolution_name":["720p"]}`,
		`{"n":1,"\u006e":2}`, `{"metadata":{"n":4},"n":1} {"n":2}`, `[]`,
	} {
		require.Error(t, validateVideoBillingFields([]byte(body), "application/json"), body)
	}
	for _, other := range []string{"size", "resolution_name"} {
		body := []byte(fmt.Sprintf(`{"resolution":"HD",%q:"1920x1080"}`, other))
		require.ErrorContains(t, validateVideoBillingFields(body, "application/json"), "conflicting video resolutions")
		form, ct := videoBillingTestMultipart(t, func(w *multipart.Writer) {
			require.NoError(t, w.WriteField(other, "1920x1080"))
			require.NoError(t, w.WriteField("resolution", "HD"))
		})
		require.ErrorContains(t, validateVideoBillingFields(form, ct), "conflicting video resolutions")
	}
}

func TestVideoBillingIngressStopsQuoteAndForward(t *testing.T) {
	ctx := context.Background()
	form, ct := videoBillingTestMultipart(t, func(w *multipart.Writer) {
		require.NoError(t, w.WriteField("model", "video-720p"))
		require.NoError(t, w.WriteField("seconds", "4"))
		require.NoError(t, w.WriteField("seconds", "8"))
	})
	for _, adapter := range []string{"custom", "grok", "sora", "8yes", "ark"} {
		account := customVideoTestAccount()
		endpoint := GrokMediaEndpointVideosGenerations
		switch adapter {
		case "grok":
			account.Platform = PlatformGrok
		case "sora", "8yes":
			account.Credentials["media_protocol"] = adapter
		case "ark":
			endpoint = SeedanceEndpointCreate
		}
		for _, input := range []struct {
			name, contentType string
			body              []byte
		}{
			{"json", "application/json", []byte(`{"model":"video-720p","content":[{"type":"text","text":"waves"}],"seconds":4,"\u0073econds":8}`)},
			{"form", ct, form},
		} {
			if endpoint == SeedanceEndpointCreate && input.name == "form" {
				continue
			} // Native Ark takes JSON only.
			t.Run(adapter+"/"+input.name, func(t *testing.T) {
				const want = "video seconds must be a unique scalar"
				result, err := VideoGenerationBillingResult(ctx, account, endpoint, input.body, input.contentType)
				var requestErr *MediaRequestValidationError
				require.ErrorAs(t, err, &requestErr)
				require.ErrorContains(t, err, want)
				require.Nil(t, result)
				upstream := &httpUpstreamRecorder{err: fmt.Errorf("unexpected upstream call")}
				svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(input.body))
				c.Request.Header.Set("Content-Type", input.contentType)
				if endpoint == SeedanceEndpointCreate {
					_, err = svc.ForwardSeedance(ctx, c, account, endpoint, "", input.body)
				} else {
					_, err = svc.ForwardGrokMedia(ctx, c, account, endpoint, "", input.body, input.contentType)
				}
				require.ErrorContains(t, err, want)
				require.Empty(t, upstream.requests)
			})
		}
	}
}

func TestVideoBillingIngressPreservesLegacyDimensions(t *testing.T) {
	ctx := context.Background()
	account := customVideoTestAccount()
	form, ct := videoBillingTestMultipart(t, func(w *multipart.Writer) {
		for _, f := range [][2]string{{"model", "seedance-2-5-720p"}, {"n", "3"}, {"seconds", "8"}, {"duration", "8"}, {"resolution", "HD"}, {"resolution_name", "720"}, {"size", "1280x720"}} {
			require.NoError(t, w.WriteField(f[0], f[1]))
		}
		for _, filename := range []string{"a.mp4", "b.mp4"} {
			p, err := w.CreateFormFile("referenceVideos[]", filename)
			require.NoError(t, err)
			_, err = io.WriteString(p, "fixture")
			require.NoError(t, err)
		}
	})
	for _, input := range []struct {
		body        []byte
		contentType string
	}{
		{[]byte(`{"model":"seedance-2-5-720p","\u006e":"3","seconds":"8","duration":8,"resolution":720,"resolution_name":"HD","size":"720x1280","metadata":{"model":"vendor","n":[1],"size":{}},"referenceVideos":["ref-a","ref-b"]}`), "application/json"},
		{form, ct},
	} {
		quote, err := VideoGenerationBillingResult(ctx, account, GrokMediaEndpointVideosGenerations, input.body, input.contentType)
		require.NoError(t, err)
		require.Equal(t, "seedance-2-5-720p", quote.Model)
		require.Equal(t, 3, quote.VideoCount)
		require.Equal(t, 8, quote.VideoDurationSeconds)
		require.Equal(t, "720p", quote.VideoResolution)
		require.InDelta(t, 1.4, quote.VideoPriceMultiplier, 1e-12)
	}
	quote, err := VideoGenerationBillingResult(ctx, account, SeedanceEndpointCreate, []byte(`{"model":"ark","duration":-1,"content":[{"type":"text","text":"waves"}]}`), "application/json")
	require.NoError(t, err)
	require.Equal(t, 1, quote.VideoCount)
	require.Zero(t, quote.VideoDurationSeconds)
}
