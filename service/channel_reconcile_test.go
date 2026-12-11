package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestResolveReconcilePeriodBounds(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 11, 15, 30, 0, 0, loc) // Friday

	period, err := ResolveReconcilePeriod(ReconcilePeriodToday, 0, 0, now, loc)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 11, 0, 0, 0, 0, loc).Unix(), period.Start)
	require.Equal(t, now.Unix(), period.End)
	require.Equal(t, "CST", period.Timezone)

	period, err = ResolveReconcilePeriod(ReconcilePeriodWeek, 0, 0, now, loc)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 7, 0, 0, 0, 0, loc).Unix(), period.Start)

	period, err = ResolveReconcilePeriod(ReconcilePeriodMonth, 0, 0, now, loc)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 1, 0, 0, 0, 0, loc).Unix(), period.Start)

	period, err = ResolveReconcilePeriod(ReconcilePeriodYear, 0, 0, now, loc)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, loc).Unix(), period.Start)

	customStart := time.Date(2026, 12, 5, 10, 0, 0, 0, loc).Unix()
	customEnd := time.Date(2026, 12, 6, 23, 0, 0, 0, loc).Unix()
	period, err = ResolveReconcilePeriod(ReconcilePeriodCustom, customStart, customEnd, now, loc)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 5, 0, 0, 0, 0, loc).Unix(), period.Start)
	require.Equal(t, time.Date(2026, 12, 6, 23, 59, 59, 0, loc).Unix(), period.End)

	period, err = ResolveReconcilePeriod(ReconcilePeriodCustom, now.Unix()-3600, now.Unix(), now, loc)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 11, 0, 0, 0, 0, loc).Unix(), period.Start)
	require.Equal(t, now.Unix(), period.End)

	_, err = ResolveReconcilePeriod(ReconcilePeriodCustom, 0, customEnd, now, loc)
	require.ErrorIs(t, err, ErrReconcileParameter)

	_, err = ResolveReconcilePeriod(ReconcilePeriodCustom, customEnd, customStart, now, loc)
	require.ErrorIs(t, err, ErrReconcileParameter)

	_, err = ResolveReconcilePeriod(ReconcilePeriodCustom, customStart, now.Unix()+100, now, loc)
	require.ErrorIs(t, err, ErrReconcileParameter)

	_, err = ResolveReconcilePeriod("quarter", 0, 0, now, loc)
	require.ErrorIs(t, err, ErrReconcileParameter)
}

func resetReconcileTestTables(t *testing.T) {
	t.Helper()
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelReconcileSnapshot{}))
	for _, table := range []string{"channels", "logs", "channel_reconcile_snapshots"} {
		require.NoError(t, model.DB.Exec("DELETE FROM "+table).Error)
	}
	t.Cleanup(func() {
		for _, table := range []string{"channels", "logs", "channel_reconcile_snapshots"} {
			model.DB.Exec("DELETE FROM " + table)
		}
	})
}

