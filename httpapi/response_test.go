package httpapi

import (
	"testing"

	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/phone"
	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/query/domain"
)

func TestMakeQueryResponseUsesOfficialSpamThreshold(t *testing.T) {
	for _, test := range []struct {
		confidence int64
		wantSpam   bool
	}{
		{confidence: 50, wantSpam: false},
		{confidence: 51, wantSpam: true},
	} {
		result := &domain.LookupResult{Record: &domain.Record{PhoneNumber: "13800138000", Confidence: test.confidence}}
		response := makeQueryResponse(result, nil)
		if response.IsSpam != test.wantSpam {
			t.Fatalf("confidence = %d, is_spam = %t", test.confidence, response.IsSpam)
		}
	}
}

func TestMakeQueryResponseMapsPhoneData(t *testing.T) {
	result := &domain.LookupResult{Record: &domain.Record{PhoneNumber: "13800138000"}}
	response := makeQueryResponse(result, &phone.Record{CardType: "中国移动", Province: "浙江", City: "杭州"})
	if response.Data == nil || response.Data.CardType != "中国移动" || response.Data.Province != "浙江" || response.Data.City != "杭州" {
		t.Fatalf("data = %#v", response.Data)
	}
}

func TestNormalizeQueryPhoneSupportsShortCodesAndFormatting(t *testing.T) {
	validCases := map[string]string{
		"95588":             "95588",
		"10086":             "10086",
		"110":               "110",
		"+86 138-0013-8000": "+8613800138000",
		"＋８６（95533）\u200b":  "+8695533",
	}
	for raw, want := range validCases {
		got, ok := normalizeQueryPhone(raw)
		if !ok || got != want {
			t.Fatalf("normalizeQueryPhone(%q) = (%q, %t), want (%q, true)", raw, got, ok, want)
		}
	}
	for _, invalid := range []string{"", "12", "+12", "138+0000", "95588abc", "123456789012345678901"} {
		if got, ok := normalizeQueryPhone(invalid); ok {
			t.Fatalf("normalizeQueryPhone(%q) unexpectedly succeeded with %q", invalid, got)
		}
	}
}
