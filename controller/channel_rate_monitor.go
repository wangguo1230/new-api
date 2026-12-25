package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// GetUpstreamRateMonitorSettings returns the upstream rate monitor
// configuration with the state of every monitored channel.
func GetUpstreamRateMonitorSettings(c *gin.Context) {
	common.ApiSuccess(c, service.GetUpstreamRateMonitorSettings())
}

// SaveUpstreamRateMonitorSettings stores the upstream rate monitor
// configuration and returns the stored result.
func SaveUpstreamRateMonitorSettings(c *gin.Context) {
	var request service.UpstreamRateSettings
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("Invalid request body"))
		return
	}
	if err := service.SaveUpstreamRateMonitorSettings(request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiSuccess(c, service.GetUpstreamRateMonitorSettings())
}

// SaveUpstreamRateCredential stores the upstream account of one channel. The
// password is sealed before it is stored and is never echoed back.
func SaveUpstreamRateCredential(c *gin.Context) {
	var request struct {
		ChannelId int    `json:"channel_id"`
		Account   string `json:"account"`
		Password  string `json:"password"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("Invalid request body"))
		return
	}
	if err := service.SaveUpstreamRateCredential(request.ChannelId, request.Account, request.Password); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// VerifyUpstreamRateChannel logs in when needed and reads the upstream group
// rates once, to tell a working account from one that lost its permission or
// its password.
func VerifyUpstreamRateChannel(c *gin.Context) {
	var request struct {
		ChannelId int `json:"channel_id"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("Invalid request body"))
		return
	}
	if request.ChannelId <= 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("channel_id must be a positive integer"))
		return
	}
	status, message, err := service.VerifyUpstreamRateChannel(request.ChannelId)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadGateway, errors.New("Failed to test the upstream connection: "+service.UpstreamRateSafeError(err)))
		return
	}
	common.ApiSuccess(c, gin.H{"status": status, "message": message})
}

// RefreshUpstreamRateMonitor collects the upstream group rates of every enabled
// channel once, without touching the schedule of the collector.
func RefreshUpstreamRateMonitor(c *gin.Context) {
	result, err := service.RefreshUpstreamRateMonitor(c.Request.Context())
	if err != nil {
		if errors.Is(err, service.ErrUpstreamRateRedisUnavailable) || errors.Is(err, common.ErrSecretBoxKeyUnavailable) {
			common.ApiErrorStatus(c, http.StatusServiceUnavailable, errors.New("Upstream rate monitoring is paused: Redis or the credential key is unavailable"))
			return
		}
		common.ApiErrorStatus(c, http.StatusInternalServerError, errors.New("Failed to collect the upstream group rates"))
		return
	}
	common.ApiSuccess(c, gin.H{"channels": result.Channels})
}

// GetUpstreamRateChanges returns one page of detected upstream group rate
// changes.
func GetUpstreamRateChanges(c *gin.Context) {
	channelId := 0
	if raw := strings.TrimSpace(c.Query("channel_id")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("channel_id must be a positive integer"))
			return
		}
		channelId = parsed
	}
	page, err := parseUpstreamRatePositiveQuery(c, "page", 1)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	pageSize, err := parseUpstreamRatePositiveQuery(c, "page_size", 20)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	view, err := service.ListUpstreamRateChanges(channelId, c.Query("start_date"), c.Query("end_date"), page, pageSize)
	if err != nil {
		writeUpstreamRateQueryError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetUpstreamRateHistory returns every observed multiplier of one group.
func GetUpstreamRateHistory(c *gin.Context) {
	channelId, err := strconv.Atoi(strings.TrimSpace(c.Query("channel_id")))
	if err != nil || channelId <= 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("channel_id must be a positive integer"))
		return
	}
	groupId := strings.TrimSpace(c.Query("group_id"))
	if groupId == "" {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("group_id must not be empty"))
		return
	}
	view, err := service.GetUpstreamRateHistory(channelId, groupId)
	if err != nil {
		writeUpstreamRateQueryError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

func parseUpstreamRatePositiveQuery(c *gin.Context, name string, fallback int) (int, error) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, errors.New(name + " must be a positive integer")
	}
	return value, nil
}

func writeUpstreamRateQueryError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrUpstreamRateParameter) {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiErrorStatus(c, http.StatusInternalServerError, errors.New("Failed to read the upstream rate monitor"))
}