func TestGetReconcileOverviewNewAPISnapshotDelta(t *testing.T) {
	resetReconcileTestTables(t)

	var statusRequests, usageRequests atomic.Int32
	var authHeader atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/status":
			statusRequests.Add(1)
			fmt.Fprint(w, `{"success":true,"data":{"quota_per_unit":100}}`)
		case "/api/usage/token/":
			usageRequests.Add(1)
			authHeader.Store(r.Header.Get("Authorization"))
			fmt.Fprint(w, `{"code":true,"message":"","data":{"total_used":1500,"total_available":250,"unlimited_quota":false}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99001,
		Type:    constant.ChannelTypeNewAPI,
		Name:    "reconcile-new-api",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-reconcile",
		BaseURL: &baseURL,
		Group:   "default",
	}
	require.NoError(t, model.DB.Create(channel).Error)

	now := time.Now()
	startBalance := 5.0
	require.NoError(t, model.CreateChannelReconcileSnapshot(&model.ChannelReconcileSnapshot{
		ChannelId:              channel.Id,
		UpstreamType:           ReconcileUpstreamNewAPI,
		CapturedAt:             now.Unix() - 5*24*60*60,
		BalanceUsd:             &startBalance,
		UpstreamTotalUsedQuota: 1000,
		QuotaPerUnit:           100,
	}))

	overview, err := GetReconcileOverview(ReconcilePeriodCustom, now.Unix()-2*24*60*60, now.Unix())
	require.NoError(t, err)
	require.Len(t, overview.Channels, 1)
	row := overview.Channels[0]
	require.Equal(t, ReconcileUpstreamNewAPI, row.UpstreamType)
	require.Equal(t, ReconcileStatusEstimated, row.Status)
	require.NotNil(t, row.UpstreamCost)
	require.InDelta(t, 5.0, *row.UpstreamCost, 1e-9)
	require.NotNil(t, row.UpstreamBalance)
	require.InDelta(t, 2.5, *row.UpstreamBalance, 1e-9)
	require.NotNil(t, row.Diff)
	require.InDelta(t, -5.0, *row.Diff, 1e-9)
	require.True(t, row.Anomaly)
	require.Equal(t, 1, overview.Summary.ChannelCount)
	require.Equal(t, 0.0, overview.Summary.LocalCost)
	require.InDelta(t, 5.0, overview.Summary.UpstreamCost, 1e-9)
	require.Equal(t, 1, overview.Summary.AnomalyChannels)
	require.Equal(t, int32(1), statusRequests.Load())
	require.Equal(t, int32(1), usageRequests.Load())
	require.Equal(t, "Bearer sk-reconcile", authHeader.Load())

	latest, err := model.GetLatestReconcileSnapshot(channel.Id)
	require.NoError(t, err)
	require.NotNil(t, latest)
	require.Equal(t, 1500.0, latest.UpstreamTotalUsedQuota)
	require.Greater(t, latest.CapturedAt, now.Unix()-60)
}

func TestFetchSub2APIUsageRangeUsesDailyTotal(t *testing.T) {
	var mutex sync.Mutex
	var authHeader, daysParam string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		authHeader = r.Header.Get("Authorization")
		daysParam = r.URL.Query().Get("days")
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"isValid": true,
			"remaining": 12.5,
			"balance": 99,
			"daily_usage": [
				{"date": "2026-12-10", "actual_cost": 1.5},
				{"date": "2026-12-11", "actual_cost": 2}
			],
			"model_stats": [{"actual_cost": 10}],
			"usage": {"total": {"actual_cost": 42}}
		}`)
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99002,
		Type:    constant.ChannelTypeSub2API,
		Name:    "reconcile-sub2api",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-first\nsk-second",
		BaseURL: &baseURL,
	}

	usage, err := FetchSub2APIUsageRange(channel, "2026-12-10", "2026-12-11", "Asia/Shanghai")
	require.NoError(t, err)
	require.InDelta(t, 10.0, usage.TotalActualCost, 1e-9)
	require.Equal(t, map[string]float64{"2026-12-10": 1.5, "2026-12-11": 2}, usage.Daily)
	require.NotNil(t, usage.BalanceUsd)
	require.InDelta(t, 12.5, *usage.BalanceUsd, 1e-9)
	mutex.Lock()
	require.Equal(t, "Bearer sk-first", authHeader)
	require.Equal(t, "2", daysParam)
	mutex.Unlock()
}

func TestFetchSub2APIDailyChunkedSplitsLongRange(t *testing.T) {
	var mutex sync.Mutex
	var windows []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startDate := r.URL.Query().Get("start_date")
		endDate := r.URL.Query().Get("end_date")
		mutex.Lock()
		windows = append(windows, startDate+".."+endDate)
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"isValid":true,"remaining":7,"model_stats":[{"actual_cost":4}],"daily_usage":[{"date":%q,"actual_cost":2},{"date":%q,"actual_cost":3}]}`, startDate, endDate)
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99003,
		Type:    constant.ChannelTypeSub2API,
		Name:    "reconcile-sub2api-chunked",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-chunked",
		BaseURL: &baseURL,
	}

	total, balance, daily, err := FetchSub2APIDailyChunked(channel, "2026-01-01", "2026-04-30", "Asia/Shanghai", 0)
	require.NoError(t, err)
	mutex.Lock()
	require.Equal(t, []string{"2026-01-01..2026-03-31", "2026-04-01..2026-04-30"}, windows)
	mutex.Unlock()

	require.InDelta(t, 8.0, total, 1e-9)
	require.NotNil(t, balance)
	require.InDelta(t, 7, *balance, 1e-9)
	require.Equal(t, map[string]float64{
		"2026-01-01": 2,
		"2026-03-31": 3,
		"2026-04-01": 2,
		"2026-04-30": 3,
	}, daily)
}
