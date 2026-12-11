package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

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
