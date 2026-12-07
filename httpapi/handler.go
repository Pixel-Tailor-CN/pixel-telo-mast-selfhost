package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/internal/security"
	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/phone"
	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/query/domain"
	"github.com/Pixel-Tailor-CN/pixel-telo-mast-selfhost/query/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// IdentityReader 提供只读的权威机构身份查询能力（如 baseline 中的 pixel_text_hub）。
type IdentityReader interface {
	FindIdentityProfile(context.Context, string) (*domain.Record, error)
}

var (
	embeddedPhoneFinder    = phone.NewFinder()
	appFacingVersionRegexp = regexp.MustCompile(`(?i)^v?((?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*))(?:[-+].*)?$`)
)

type Handler struct {
	Service        *service.Service
	IdentityReader IdentityReader
	Headers        security.ServerHeaders
	Token          []byte
	Limiter        *security.QueryLimiter
	BuildCommit    string
	Capabilities   []string
	Logger         *slog.Logger
	// DisablePairing 为 true 时不注册 /p/:code。零值保持既有默认，继续注册配对页。
	DisablePairing bool
	pairingMu      sync.Mutex
	pairing        *pairingSession
}

func (h *Handler) Register(router *gin.Engine) {
	if h.Limiter == nil {
		h.Limiter = security.NewQueryLimiter(1, 5, 4)
	}
	router.GET("/", h.home)
	router.GET("/api/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	if !h.DisablePairing {
		router.GET("/p/:code", h.pairingPage)
	}
	appHeaders := h.Headers
	appHeaders.Version = appFacingVersion(appHeaders.Version)
	authenticated := router.Group("/api", appHeaders.Middleware(), security.Bearer(h.Token))
	authenticated.GET("/selfhost/v1/info", h.info)
	authenticated.GET("/v2/sources", h.sources)
	queries := authenticated.Group("", h.Limiter.Middleware())
	queries.POST("/v2/query", h.queryV2)
}

func appFacingVersion(version string) string {
	matches := appFacingVersionRegexp.FindStringSubmatch(strings.TrimSpace(version))
	if len(matches) != 2 {
		return "0.0.0"
	}
	return matches[1]
}

func (h *Handler) info(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"service": "pixel-telo-mast-selfhost", "version": appFacingVersion(h.Headers.Version), "api_version": 2, "instance_id": h.Headers.InstanceID, "build_commit": h.BuildCommit, "capabilities": h.Capabilities})
}

func (h *Handler) sources(c *gin.Context) { c.JSON(http.StatusOK, h.Service.ListSources()) }

type queryV2Request struct {
	Number  string   `json:"number"`
	Sources []string `json:"sources"`
}

func (h *Handler) queryV2(c *gin.Context) {
	var request queryV2Request
	if err := c.ShouldBindJSON(&request); err != nil {
		h.writeError(c, http.StatusBadRequest, "invalid_request")
		return
	}
	phoneNumber, ok := normalizeQueryPhone(request.Number)
	if !ok {
		h.writeError(c, http.StatusBadRequest, "invalid_request")
		return
	}
	if h.IdentityReader != nil {
		identity, err := h.IdentityReader.FindIdentityProfile(c.Request.Context(), phoneNumber)
		if err == nil && identity != nil {
			result := h.buildIdentityLookupResult(identity, request.Sources)
			c.JSON(http.StatusOK, makeQueryResponse(result, embeddedPhoneFinder.Find(identity.PhoneNumber)))
			return
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			logger := h.Logger
			if logger == nil {
				logger = slog.Default()
			}
			logger.Warn("baseline identity lookup failed", "error_type", "baseline_error")
		}
	}
	result, err := h.Service.LookupWithSources(c.Request.Context(), phoneNumber, request.Sources)
	if err != nil {
		h.writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, makeQueryResponse(result, embeddedPhoneFinder.Find(result.Record.PhoneNumber)))
}

func (h *Handler) buildIdentityLookupResult(record *domain.Record, rawSources []string) *domain.LookupResult {
	defaults := h.Service.ListSources().DefaultSources
	allowed := make(map[string]struct{}, len(defaults))
	for _, s := range defaults {
		allowed[s] = struct{}{}
	}
	seen := make(map[string]struct{}, len(rawSources))
	requested := make([]string, 0, len(rawSources))
	effective := make([]string, 0, len(rawSources))
	invalid := make([]string, 0)
	for _, s := range rawSources {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		requested = append(requested, s)
		if _, ok := allowed[s]; ok {
			effective = append(effective, s)
		} else {
			invalid = append(invalid, s)
		}
	}
	mode := domain.QueryModeV2
	if len(effective) == 0 {
		mode = domain.QueryModeV1Fallback
		effective = append([]string(nil), defaults...)
	}
	return &domain.LookupResult{
		Record:           record,
		QueryMode:        mode,
		RequestedSources: requested,
		EffectiveSources: effective,
		InvalidSources:   invalid,
	}
}

func (h *Handler) writeServiceError(c *gin.Context, err error) {
	status, code := errorStatus(err)
	requestID := ensureRequestID(c)
	logger := h.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Error("query failed", "status", status, "error_type", code, "request_id", requestID)
	c.JSON(status, gin.H{"error": code, "code": code, "request_id": requestID})
}

func (h *Handler) writeError(c *gin.Context, status int, code string) {
	requestID := ensureRequestID(c)
	c.JSON(status, gin.H{"error": code, "code": code, "request_id": requestID})
}

func ensureRequestID(c *gin.Context) string {
	requestID := c.Writer.Header().Get("X-Request-ID")
	if _, err := uuid.Parse(requestID); err != nil {
		requestID = uuid.NewString()
	}
	c.Header("X-Request-ID", requestID)
	return requestID
}
