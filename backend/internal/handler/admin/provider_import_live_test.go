//go:build live

package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// Opt-in: uses a dashboard credential only against the configured public New API
// origin. No upstream tokens are created and no generation requests are made.
// Account writes go through the real admin service into an isolated repository.
// Run: go test -tags=live ./internal/handler/admin -run TestLiveNewAPIProviderAccountImport -v
func TestLiveNewAPIProviderAccountImport(t *testing.T) {
	origin, token := os.Getenv("TEST_NEWAPI_ORIGIN"), os.Getenv("TEST_NEWAPI_DASHBOARD_TOKEN")
	if origin == "" || token == "" {
		t.Skip("set TEST_NEWAPI_ORIGIN and TEST_NEWAPI_DASHBOARD_TOKEN to run")
	}
	origin, err := normalizeProviderURL(origin)
	if err != nil {
		t.Fatal("invalid test origin")
	}
	h := newProviderKeyTestHandler(t, providerRecord{ID: "fixture", Name: "fixture", SiteType: "newapi", AuthMode: "token", BaseURL: origin, UserID: os.Getenv("TEST_NEWAPI_USER_ID")}, newAPITokenSecret(t, token))
	if os.Getenv("TEST_NEWAPI_SIMULATE_REVEAL_520") == "1" {
		// Fail only the primary reveal locally; all other requests, including
		// the alternate reveal and model catalog, use the normal pinned TLS client.
		previous := providerSessionHTTPClient
		t.Cleanup(func() { providerSessionHTTPClient = previous })
		var alternate int
		providerSessionHTTPClient = func() (*http.Client, error) {
			client, err := previous()
			if err != nil {
				return nil, err
			}
			transport := client.Transport
			client.Transport = onboardingRoundTripper(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/key") {
					return &http.Response{StatusCode: 520, Header: make(http.Header), Body: http.NoBody}, nil
				}
				if r.URL.Path == "/api/token/batch/keys" {
					alternate++
				}
				return transport.RoundTrip(r)
			})
			return client, nil
		}
		t.Cleanup(func() {
			if alternate < 2 {
				t.Error("both operations must use the alternate reveal")
			}
		})
	}
	useStrictProviderCreate(t)
	repo, upstream, client, db := testutil.NewLiveAccountStore(t)
	h.adminService = newOnboardingAdminService(repo)
	h.accountTestService = service.NewAccountTestService(nil, nil, nil, nil, nil, upstream, &config.Config{}, nil)
	check := func(t *testing.T, w *httptest.ResponseRecorder) {
		t.Helper()
		if w.Code != http.StatusOK {
			var e struct {
				Reason string `json:"reason"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &e)
			t.Fatalf("HTTP %d (reason %q)", w.Code, e.Reason)
		}
	}
	w := providerKeyTestRequest(t, h.ListProviderKeys, http.MethodGet, "/providers/:id/keys", "/providers/fixture/keys", "")
	check(t, w)
	var listing struct {
		Data struct {
			Keys []providerKeyView `json:"keys"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listing); err != nil {
		t.Fatal("invalid key list")
	}
	keyID := ""
	for _, key := range listing.Data.Keys {
		if key.Available {
			keyID = key.ID
			break
		}
	}
	if !validProviderKeyID(keyID) {
		t.Fatal("no active key to import")
	}
	request := CreateAccountRequest{Name: "isolated-live-import", Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey, Credentials: map[string]any{}, ProviderID: "fixture", ProviderKeyID: keyID}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	mapping := map[string]any{}
	if !t.Run("preview", func(t *testing.T) {
		const route = "/api/v1/admin/accounts/models/sync-upstream-preview"
		w := providerKeyTestRequest(t, h.SyncUpstreamModelsPreview, http.MethodPost, route, route, string(body))
		check(t, w)
		var result struct {
			Data struct {
				Models []string `json:"models"`
			} `json:"data"`
		}
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Data.Models) == 0 {
			t.Fatal("no models returned")
		}
		for _, model := range result.Data.Models {
			mapping[model] = model
		}
		t.Logf("HTTP %d, %d models", w.Code, len(result.Data.Models))
	}) {
		return
	}
	request.Credentials["model_mapping"] = mapping
	body, err = json.Marshal(request)
	require.NoError(t, err)
	t.Run("create", func(t *testing.T) {
		const route = "/api/v1/admin/accounts"
		w := providerKeyTestRequest(t, h.Create, http.MethodPost, route, route, string(body), "live-provider-import")
		check(t, w)
		replay := providerKeyTestRequest(t, h.Create, http.MethodPost, route, route, string(body), "live-provider-import")
		check(t, replay)
		if replay.Header().Get("X-Idempotency-Replayed") != "true" {
			t.Fatal("request was not replayed")
		}
		a, err := client.Account.Query().Only(t.Context())
		if err != nil || a.Credentials["base_url"] != origin {
			t.Fatal("account was not stored as requested")
		}
		require.Equal(t, mapping, a.Credentials["model_mapping"])
		key, _ := a.Credentials["api_key"].(string)
		if !completeProviderSecret(key) || !strings.HasPrefix(key, "sk-") || strings.Contains(w.Body.String(), key) || strings.Contains(w.Body.String(), token) {
			t.Fatal("invalid or exposed account credential")
		}
		var events int
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM scheduler_outbox WHERE account_id = ?", a.ID).Scan(&events))
		require.Equal(t, 1, events)
		t.Logf("HTTP %d, one SQL account and one scheduler event after two submissions", w.Code)
	})
}
