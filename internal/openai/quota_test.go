package openai

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestParseQuotaFromUsageClassifiesWeeklyPrimaryWindow(t *testing.T) {
	plan := "chatgpt_plus"
	usage := &usageResponse{
		PlanType: &plan,
		RateLimit: &rateLimitInfo{
			PrimaryWindow: &windowInfo{
				UsedPercent:        floatPtr(12),
				LimitWindowSeconds: int64Ptr(604800),
				ResetAfterSeconds:  int64Ptr(603281),
			},
		},
		CodeReviewRateLimit: &rateLimitInfo{
			PrimaryWindow: &windowInfo{
				UsedPercent:        floatPtr(0),
				LimitWindowSeconds: int64Ptr(604800),
				ResetAfterSeconds:  int64Ptr(604800),
			},
		},
	}

	info := parseQuotaFromUsage(usage)
	if info.Codex7dUsedPercent == nil || *info.Codex7dUsedPercent != 12 {
		t.Fatalf("expected weekly quota to map into 7d slot, got %#v", info.Codex7dUsedPercent)
	}
	if info.Codex5hUsedPercent != nil {
		t.Fatalf("expected 5h slot to stay empty when response only contains weekly windows, got %#v", info.Codex5hUsedPercent)
	}
	if info.PlanType == nil || *info.PlanType != "plus" {
		t.Fatalf("expected plus plan to be normalized from usage payload, got %#v", info.PlanType)
	}
}

func TestParseCodexHeadersClassifiesSingleWeeklyPrimaryWindow(t *testing.T) {
	headers := http.Header{
		"X-Codex-Primary-Used-Percent":        []string{"18"},
		"X-Codex-Primary-Reset-After-Seconds": []string{"603188"},
		"X-Codex-Primary-Window-Minutes":      []string{"10080"},
	}

	info := ParseCodexHeaders(headers)
	if info.Codex7dUsedPercent == nil || *info.Codex7dUsedPercent != 18 {
		t.Fatalf("expected weekly primary window to map into 7d slot, got %#v", info.Codex7dUsedPercent)
	}
	if info.Codex5hUsedPercent != nil {
		t.Fatalf("expected 5h slot to remain empty for weekly-only headers, got %#v", info.Codex5hUsedPercent)
	}
}

func TestParseQuotaFromUsageClassifiesWindowsByDurationWhenOrderIsReversed(t *testing.T) {
	usage := &usageResponse{
		RateLimit: &rateLimitInfo{
			PrimaryWindow: &windowInfo{
				UsedPercent:        floatPtr(18),
				LimitWindowSeconds: int64Ptr(604800),
				ResetAfterSeconds:  int64Ptr(500000),
			},
			SecondaryWindow: &windowInfo{
				UsedPercent:        floatPtr(64),
				LimitWindowSeconds: int64Ptr(18000),
				ResetAfterSeconds:  int64Ptr(12000),
			},
		},
	}

	info := parseQuotaFromUsage(usage)
	if info.Codex5hUsedPercent == nil || *info.Codex5hUsedPercent != 64 {
		t.Fatalf("expected 300-minute window in 5h slot, got %#v", info.Codex5hUsedPercent)
	}
	if info.Codex7dUsedPercent == nil || *info.Codex7dUsedPercent != 18 {
		t.Fatalf("expected 10080-minute window in 7d slot, got %#v", info.Codex7dUsedPercent)
	}
}

func TestParseCodexHeadersIgnoresZeroDurationPlaceholder(t *testing.T) {
	headers := http.Header{
		"X-Codex-Primary-Used-Percent":        []string{"0"},
		"X-Codex-Primary-Reset-After-Seconds": []string{"0"},
		"X-Codex-Primary-Window-Minutes":      []string{"0"},
	}

	info := ParseCodexHeaders(headers)
	if info.Codex5hUsedPercent != nil || info.Codex7dUsedPercent != nil {
		t.Fatalf("expected zero-duration placeholder to be ignored, got %#v", info)
	}
}

func TestMergeQuotaInfoFillsMissing5hFromCodexHeaders(t *testing.T) {
	plan := "plus"
	usageInfo := &QuotaInfo{
		Codex7dUsedPercent:   floatPtr(18),
		Codex7dResetSeconds:  int64Ptr(603188),
		Codex7dWindowMinutes: int64Ptr(10080),
		Total:                100,
		Used:                 18,
		Remaining:            82,
		ResetAt:              "6d23h",
		PlanType:             &plan,
	}
	headerInfo := &QuotaInfo{
		Codex5hUsedPercent:   floatPtr(64),
		Codex5hResetSeconds:  int64Ptr(13024),
		Codex5hWindowMinutes: int64Ptr(300),
	}

	merged := mergeQuotaInfo(usageInfo, headerInfo)
	if merged.Codex5hUsedPercent == nil || *merged.Codex5hUsedPercent != 64 {
		t.Fatalf("expected 5h quota to be filled from headers, got %#v", merged.Codex5hUsedPercent)
	}
	if merged.Codex7dUsedPercent == nil || *merged.Codex7dUsedPercent != 18 {
		t.Fatalf("expected 7d quota to stay from usage payload, got %#v", merged.Codex7dUsedPercent)
	}
	if merged.PlanType == nil || *merged.PlanType != "plus" {
		t.Fatalf("expected plan to stay from usage payload, got %#v", merged.PlanType)
	}
}

func TestNormalizePlanTypeK12(t *testing.T) {
	for _, input := range []string{"k12", "K12", "K-12", "chatgpt_k12"} {
		if got := NormalizePlanType(input); got != "k12" {
			t.Fatalf("NormalizePlanType(%q) = %q, want k12", input, got)
		}
	}
}

func int64Ptr(v int64) *int64 { return &v }

func floatPtr(v float64) *float64 { return &v }

func TestParseQuotaFromUsageDecimalPercentAndSeparateReview(t *testing.T) {
	var usage usageResponse
	err := json.Unmarshal([]byte(`{"rate_limit":{"primary_window":{"used_percent":12.5,"limit_window_seconds":604800}},"code_review_rate_limit":{"primary_window":{"used_percent":80,"limit_window_seconds":18000}}}`), &usage)
	if err != nil {
		t.Fatal(err)
	}
	info := parseQuotaFromUsage(&usage)
	if info.Codex7dUsedPercent == nil || *info.Codex7dUsedPercent != 12.5 {
		t.Fatalf("expected fractional weekly percent, got %#v", info.Codex7dUsedPercent)
	}
	if info.Codex5hUsedPercent != nil {
		t.Fatalf("code review allowance must not be reported as general quota: %#v", info.Codex5hUsedPercent)
	}
}
