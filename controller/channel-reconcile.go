package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func GetReconcileOverview(c *gin.Context) {
	periodType, startTs, endTs, err := parseReconcilePeriodQuery(c)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	overview, err := service.GetReconcileOverview(periodType, startTs, endTs)
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

func GetReconcileDetail(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Query("channel_id"))
	if err != nil || channelId <= 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("channel_id must be a positive integer"))
		return
	}
	periodType, startTs, endTs, err := parseReconcilePeriodQuery(c)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	detail, err := service.GetReconcileDetail(channelId, periodType, startTs, endTs)
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, detail)
}

func CaptureReconcileSnapshots(c *gin.Context) {
	result, err := service.CaptureChannelReconcileSnapshots(context.Background())
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// GetReconcileDaily returns the daily ledger: per-channel upstream cost, local
// consumption and profit plus the day's totals.
func GetReconcileDaily(c *gin.Context) {
	view, err := service.GetChannelReconcileDaily(c.Query("date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// RefreshReconcileDaily recomputes the ledger of one day and returns it.
func RefreshReconcileDaily(c *gin.Context) {
	view, err := service.RefreshChannelReconcileDaily(c.Query("date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetReconcileHistory returns daily totals for the requested date range.
func GetReconcileHistory(c *gin.Context) {
	view, err := service.GetChannelReconcileHistory(c.Query("start_date"), c.Query("end_date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetReconcileRange returns per-channel totals for a date range.
func GetReconcileRange(c *gin.Context) {
	view, err := service.GetChannelReconcileRange(c.Query("start_date"), c.Query("end_date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetReconcileCoverage reports which days of the range already have a ledger.
func GetReconcileCoverage(c *gin.Context) {
	view, err := service.GetChannelReconcileCoverage(c.Query("start_date"), c.Query("end_date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// RefreshReconcileRange recomputes and stores the ledger of the whole range.
func RefreshReconcileRange(c *gin.Context) {
	view, err := service.RefreshChannelReconcileRange(c.Query("start_date"), c.Query("end_date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetReconcileDifferences lists ledger rows that still need an operator
// decision: profit above the threshold, or no upstream data at all.
func GetReconcileDifferences(c *gin.Context) {
	threshold := 0.0
	if raw := strings.TrimSpace(c.Query("threshold")); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < 0 {
			common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("threshold must be a non-negative number"))
			return
		}
		threshold = value
	}
	view, err := service.GetReconcileDifferences(c.Query("start_date"), c.Query("end_date"), threshold)
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// UpdateReconcileDifference stores a reason category, note or manual upstream
// cost for one ledger row.
func UpdateReconcileDifference(c *gin.Context) {
	var request service.ReconcileDifferenceUpdate
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("Invalid request body"))
		return
	}
	row, err := service.UpdateReconcileDifference(request)
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, row)
}

// ExportReconcileCSV downloads the stored ledger as a CSV attachment.
func ExportReconcileCSV(c *gin.Context) {
	content, err := service.ExportReconcileCSV(c.Query("start_date"), c.Query("end_date"))
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	start := c.Query("start_date")
	end := c.Query("end_date")
	if start == "" {
		start = time.Now().In(service.GetReconcileLocation()).Format("2006-01-02")
	}
	if end == "" {
		end = start
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"reconciliation-%s-%s.csv\"", start, end))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(content))
}

// GetReconcileTaskStatus reports the scheduled snapshot task health.
func GetReconcileTaskStatus(c *gin.Context) {
	view, err := service.GetReconcileTaskStatus()
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetReconcileBreakdown splits local usage by model, user or group and
// allocates upstream cost in proportion to it.
func GetReconcileBreakdown(c *gin.Context) {
	dimension := c.DefaultQuery("dimension", "model")
	channelId, err := strconv.Atoi(c.DefaultQuery("channel_id", "0"))
	if err != nil || channelId < 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("channel_id must be a non-negative integer"))
		return
	}
	view, err := service.GetReconcileBreakdown(c.Query("start_date"), c.Query("end_date"), dimension, channelId)
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// GetReconcileKeyHistory lists the upstream key fingerprints a channel has
// used, so a rotated key keeps a visible trail.
func GetReconcileKeyHistory(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Query("channel_id"))
	if err != nil || channelId <= 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("channel_id must be a positive integer"))
		return
	}
	entries, err := service.GetReconcileKeyHistory(channelId)
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, entries)
}

// GetReconcileUnitRates returns the configured upstream unit rates.
func GetReconcileUnitRates(c *gin.Context) {
	items, err := service.GetReconcileUnitRates()
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, items)
}

// GetReconcileUnitRateChannels lists channels with their upstream address so a
// rate can be applied to every channel sharing one address.
func GetReconcileUnitRateChannels(c *gin.Context) {
	items, err := service.GetReconcileUnitRateChannels()
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, items)
}

// SaveReconcileUnitRates replaces the configured upstream unit rates and
// returns the stored result.
func SaveReconcileUnitRates(c *gin.Context) {
	var request struct {
		Rates []service.ReconcileUnitRate `json:"rates"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("Invalid request body"))
		return
	}
	if err := service.SaveReconcileUnitRates(request.Rates); err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	items, err := service.GetReconcileUnitRates()
	if err != nil {
		writeReconcileServiceError(c, err)
		return
	}
	common.ApiSuccess(c, items)
}

func parseReconcilePeriodQuery(c *gin.Context) (string, int64, int64, error) {
	periodType := c.DefaultQuery("period", service.ReconcilePeriodToday)
	startTs, err := parseOptionalQueryInt64(c, "start")
	if err != nil {
		return "", 0, 0, err
	}
	endTs, err := parseOptionalQueryInt64(c, "end")
	if err != nil {
		return "", 0, 0, err
	}
	if periodType == service.ReconcilePeriodCustom {
		if startTs <= 0 || endTs <= 0 {
			return "", 0, 0, errors.New("start and end are required for a custom period")
		}
		if startTs > endTs {
			return "", 0, 0, errors.New("start must not be after end")
		}
	}
	return periodType, startTs, endTs, nil
}

func parseOptionalQueryInt64(c *gin.Context, name string) (int64, error) {
	raw, ok := c.GetQuery(name)
	if !ok || raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return value, nil
}

func writeReconcileServiceError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrReconcileParameter) {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiErrorStatus(c, http.StatusInternalServerError, errors.New("Failed to build channel reconciliation"))
}
