package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/phone"
	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/query/domain"
)

type phoneDataResponse struct {
	CardType string `json:"cardType"`
	Province string `json:"province"`
	City     string `json:"city"`
}

type queryResponse struct {
	Phone            string             `json:"phone"`
	IsSpam           bool               `json:"is_spam"`
	Tag              string             `json:"tag"`
	Confidence       int64              `json:"confidence"`
	Source           string             `json:"source"`
	Data             *phoneDataResponse `json:"data"`
	QueryMode        string             `json:"query_mode"`
	RequestedSources []string           `json:"requested_sources,omitempty"`
	EffectiveSources []string           `json:"effective_sources,omitempty"`
	InvalidSources   []string           `json:"invalid_sources,omitempty"`
}

func makeQueryResponse(result *domain.LookupResult, phoneRecord *phone.Record) queryResponse {
	var data *phoneDataResponse
	if phoneRecord != nil {
		data = &phoneDataResponse{CardType: phoneRecord.CardType, Province: phoneRecord.Province, City: phoneRecord.City}
	}
	return queryResponse{
		Phone:            result.Record.PhoneNumber,
		IsSpam:           result.Record.Confidence > 50,
		Tag:              result.Record.Tag,
		Confidence:       result.Record.Confidence,
		Source:           result.Record.Source,
		Data:             data,
		QueryMode:        string(result.QueryMode),
		RequestedSources: result.RequestedSources,
		EffectiveSources: result.EffectiveSources,
		InvalidSources:   result.InvalidSources,
	}
}

func errorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrRateLimited):
		return http.StatusTooManyRequests, "rate_limited"
	case errors.Is(err, domain.ErrUpstreamTimeout):
		return http.StatusGatewayTimeout, "upstream_timeout"
	case errors.Is(err, domain.ErrUpstreamUnavailable), errors.Is(err, domain.ErrNotFound):
		return http.StatusServiceUnavailable, "upstream_unavailable"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "upstream_timeout"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}

// normalizeQueryPhone 清理排版字符并对齐官方查询入口限制（至少 3 位数字，总长不超过 20，允许单个前导 +）。
func normalizeQueryPhone(raw string) (string, bool) {
	if len(raw) > 256 || !utf8.ValidString(raw) {
		return "", false
	}
	var result strings.Builder
	digits := 0
	for _, r := range raw {
		if r >= '０' && r <= '９' {
			r = '0' + (r - '０')
		}
		switch {
		case r >= '0' && r <= '9':
			result.WriteByte(byte(r))
			digits++
		case r == '+' || r == '＋':
			if result.Len() != 0 {
				return "", false
			}
			result.WriteByte('+')
		case unicode.IsSpace(r), isPhoneFormatting(r):
		default:
			return "", false
		}
		if result.Len() > 20 {
			return "", false
		}
	}
	if digits < 3 {
		return "", false
	}
	return result.String(), true
}

func isPhoneFormatting(r rune) bool {
	switch r {
	case '-', '－', '(', ')', '（', '）',
		'\u2010', '\u2011', '\u2012', '\u2013', '\u2014',
		'\u061c', '\u200b', '\u200c', '\u200d', '\u200e', '\u200f',
		'\u202a', '\u202b', '\u202c', '\u202d', '\u202e',
		'\u2060', '\u2066', '\u2067', '\u2068', '\u2069', '\ufeff':
		return true
	default:
		return false
	}
}
