package main

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/beilunyang/openhongguo/sdk"
	"github.com/gin-gonic/gin"
)

//go:embed web/index.html
var indexHTML []byte

//go:embed web/shaka-player.compiled.js
var shakaJS []byte

const (
	defaultPagerPages = 5
	maxPagerPages     = 50
	maxPageSize       = 200
)

type api struct {
	client *sdk.Client
	hls    *hlsServer
}

func newRouter(a *api) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	serveIndex := func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
	}
	r.GET("/", serveIndex)
	r.GET("/index.html", serveIndex)
	r.GET("/shaka-player.compiled.js", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Data(http.StatusOK, "text/javascript; charset=utf-8", shakaJS)
	})

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	g := r.Group("/api")
	{
		g.GET("/discover", a.discover)
		g.GET("/discover/all", a.discoverAll)

		g.GET("/search", a.search)
		g.GET("/search/all", a.searchAll)
		g.GET("/search/suggest", a.suggest)
		g.GET("/search/hot", a.hotSearch)
		g.GET("/search/cues", a.searchCues)

		g.GET("/new-releases", a.newReleases)

		g.GET("/series/batch", a.getSeriesBatch)
		g.GET("/series/:series_id", a.getSeries)
		g.GET("/series/:series_id/episodes", a.listEpisodes)
		g.GET("/series/:series_id/danmaku", a.listDanmaku)
		g.GET("/series/:series_id/seasons", a.seasons)
		g.GET("/series/:series_id/recommend", a.seriesRecommend)
		g.GET("/albums/:album_id", a.getAlbum)

		g.GET("/rank/short", a.shortRank)
		g.GET("/rank/filter/panel", a.shortFilterPanel)
		g.GET("/rank/filter", a.shortFilter)
		g.GET("/rank/rows", a.rankRows)
		g.GET("/rank/groups", a.rankGroups)
		g.GET("/rank/activity", a.ranking)

		g.GET("/categories/:category_id", a.categories)
		g.GET("/categories/:category_id/landing", a.categoryLanding)

		g.GET("/persons/:user_id", a.person)
		g.GET("/persons/:user_id/works", a.personWorks)

		g.GET("/playback/:episode_id", a.resolvePlayback)
		g.POST("/device/reset", a.resetDevice)

		if a.hls != nil {
			g.GET("/hls/:episode_id/:quality/index.m3u8", a.hls.index)
			g.GET("/hls/:episode_id/:quality/:file", a.hls.segment)
		}
	}

	return r
}

func (a *api) respond(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}

type apiError struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	Retryable    bool   `json:"retryable"`
	RetryAfterMS int64  `json:"retry_after_ms"`
}

func (a *api) fail(c *gin.Context, err error) {
	payload := errorPayload(err)
	c.AbortWithStatusJSON(statusFor(payload.Code), gin.H{"error": payload})
}

func (a *api) badRequest(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": apiError{
		Code:    "INVALID_PARAM",
		Message: message,
	}})
}

// errorCodes maps SDK sentinel errors to the same codes the language bindings
// use, so HTTP clients see one vocabulary across the SDK.
var errorCodes = []struct {
	err  error
	code string
}{
	{context.Canceled, "CANCELLED"},
	{context.DeadlineExceeded, "DEADLINE_EXCEEDED"},
	{sdk.ErrInvalidOptions, "INVALID_OPTIONS"},
	{sdk.ErrProfileNotFound, "PROFILE_NOT_FOUND"},
	{sdk.ErrSignerUnavailable, "SIGNER_UNAVAILABLE"},
	{sdk.ErrAuthenticationRequired, "AUTHENTICATION_REQUIRED"},
	{sdk.ErrNotProtected, "NOT_PROTECTED"},
	{sdk.ErrDRMProtected, "DRM_PROTECTED"},
	{sdk.ErrAnonymousLimited, "ANONYMOUS_LIMITED"},
	{sdk.ErrRateLimited, "RATE_LIMITED"},
	{sdk.ErrTransport, "TRANSPORT"},
	{sdk.ErrSignatureRejected, "SIGNATURE_REJECTED"},
	{sdk.ErrContentUnavailable, "CONTENT_UNAVAILABLE"},
	{sdk.ErrParamInvalid, "PARAM_INVALID"},
	{sdk.ErrChallengeRequired, "CHALLENGE_REQUIRED"},
	{sdk.ErrDeviceRejected, "DEVICE_REJECTED"},
	{sdk.ErrEndOfList, "END_OF_LIST"},
	{sdk.ErrAlbumUnavailable, "ALBUM_UNAVAILABLE"},
}

