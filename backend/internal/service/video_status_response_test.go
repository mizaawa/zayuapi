//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNewAPIVideoStatusRecovery(t *testing.T) {
	prefix := `{"error":{"message":"upstream panic","type":"new_api_panic"}}`
	task := `{"id":"task_public","task_id":"task_public","object":"video","status":"completed","progress":100,"metadata":{"url":"/v1/videos/provider-id/content"}}`
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"completed", prefix + task, true},
		{"queued", prefix + strings.Replace(task, "completed", "queued", 1), true},
		{"failed", prefix + strings.Replace(task, "completed", "failed", 1), true},
		{"ordinary_error", `{"error":{"type":"upstream_error"}}` + task, false},
		{"other_task", prefix + strings.ReplaceAll(task, "task_public", "task_other"), false},
		{"conflicting_id", prefix + strings.Replace(task, `"task_id":"task_public"`, `"task_id":"other"`, 1), false},
		{"missing_id", prefix + `{"object":"video","status":"completed"}`, false},
		{"unknown_state", prefix + strings.Replace(task, "completed", "unknown", 1), false},
		{"extra_document", prefix + task + `{}`, false},
		{"truncated", prefix + task[:len(task)-1], false},
		{"trailing_garbage", prefix + task + "garbage", false},
		{"bare_task", task, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, ok := recoverNewAPIVideoStatus([]byte(tc.body), "task_public")
			require.Equal(t, tc.ok, ok)
			if ok {
				require.NotContains(t, string(body), "new_api_panic")
			}
		})
	}
}

func TestCustomVideoStatusRecoversNewAPIPanicBeforeBillingAndForwarding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	task := `{"id":"task_public","task_id":"task_public","object":"video","status":"completed","progress":100}`
	for _, protocol := range []string{"", "sora"} {
		t.Run(protocol, func(t *testing.T) {
			account := customVideoTestAccount()
			account.Credentials["media_protocol"] = protocol
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusInternalServerError, Header: http.Header{"Content-Type": {"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{"error":{"type":"new_api_panic"}}` + task)),
			}}
			svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_public", nil)
			result, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoStatus, "task_public", nil, "")
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, result.BufferedResponseStatus)
			require.JSONEq(t, task, string(result.BufferedResponseBody))
			require.Len(t, upstream.requests, 1)
			_, completed := mediaVideoStatusQuote(&MediaBillingReservation{}, result.BufferedResponseBody)
			require.True(t, completed)
		})
	}
}

func TestCustomVideoContentFallbackRecoversNewAPITaskStatus(t *testing.T) {
	account := customVideoTestAccount()
	account.Credentials["media_protocol"] = "sora"
	upstream := &grokMediaContentUpstreamStub{responses: []*http.Response{
		videoContentDownloadTestResponse(404, "application/json", `{"error":{"message":"not found"}}`),
		videoContentDownloadTestResponse(500, "application/json", `{"error":{"type":"new_api_panic"}}{"id":"public-id","object":"video","status":"completed","metadata":{"url":"/proxy/v1/videos/internal-id/content"}}`),
		videoContentDownloadTestResponse(200, "video/mp4", "video-payload"),
	}}
	svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
	c, recorder := grokMediaContentTestContext(http.MethodGet, "/v1/videos/public-id/content", nil)
	_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoContent, "public-id", nil, "")
	require.NoError(t, err)
	require.Equal(t, "video-payload", recorder.Body.String())
	require.True(t, c.GetBool(GrokMediaContentCompleteKey))
	require.Len(t, upstream.requests, 3)
	for _, request := range upstream.requests {
		require.Equal(t, http.MethodGet, request.Method)
		require.Equal(t, "Bearer custom-secret", request.Header.Get("Authorization"))
	}
}

