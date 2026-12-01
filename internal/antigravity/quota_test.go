package antigravity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchAvailableModelsIncludesNewModelFamilies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+FetchAvailableModelsPath {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":{"gpt-new":{"displayName":"GPT New","quotaInfo":{"remainingFraction":0.75,"resetTime":"2026-10-23T06:00:00Z"}},"gemini-exhausted":{"quotaInfo":{}},"unknown-quota":{}}}`))
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL_OVERRIDE", server.URL)

	got, err := FetchAvailableModels("token", "", false)
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]int)
	for _, m := range got {
		byName[m.Name] = m.Percentage
	}
	if len(byName) != 2 || byName["gpt-new"] != 75 || byName["gemini-exhausted"] != 0 {
		t.Fatalf("unexpected model quotas: %#v", got)
	}
}

func TestQuotaSummaryUsesProductionAccountEndpoint(t *testing.T) {
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL_OVERRIDE", "")
	if got := quotaSummaryBaseURL(); got != CloudCodeProdBaseURL {
		t.Fatalf("quota summary base URL = %q, want production", got)
	}
	if got := resolveCloudCodeBaseURL(false, ""); got != CloudCodeDailyBaseURL {
		t.Fatalf("model discovery routing unexpectedly changed: %q", got)
	}
}

func TestRetrieveUserQuotaSummaryIncludesGeminiWithoutProjectFilter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/"+RetrieveUserQuotaSummaryPath {
			t.Errorf("unexpected quota request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing quota authorization")
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode quota request: %v", err)
		}
		if len(request) != 0 {
			t.Error("account-wide quota requests must not include a project filter")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"3p-5h","remainingFraction":1}]}]}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"groups":[
			{"displayName":"Gemini Models","buckets":[
				{"bucketId":"gemini-weekly","displayName":"Weekly Limit Remaining","remainingFraction":0.75,"resetTime":"2026-10-23T06:00:00Z"},
				{"bucketId":"gemini-5h","displayName":"Five Hour Limit Remaining","remainingFraction":0,"resetTime":"2026-10-16T11:00:00Z"}
			]},
			{"displayName":"Claude and GPT models","buckets":[
				{"bucketId":"3p-weekly","remainingFraction":0.5,"resetTime":"2026-10-17T06:00:00Z"},
				{"bucketId":"3p-5h","remainingFraction":1,"resetTime":"2026-10-16T10:00:00Z"},
				{"bucketId":"no-quota-data"}
			]}
		]}`))
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL_OVERRIDE", " "+server.URL+" ")

	buckets, err := RetrieveUserQuotaSummary("test-token", "project-that-filters-out-gemini", true)
	if err != nil {
		t.Fatalf("RetrieveUserQuotaSummary() error = %v", err)
	}
	if len(buckets) != 4 {
		t.Fatalf("got %d quota buckets, want all four independent limits", len(buckets))
	}
	wantPercentages := map[string]int{"gemini-weekly": 75, "gemini-5h": 0, "3p-weekly": 50, "3p-5h": 100}
	for _, bucket := range buckets {
		want, ok := wantPercentages[bucket.Name]
		if !ok || bucket.Percentage != want {
			t.Errorf("unexpected bucket %q: %d%%", bucket.Name, bucket.Percentage)
		}
		if bucket.ResetTime == "" {
			t.Errorf("bucket %q lost its reset time", bucket.Name)
		}
	}
}