func errorPayload(err error) apiError {
	code := "UNKNOWN"
	for _, e := range errorCodes {
		if errors.Is(err, e.err) {
			code = e.code
			break
		}
	}
	return apiError{
		Code:         code,
		Message:      err.Error(),
		Retryable:    sdk.Retryable(err),
		RetryAfterMS: sdk.RetryAfter(err, 0).Milliseconds(),
	}
}

func statusFor(code string) int {
	switch code {
	case "INVALID_PARAM", "INVALID_OPTIONS", "PARAM_INVALID":
		return http.StatusBadRequest
	case "AUTHENTICATION_REQUIRED":
		return http.StatusUnauthorized
	case "CHALLENGE_REQUIRED":
		return http.StatusForbidden
	case "CONTENT_UNAVAILABLE", "ALBUM_UNAVAILABLE", "END_OF_LIST":
		return http.StatusNotFound
	case "NOT_PROTECTED", "DRM_PROTECTED":
		return http.StatusUnprocessableEntity
	case "RATE_LIMITED":
		return http.StatusTooManyRequests
	case "SIGNER_UNAVAILABLE", "ANONYMOUS_LIMITED", "DEVICE_REJECTED":
		return http.StatusServiceUnavailable
	case "TRANSPORT", "SIGNATURE_REJECTED":
		return http.StatusBadGateway
	case "CANCELLED":
		return 499
	case "DEADLINE_EXCEEDED":
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

// pathID returns the named path parameter after checking it matches the
// numeric ID shape the SDK accepts.
func (a *api) pathID(c *gin.Context, name string) (string, bool) {
	id := c.Param(name)
	if !validID(id) {
		a.badRequest(c, name+" must be a 4-25 digit ID")
		return "", false
	}
	return id, true
}

func (a *api) queryID(c *gin.Context, name string) (string, bool) {
	id := strings.TrimSpace(c.Query(name))
	if !validID(id) {
		a.badRequest(c, name+" must be a 4-25 digit ID")
		return "", false
	}
	return id, true
}

func (a *api) requiredQuery(c *gin.Context, name string) (string, bool) {
	v := strings.TrimSpace(c.Query(name))
	if v == "" {
		a.badRequest(c, "missing "+name)
		return "", false
	}
	return v, true
}

// intQuery parses an optional integer query parameter. Values outside
// [min, max] are rejected; an absent parameter yields def.
func (a *api) intQuery(c *gin.Context, name string, def, min, max int) (int, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		a.badRequest(c, name+" must be an integer between "+strconv.Itoa(min)+" and "+strconv.Itoa(max))
		return 0, false
	}
	return n, true
}

func (a *api) enumQuery(c *gin.Context, name, value string, allowed ...string) bool {
	for _, v := range allowed {
		if value == v {
			return true
		}
	}
	a.badRequest(c, name+" must be one of: "+strings.Join(allowed, ", "))
	return false
}

func validID(id string) bool {
	if len(id) < 4 || len(id) > 25 {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validDate(v string) bool {
	_, err := time.Parse("20060102", v)
	return err == nil
}

// parsePairs reads repeated "key:value" query parameters. Short-drama
// selections keep every value for a key; landing filters keep one.
func parsePairs(values []string) (map[string][]string, error) {
	out := make(map[string][]string, len(values))
	for _, pair := range values {
		key, value, ok := strings.Cut(strings.TrimSpace(pair), ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			return nil, errors.New("each pair must look like key:value with both parts non-empty")
		}
		out[key] = append(out[key], value)
	}
	return out, nil
}

func firstValues(pairs map[string][]string) map[string]string {
	out := make(map[string]string, len(pairs))
	for key, values := range pairs {
		out[key] = values[0]
	}
	return out
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