func TestVideoPollingVerifiesPublicIdentityBeforeOutput(t *testing.T) {
	for _, tc := range []struct {
		name, protocol, payload string
		ok                      bool
	}{
		{"custom", "", `{"id":"other","status":"finished"}`, false},
		{"grok", "grok", `{"request_id":"other","status":"failed"}`, false},
		{"sora", "sora", `{"id":"Task","data":{"id":"other"},"status":"done"}`, false},
		{"bridge", "bridge", `{"task_id":"task","status":"done"}`, false},
		{"seedance", "seedance", `{"id":"seedance:Task","status":"failed"}`, false},
		{"seedance-public", "seedance", `{"id":"Task","status":"succeeded"}`, true},
		{"8yes-public", "8yes", `{"id":"Task","task_id":"private","status":"finished"}`, true},
		{"8yes-private-only", "8yes", `{"task_id":"private","status":"failed"}`, false},
		{"status-only", "", `{"status":"completed"}`, true},
		{"invalid", "", `{"status":"completed"} {}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account, ctx := customVideoTestAccount(), context.Background()
			upstream := &grokMediaContentUpstreamStub{response: videoContentDownloadTestResponse(200, "text/html", tc.payload)}
			svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
			c, w := grokMediaContentTestContext(http.MethodGet, "/v1/videos/Task", nil)
			c.Set("media_billing_buffer", true)
			var result *OpenAIForwardResult
			var err error
			if tc.protocol == "seedance" {
				result, err = svc.ForwardSeedance(ctx, c, account, SeedanceEndpointStatus, "seedance:Task", nil)
			} else {
				switch tc.protocol {
				case "grok":
					account = grokMediaContentTestAccount()
				case "bridge":
					ctx = WithSoraVideoBridge(ctx)
				default:
					account.Credentials["media_protocol"] = tc.protocol
				}
				result, err = svc.ForwardGrokMedia(ctx, c, account, GrokMediaEndpointVideoStatus, "Task", nil, "")
			}
			require.Empty(t, w.Body.Bytes())
			require.Len(t, upstream.requests, 1)
			require.True(t, HTTPUpstreamRedirectsDisabled(upstream.request.Context()))
			if !tc.ok {
				require.Error(t, err)
				require.Nil(t, result)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "application/json", result.BufferedResponseHeaders.Get("Content-Type"))
			require.Equal(t, "private, no-store", result.BufferedResponseHeaders.Get("Cache-Control"))
			require.JSONEq(t, tc.payload, string(result.BufferedResponseBody))
		})
	}
}

func TestVideoPollAndRecoveryShareVerifiedSettlement(t *testing.T) {
	ctx := context.Background()
	r := MediaBillingReservation{ID: "media:verify", TaskID: "task-1", Endpoint: GrokMediaEndpointVideosGenerations, Quote: MediaBillingQuote{Command: UsageBillingCommand{UserID: 1, APIKeyID: 2, AccountID: 3, BalanceCost: .5}}}
	ledger := &videoClipLedger{restored: r, commands: map[string]UsageBillingCommand{}}
	upstream := &grokMediaContentUpstreamStub{}
	svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), accountRepo: &accountTestLoggingRepo{account: customVideoTestAccount()}, httpUpstream: upstream, usageBillingRepo: ledger}
	for _, tc := range []struct {
		body    string
		invalid bool
	}{
		{`{"id":"other","status":"completed"}`, true}, {`{"id":"other","status":"failed"}`, true},
		{`{"status":"finished", "data":{"state":"waiting"}}`, false}, {`{"state":"unrecognized"}`, false},
	} {
		handled, err := svc.ReconcileMediaTask(ctx, r.TaskID, 1, 2, []byte(tc.body))
		require.True(t, handled)
		require.Equal(t, tc.invalid, err != nil)
		upstream.response = grokMediaContentStatusResponse(tc.body)
		err = svc.reconcilePendingMedia(ctx, &r)
		require.Equal(t, tc.invalid, err != nil)
		require.Empty(t, ledger.commands)
		require.Zero(t, ledger.refunds)
		require.Nil(t, ledger.staged)
	}
	const completed = `{"data":{"id":"task-1","state":" FINISHED "}}`
	upstream.response = grokMediaContentStatusResponse(completed)
	require.NoError(t, svc.reconcilePendingMedia(ctx, &r))
	_, err := svc.ReconcileMediaTask(ctx, r.TaskID, 1, 2, []byte(completed))
	require.NoError(t, err)
	require.Len(t, ledger.commands, 1)
	require.Equal(t, .5, ledger.commands[r.ID].BalanceCost)
	require.Zero(t, ledger.refunds)
}

func TestVideoProtocolErrorsKeepActionableCodesWithoutProviderSecrets(t *testing.T) {
	for _, mode := range []string{"custom", "seedance", "bridge-task"} {
		t.Run(mode, func(t *testing.T) {
			account := customVideoTestAccount()
			const private = `{"id":"Task","status":"failed","error":{"code":"invalid_size","message":"bad size at https://private.example/download using custom-secret"}}`
			upstream := &grokMediaContentUpstreamStub{response: videoContentDownloadTestResponse(422, "application/problem+json", private)}
			upstream.response.Header.Set("Location", "https://private.example/download")
			svc := &OpenAIGatewayService{cfg: customVideoTestConfig(), httpUpstream: upstream}
			c, w := grokMediaContentTestContext(http.MethodGet, "/v1/videos/Task", nil)
			if mode == "seedance" {
				_, err := svc.ForwardSeedance(context.Background(), c, account, SeedanceEndpointStatus, "seedance:Task", nil)
				require.Error(t, err)
			} else if mode == "bridge-task" {
				upstream.response.StatusCode = 200
				res, err := svc.ForwardGrokMedia(WithSoraVideoBridge(context.Background()), c, account, GrokMediaEndpointVideoStatus, "Task", nil, "")
				require.NoError(t, err)
				require.True(t, svc.WriteBufferedGrokMediaResponse(c, res))
			} else {
				_, err := svc.ForwardGrokMedia(context.Background(), c, account, GrokMediaEndpointVideoStatus, "Task", nil, "")
				require.Error(t, err)
			}
			require.Contains(t, w.Body.String(), "invalid_size")
			require.Contains(t, w.Body.String(), "bad size")
			require.NotContains(t, w.Body.String(), "custom-secret")
			require.NotContains(t, w.Body.String(), "private.example")
			require.Empty(t, w.Header().Get("Location"))
		})
	}
}
