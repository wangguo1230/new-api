package service

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	today := time.Now().In(loc).Format(reconcileTimeFormat)
	todayDate, err := time.Parse(reconcileTimeFormat, today)
	require.NoError(t, err)
	startDate := todayDate.AddDate(0, 0, -3).Format(reconcileTimeFormat)
	endDate := todayDate.AddDate(0, 0, -2).Format(reconcileTimeFormat)
	beforeStart := todayDate.AddDate(0, 0, -4).Format(reconcileTimeFormat)
	afterEnd := todayDate.AddDate(0, 0, -1).Format(reconcileTimeFormat)

	var mutex sync.Mutex
	var authHeader, daysParam string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		authHeader = r.Header.Get("Authorization")
		daysParam = r.URL.Query().Get("days")
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"isValid": true,
			"remaining": 12.5,
			"balance": 99,
			"daily_usage": [
				{"date": %q, "actual_cost": 7},
				{"date": %q, "actual_cost": 1.5},
				{"date": %q, "actual_cost": 2},
				{"date": %q, "actual_cost": 99}
			],
			"model_stats": [{"actual_cost": 10}],
			"usage": {"total": {"actual_cost": 42}}
		}`, beforeStart, startDate, endDate, afterEnd)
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

	usage, err := FetchSub2APIUsageRange(channel, startDate, endDate, "Asia/Shanghai")
	require.NoError(t, err)
	require.InDelta(t, 3.5, usage.TotalActualCost, 1e-9)
	require.Equal(t, map[string]float64{startDate: 1.5, endDate: 2}, usage.Daily)
	require.NotNil(t, usage.BalanceUsd)
	require.InDelta(t, 12.5, *usage.BalanceUsd, 1e-9)
	require.Equal(t, todayDate.AddDate(0, 0, -3).Format(reconcileTimeFormat), usage.WindowStart)
	require.Equal(t, today, usage.WindowEnd)
	mutex.Lock()
	require.Equal(t, "Bearer sk-first", authHeader)
	// Sub2API's daily_usage only honours days, so it must cover today back to
	// startDate rather than the queried span (2 days).
	require.Equal(t, "4", daysParam)
	mutex.Unlock()
}

func TestFetchSub2APIUsageRangeFallsBackToTodayCost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"isValid": true,
			"remaining": 5,
			"daily_usage": [],
			"model_stats": [{"actual_cost": 9}],
			"usage": {"today": {"actual_cost": 0.25}, "total": {"actual_cost": 9}}
		}`)
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99004,
		Type:    constant.ChannelTypeSub2API,
		Name:    "reconcile-sub2api-today",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-today",
		BaseURL: &baseURL,
	}

	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	today := time.Now().In(loc).Format(reconcileTimeFormat)
	todayDate, err := time.Parse(reconcileTimeFormat, today)
	require.NoError(t, err)
	usage, err := FetchSub2APIUsageRange(channel, today, today, "Asia/Shanghai")
	require.NoError(t, err)
	require.InDelta(t, 0.25, usage.TotalActualCost, 1e-9)
	require.Equal(t, map[string]float64{today: 0.25}, usage.Daily)
	status, reason := sub2APIUsageStatus(usage, today, today)
	require.Equal(t, ReconcileStatusExact, status)
	require.Empty(t, reason)

	// A historical range without per-day buckets falls back to the range
	// filtered model_stats total. That value is a whole-range total and must
	// not be split into daily buckets.
	historicalStart := todayDate.AddDate(0, 0, -3).Format(reconcileTimeFormat)
	historicalEnd := todayDate.AddDate(0, 0, -2).Format(reconcileTimeFormat)
	historical, err := FetchSub2APIUsageRange(channel, historicalStart, historicalEnd, "Asia/Shanghai")
	require.NoError(t, err)
	require.InDelta(t, 9.0, historical.TotalActualCost, 1e-9)
	require.Empty(t, historical.Daily)
}

func TestFetchSub2APIUsageRangeCapsRollingWindowAt90Days(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	today := time.Now().In(loc).Format(reconcileTimeFormat)
	todayDate, err := time.Parse(reconcileTimeFormat, today)
	require.NoError(t, err)
	startDate := todayDate.AddDate(0, 0, -119).Format(reconcileTimeFormat)

	var mutex sync.Mutex
	var daysParam string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		daysParam = r.URL.Query().Get("days")
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"isValid":true,"remaining":7,"daily_usage":[{"date":%q,"actual_cost":2}]}`, today)
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99003,
		Type:    constant.ChannelTypeSub2API,
		Name:    "reconcile-sub2api-window",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-window",
		BaseURL: &baseURL,
	}

	usage, err := FetchSub2APIUsageRange(channel, startDate, today, "Asia/Shanghai")
	require.NoError(t, err)
	mutex.Lock()
	require.Equal(t, "90", daysParam)
	mutex.Unlock()
	require.Equal(t, todayDate.AddDate(0, 0, -89).Format(reconcileTimeFormat), usage.WindowStart)
	require.Equal(t, today, usage.WindowEnd)
	require.InDelta(t, 2.0, usage.TotalActualCost, 1e-9)
	require.Equal(t, map[string]float64{today: 2}, usage.Daily)

	status, reason := sub2APIUsageStatus(usage, startDate, today)
	require.Equal(t, ReconcileStatusUnavailable, status)
	require.Equal(t, reconcileReasonSub2APIOutOfWindow, reason)
}

func TestBuildReconcileChannelDailyRowsSub2APIMissingBuckets(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	now := time.Now().In(loc)
	today := now.Format(reconcileTimeFormat)
	todayDate, err := time.Parse(reconcileTimeFormat, today)
	require.NoError(t, err)
	yesterday := todayDate.AddDate(0, 0, -1).Format(reconcileTimeFormat)
	dayBefore := todayDate.AddDate(0, 0, -2).Format(reconcileTimeFormat)
	oldDate := todayDate.AddDate(0, 0, -100).Format(reconcileTimeFormat)

	var mutex sync.Mutex
	var daysParam string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		daysParam = r.URL.Query().Get("days")
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"isValid":true,"remaining":4,"daily_usage":[{"date":%q,"actual_cost":1.5},{"date":%q,"actual_cost":2}]}`, today, yesterday)
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99005,
		Type:    constant.ChannelTypeSub2API,
		Name:    "reconcile-sub2api-daily",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-daily",
		BaseURL: &baseURL,
	}
	dates := []string{oldDate, dayBefore, yesterday, today}
	localByDate := map[string]map[int]int64{
		yesterday: {channel.Id: int64(3 * common.QuotaPerUnit)},
		today:     {channel.Id: int64(common.QuotaPerUnit)},
	}

	rows := buildReconcileChannelDailyRows(channel, dates, today, now, loc, localByDate)
	require.Len(t, rows, 4)
	byDate := make(map[string]*model.ChannelReconcileDaily, len(rows))
	for _, row := range rows {
		byDate[row.Date] = row
	}

	// A date older than the 90-day window is unavailable, never a fake zero.
	require.Equal(t, ReconcileStatusUnavailable, byDate[oldDate].Status)
	require.Nil(t, byDate[oldDate].UpstreamCost)
	require.Equal(t, reconcileReasonSub2APIOutOfWindow, byDate[oldDate].Reason)

	// A date inside the window without a bucket is unavailable, not exact 0.
	require.Equal(t, ReconcileStatusUnavailable, byDate[dayBefore].Status)
	require.Nil(t, byDate[dayBefore].UpstreamCost)
	require.Equal(t, reconcileReasonSub2APINoDailyData, byDate[dayBefore].Reason)

	require.Equal(t, ReconcileStatusExact, byDate[yesterday].Status)
	require.NotNil(t, byDate[yesterday].UpstreamCost)
	require.InDelta(t, 2.0, *byDate[yesterday].UpstreamCost, 1e-9)
	require.NotNil(t, byDate[yesterday].Profit)
	require.InDelta(t, 1.0, *byDate[yesterday].Profit, 1e-9)
	require.Equal(t, ReconcileStatusExact, byDate[today].Status)
	require.NotNil(t, byDate[today].UpstreamCost)
	require.InDelta(t, 1.5, *byDate[today].UpstreamCost, 1e-9)
	require.NotNil(t, byDate[today].Profit)
	require.InDelta(t, -0.5, *byDate[today].Profit, 1e-9)

	mutex.Lock()
	require.Equal(t, "90", daysParam)
	mutex.Unlock()
}

func TestNewAPIReconcileStatus(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	start := time.Date(2026, 12, 13, 0, 0, 0, 0, loc).Unix()
	end := time.Date(2026, 12, 13, 23, 59, 59, 0, loc).Unix()
	period := ReconcilePeriod{Type: ReconcilePeriodCustom, Start: start, End: end}

	cases := []struct {
		name            string
		startCapturedAt int64
		endCapturedAt   int64
		wantStatus      string
		wantReason      string
	}{
		{"both readings near midnight are exact", start - 300, end - 300, ReconcileStatusExact, ""},
		{"a late baseline falls back to estimated", start - 2700, end - 300, ReconcileStatusEstimated, reconcileReasonEstimated},
		{"a stale end reading falls back to estimated", start - 300, end - 2700, ReconcileStatusEstimated, reconcileReasonEstimated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, reason := newAPIReconcileStatus(period, tc.startCapturedAt, tc.endCapturedAt)
			require.Equal(t, tc.wantStatus, status)
			require.Equal(t, tc.wantReason, reason)
		})
	}
}

func TestUpdateReconcileDifferenceClearsManualCost(t *testing.T) {
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelReconcileDaily{}))
	require.NoError(t, model.DB.Exec("DELETE FROM channel_reconcile_daily").Error)
	t.Cleanup(func() {
		model.DB.Exec("DELETE FROM channel_reconcile_daily")
	})

	upstream := 5.0
	profit := -4.0
	require.NoError(t, model.DB.Create(&model.ChannelReconcileDaily{
		Date:         "2026-12-14",
		ChannelId:    93001,
		ChannelName:  "delta",
		LocalCost:    1,
		UpstreamCost: &upstream,
		Profit:       &profit,
		Status:       ReconcileStatusEstimated,
	}).Error)

	handled := true
	manual := 4.0
	updated, err := UpdateReconcileDifference(ReconcileDifferenceUpdate{
		Date:               "2026-12-14",
		ChannelId:          93001,
		ReasonCategory:     "shared_key",
		Note:               "operator note",
		ManualUpstreamCost: &manual,
		Handled:            &handled,
	})
	require.NoError(t, err)
	require.NotNil(t, updated.Profit)
	require.InDelta(t, -3.0, *updated.Profit, 1e-9)
	require.NotNil(t, updated.HandledAt)

	cleared, err := UpdateReconcileDifference(ReconcileDifferenceUpdate{
		Date:            "2026-12-14",
		ChannelId:       93001,
		ClearManualCost: true,
	})
	require.NoError(t, err)
	require.Nil(t, cleared.ManualUpstreamCost)
	require.NotNil(t, cleared.Profit)
	// Clearing the manual override restores the measured profit.
	require.InDelta(t, -4.0, *cleared.Profit, 1e-9)
}

func TestCheckChannelKeyConflicts(t *testing.T) {
	resetReconcileTestTables(t)
	baseURL := "http://127.0.0.1"
	require.NoError(t, model.DB.Create(&model.Channel{
		Id:      82001,
		Type:    constant.ChannelTypeNewAPI,
		Name:    "alpha",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-alpha\nsk-alpha-sibling",
		BaseURL: &baseURL,
		Group:   "default",
	}).Error)

	// Another channel cannot take an existing key, including a sibling key of a
	// multi-key channel.
	err := CheckChannelKeyConflicts([]*model.Channel{{Id: 82002, Name: "beta", Key: "sk-alpha"}}, 0)
	require.ErrorContains(t, err, "alpha")
	require.ErrorContains(t, err, "#82001")
	err = CheckChannelKeyConflicts([]*model.Channel{{Id: 82002, Name: "beta", Key: " sk-alpha-sibling "}}, 0)
	require.ErrorContains(t, err, "alpha")

	// The owning channel may keep its own key, and a fresh key passes.
	require.NoError(t, CheckChannelKeyConflicts([]*model.Channel{{Id: 82001, Name: "alpha", Key: "sk-alpha"}}, 82001))
	require.NoError(t, CheckChannelKeyConflicts([]*model.Channel{{Id: 82002, Name: "beta", Key: " sk-new \n"}}, 0))

	// One request that would create two channels with the same key is rejected.
	err = CheckChannelKeyConflicts([]*model.Channel{
		{Id: 82003, Name: "batch-1", Key: "sk-dup"},
		{Id: 82004, Name: "batch-2", Key: "sk-dup"},
	}, 0)
	require.ErrorContains(t, err, "more than once")
}

func TestChannelReconcileIntervalAt(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	base := 30 * time.Minute
	cases := []struct {
		minuteOfDay int
		want        time.Duration
	}{
		{12*60 + 30, 30 * time.Minute},
		{23*60 + 44, 30 * time.Minute},
		{23*60 + 45, 5 * time.Minute},
		{0, 5 * time.Minute},
		{9, 5 * time.Minute},
		{10, 30 * time.Minute},
	}
	for _, tc := range cases {
		now := time.Date(2026, 12, 15, tc.minuteOfDay/60, tc.minuteOfDay%60, 0, 0, loc)
		require.Equal(t, tc.want, channelReconcileIntervalAt(now, base), "minute of day %d", tc.minuteOfDay)
	}

	// A base cadence faster than the midnight window is kept as-is.
	require.Equal(t, 2*time.Minute, channelReconcileIntervalAt(time.Date(2026, 12, 15, 0, 0, 0, 0, loc), 2*time.Minute))
}

func TestRenderReconcileCSVChineseAndSummary(t *testing.T) {
	upstreamA := 2.5
	profitA := 1.25
	upstreamB := 1.0
	profitB := -0.5
	manual := 0.8
	handled := int64(1765728000)
	rows := []*model.ChannelReconcileDaily{
		{Date: "2026-12-14", ChannelId: 1, ChannelName: "渠道甲", UpstreamType: ReconcileUpstreamNewAPI, LocalCost: 3.75, UpstreamCost: &upstreamA, Profit: &profitA, Status: ReconcileStatusExact, DuplicateKey: true, DuplicateKeyGroup: []int{1, 2}},
		{Date: "2026-12-14", ChannelId: 2, ChannelName: "渠道乙", UpstreamType: ReconcileUpstreamSub2API, LocalCost: 0.5, UpstreamCost: &upstreamB, Profit: &profitB, Status: ReconcileStatusEstimated, Reason: reconcileReasonEstimated, ReasonCategory: "shared_key", Note: "已核对", ManualUpstreamCost: &manual, HandledAt: &handled},
		{Date: "2026-12-14", ChannelId: 3, ChannelName: "渠道丙", UpstreamType: ReconcileUpstreamUnknown, LocalCost: 0.4, Status: ReconcileStatusUnavailable, Reason: reconcileReasonNoEndSnapshot},
	}

	content, err := renderReconcileCSV(rows)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(content, "\xEF\xBB\xBF"))

	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(content, "\xEF\xBB\xBF"))).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 5)
	require.Equal(t, reconcileCSVHeaders, records[0])

	require.Equal(t, "精确", records[1][7])
	require.Equal(t, "估算", records[2][7])
	require.Equal(t, "不可用", records[3][7])
	require.Equal(t, "根据累计用量快照估算，精度取决于快照间隔", records[2][8])
	require.Equal(t, "共用 Key", records[2][9])
	require.Equal(t, "缺少期末快照", records[3][8])
	require.Equal(t, "未知", records[3][3])
	require.Equal(t, "是（与 #2 共用）", records[1][13])
	require.Equal(t, "", records[2][13])

	summary := records[4]
	require.Equal(t, "合计", summary[0])
	require.Contains(t, summary[2], "上游覆盖 2 行")
	require.Equal(t, "4.6500", summary[4])
	require.Equal(t, "3.5000", summary[5])
	require.Equal(t, "0.7500", summary[6])
	require.Equal(t, "", summary[13])
}

func TestPreserveReconcileAdjustmentsKeepsFinalizedReading(t *testing.T) {
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelReconcileDaily{}))
	require.NoError(t, model.DB.Exec("DELETE FROM channel_reconcile_daily").Error)
	t.Cleanup(func() {
		model.DB.Exec("DELETE FROM channel_reconcile_daily")
	})

	finalizedAt := int64(1766000000)
	upstream := 5.0
	profit := 5.0
	require.NoError(t, model.DB.Create(&model.ChannelReconcileDaily{
		Date: "2026-12-18", ChannelId: 94001, ChannelName: "sub", UpstreamType: ReconcileUpstreamSub2API,
		LocalCost: 10, UpstreamCost: &upstream, Profit: &profit, Status: ReconcileStatusExact, FinalizedAt: &finalizedAt,
	}).Error)
	todayUpstream := 7.0
	todayProfit := 3.0
	require.NoError(t, model.DB.Create(&model.ChannelReconcileDaily{
		Date: "2026-12-19", ChannelId: 94001, ChannelName: "sub", UpstreamType: ReconcileUpstreamSub2API,
		LocalCost: 10, UpstreamCost: &todayUpstream, Profit: &todayProfit, Status: ReconcileStatusExact,
	}).Error)

	computed := []*model.ChannelReconcileDaily{
		{Date: "2026-12-18", ChannelId: 94001, ChannelName: "sub", LocalCost: 10, Status: ReconcileStatusUnavailable, Reason: reconcileReasonSub2APINoDailyData, FinalizedAt: &finalizedAt},
		{Date: "2026-12-19", ChannelId: 94001, ChannelName: "sub", LocalCost: 10, Status: ReconcileStatusUnavailable, Reason: reconcileReasonSub2APINoDailyData},
	}
	preserveReconcileAdjustments(computed, []string{"2026-12-18", "2026-12-19"})

	// A finalized day must not be blanked when the recompute lacks a reading.
	require.NotNil(t, computed[0].UpstreamCost)
	require.InDelta(t, 5.0, *computed[0].UpstreamCost, 1e-9)
	require.NotNil(t, computed[0].Profit)
	require.InDelta(t, 5.0, *computed[0].Profit, 1e-9)
	require.Equal(t, ReconcileStatusExact, computed[0].Status)
	require.Equal(t, ReconcileUpstreamSub2API, computed[0].UpstreamType)
	// Today is still open, so its unavailable recompute is kept as-is.
	require.Nil(t, computed[1].UpstreamCost)
	require.Equal(t, ReconcileStatusUnavailable, computed[1].Status)
}

func TestApplyReconcileSharedKeyDedup(t *testing.T) {
	resetReconcileTestTables(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelReconcileDaily{}))
	require.NoError(t, model.DB.Exec("DELETE FROM channel_reconcile_daily").Error)
	t.Cleanup(func() {
		model.DB.Exec("DELETE FROM channels")
		model.DB.Exec("DELETE FROM channel_reconcile_daily")
	})

	require.NoError(t, model.DB.Create(&model.Channel{
		Id: 92001, Type: constant.ChannelTypeSub2API, Name: "shared-a",
		Status: common.ChannelStatusEnabled, Key: "sk-shared-dedup", Group: "default",
	}).Error)
	require.NoError(t, model.DB.Create(&model.Channel{
		Id: 92002, Type: constant.ChannelTypeSub2API, Name: "shared-b",
		Status: common.ChannelStatusEnabled, Key: "sk-shared-dedup", Group: "default",
	}).Error)

	readingA := 100.0
	readingB := 60.0 // stale reading from the sibling sharing the same key
	profitA := -100.0
	profitB := 30.0
	rows := []*model.ChannelReconcileDaily{
		{Date: "2026-12-18", ChannelId: 92001, ChannelName: "shared-a", LocalCost: 10, UpstreamCost: &readingA, Profit: &profitA},
		{Date: "2026-12-18", ChannelId: 92002, ChannelName: "shared-b", LocalCost: 30, UpstreamCost: &readingB, Profit: &profitB},
	}

	applyReconcileSharedKeyDedup(rows)

	require.True(t, rows[0].DuplicateKey)
	require.True(t, rows[1].DuplicateKey)
	require.Equal(t, []int{92001, 92002}, rows[0].DuplicateKeyGroup)
	require.Equal(t, []int{92001, 92002}, rows[1].DuplicateKeyGroup)
	// The shared cost is billed once (largest reading) and split 10:30.
	require.InDelta(t, 25.0, *rows[0].UpstreamCost, 1e-9)
	require.InDelta(t, 75.0, *rows[1].UpstreamCost, 1e-9)
	require.InDelta(t, -15.0, *rows[0].Profit, 1e-9)
	require.InDelta(t, -45.0, *rows[1].Profit, 1e-9)
}

func TestApplyReconcileSharedKeyDedupCoversDisabledAndDeletedTwins(t *testing.T) {
	resetReconcileTestTables(t)
	require.NoError(t, model.DB.AutoMigrate(&model.ChannelReconcileDaily{}, &model.ChannelReconcileKeyHistory{}))
	require.NoError(t, model.DB.Exec("DELETE FROM channel_reconcile_daily").Error)
	require.NoError(t, model.DB.Exec("DELETE FROM channel_reconcile_key_history").Error)
	t.Cleanup(func() {
		model.DB.Exec("DELETE FROM channels")
		model.DB.Exec("DELETE FROM channel_reconcile_daily")
		model.DB.Exec("DELETE FROM channel_reconcile_key_history")
	})

	require.NoError(t, model.DB.Create(&model.Channel{
		Id: 92011, Type: constant.ChannelTypeSub2API, Name: "live",
		Status: common.ChannelStatusEnabled, Key: "sk-shared-twin", Group: "default",
	}).Error)
	require.NoError(t, model.DB.Create(&model.Channel{
		Id: 92012, Type: constant.ChannelTypeSub2API, Name: "disabled",
		Status: common.ChannelStatusManuallyDisabled, Key: "sk-shared-twin", Group: "default",
	}).Error)
	// 92013 was deleted from the console, so only its key fingerprint is left.
	fingerprint, masked := reconcileKeyFingerprint("sk-shared-twin")
	require.NoError(t, model.RecordChannelReconcileKey(92013, fingerprint, masked, time.Now().Unix()))

	reading := 300.0
	rows := []*model.ChannelReconcileDaily{
		{Date: "2026-12-18", ChannelId: 92011, ChannelName: "live", LocalCost: 10, UpstreamCost: &reading},
		{Date: "2026-12-18", ChannelId: 92012, ChannelName: "disabled", LocalCost: 0, UpstreamCost: &reading},
		{Date: "2026-12-18", ChannelId: 92013, ChannelName: "deleted", LocalCost: 0, UpstreamCost: &reading},
	}

	applyReconcileSharedKeyDedup(rows)

	for _, row := range rows {
		require.True(t, row.DuplicateKey)
		require.Equal(t, []int{92011, 92012, 92013}, row.DuplicateKeyGroup)
	}
	// The shared 300 is billed once and split by local usage, so the twins
	// without local consumption stop carrying a fake loss.
	require.InDelta(t, 300.0, *rows[0].UpstreamCost, 1e-9)
	require.InDelta(t, 0.0, *rows[1].UpstreamCost, 1e-9)
	require.InDelta(t, 0.0, *rows[2].UpstreamCost, 1e-9)
	require.InDelta(t, -290.0, *rows[0].Profit, 1e-9)
	require.InDelta(t, 0.0, *rows[1].Profit, 1e-9)
	require.InDelta(t, 0.0, *rows[2].Profit, 1e-9)
}

func TestChannelReconcileSnapshotIntervalDefault(t *testing.T) {
	// Old deploy scripts do not set the variable at all, so empty and invalid
	// values must keep the built-in cadence.
	for _, raw := range []string{"", "abc", "0", "-5", "100000"} {
		t.Setenv("CHANNEL_RECONCILE_SNAPSHOT_INTERVAL_MINUTES", raw)
		require.Equal(t, 30*time.Minute, ChannelReconcileSnapshotInterval(), "raw %q", raw)
		require.Equal(t, int64(1800), reconcileSnapshotFreshWindowSeconds())
	}

	t.Setenv("CHANNEL_RECONCILE_SNAPSHOT_INTERVAL_MINUTES", "60")
	require.Equal(t, 60*time.Minute, ChannelReconcileSnapshotInterval())
	// The fresh window follows the cadence but never drops below the live window.
	require.Equal(t, int64(3600), reconcileSnapshotFreshWindowSeconds())

	t.Setenv("CHANNEL_RECONCILE_SNAPSHOT_INTERVAL_MINUTES", "1")
	require.Equal(t, int64(reconcileRealtimeWindowSeconds), reconcileSnapshotFreshWindowSeconds())
}

func TestReconcileEnvFallbacks(t *testing.T) {
	// Unset or broken values fall back to the built-in defaults.
	for _, raw := range []string{"", "abc", "NaN", "Inf", "-1"} {
		t.Setenv("CHANNEL_RECONCILE_LOW_BALANCE_USD", raw)
		require.Equal(t, 100.0, ReconcileLowBalanceThreshold(), "raw %q", raw)
	}
	t.Setenv("CHANNEL_RECONCILE_LOW_BALANCE_USD", " 25 ")
	require.Equal(t, 25.0, ReconcileLowBalanceThreshold())

	t.Setenv("CHANNEL_RECONCILE_TIMEZONE", "")
	require.Equal(t, "Asia/Shanghai", GetReconcileLocation().String())
	t.Setenv("CHANNEL_RECONCILE_TIMEZONE", "Mars/Base")
	loc := GetReconcileLocation()
	_, offset := time.Now().In(loc).Zone()
	require.Equal(t, 8*3600, offset)
}

func TestFetchUpstreamBodyRateLimitCooldown(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	defer func() {
		upstreamRateLimitCooldown.Lock()
		delete(upstreamRateLimitCooldown.until, upstreamHostKey(server.URL))
		upstreamRateLimitCooldown.Unlock()
	}()

	baseURL := server.URL
	channel := &model.Channel{Id: 99002, Type: constant.ChannelTypeNewAPI, Name: "limited", Key: "sk-limited", BaseURL: &baseURL, Group: "default"}

	// The first 429 pauses the whole host for the Retry-After window.
	_, err := fetchUpstreamBody(channel, server.URL+"/api/usage/token/", true)
	require.ErrorContains(t, err, "rate limited (429)")
	require.Equal(t, int32(1), calls.Load())

	// Further calls hit the cooldown instead of spending another request.
	_, err = fetchUpstreamBody(channel, server.URL+"/api/usage/token/", true)
	require.ErrorContains(t, err, "retry in")
	require.Equal(t, int32(1), calls.Load())
}

func setReconcileUnitRatesOption(t *testing.T, raw string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	previous, existed := common.OptionMap[reconcileUpstreamUnitRatesOptionKey]
	common.OptionMap[reconcileUpstreamUnitRatesOptionKey] = raw
	common.OptionMapRWMutex.Unlock()

	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		if existed {
			common.OptionMap[reconcileUpstreamUnitRatesOptionKey] = previous
		} else {
			delete(common.OptionMap, reconcileUpstreamUnitRatesOptionKey)
		}
		common.OptionMapRWMutex.Unlock()
	})
}

func TestReconcileUpstreamUnitRateReadsOption(t *testing.T) {
	setReconcileUnitRatesOption(t, "")
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(127))

	setReconcileUnitRatesOption(t, `{"127":10,"abc":5,"128":0,"129":-2,"130":2000}`)
	require.Equal(t, 10.0, ReconcileUpstreamUnitRate(127))
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(128))
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(129))
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(130))
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(999))
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(0))

	// A broken option must never break the ledger: every channel falls back to 1.
	setReconcileUnitRatesOption(t, `not-json`)
	require.Equal(t, 1.0, ReconcileUpstreamUnitRate(127))
}

func TestSaveReconcileUnitRatesRejectsInvalidInput(t *testing.T) {
	require.ErrorIs(t, SaveReconcileUnitRates([]ReconcileUnitRate{{ChannelId: 0, Rate: 10}}), ErrReconcileParameter)
	require.ErrorIs(t, SaveReconcileUnitRates([]ReconcileUnitRate{{ChannelId: 5, Rate: 0}}), ErrReconcileParameter)
	require.ErrorIs(t, SaveReconcileUnitRates([]ReconcileUnitRate{{ChannelId: 5, Rate: -1}}), ErrReconcileParameter)
	require.ErrorIs(t, SaveReconcileUnitRates([]ReconcileUnitRate{{ChannelId: 5, Rate: 10}, {ChannelId: 5, Rate: 2}}), ErrReconcileParameter)
}

func TestFetchSub2APIUsageRangeDividesByUnitRate(t *testing.T) {
	setReconcileUnitRatesOption(t, `{"99010":10}`)

	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	today := time.Now().In(loc).Format(reconcileTimeFormat)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"isValid":true,"remaining":125,"daily_usage":[{"date":%q,"actual_cost":30}]}`, today)
	}))
	defer server.Close()

	baseURL := server.URL
	channel := &model.Channel{
		Id:      99010,
		Type:    constant.ChannelTypeSub2API,
		Name:    "reconcile-sub2api-rate",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-rate",
		BaseURL: &baseURL,
	}

	usage, err := FetchSub2APIUsageRange(channel, today, today, "Asia/Shanghai")
	require.NoError(t, err)
	require.InDelta(t, 3.0, usage.TotalActualCost, 1e-9)
	require.Equal(t, map[string]float64{today: 3}, usage.Daily)
	require.NotNil(t, usage.BalanceUsd)
	require.InDelta(t, 12.5, *usage.BalanceUsd, 1e-9)
	require.Equal(t, 10.0, usage.Raw["upstream_unit_rate"])
}

func TestNewAPIUsageDeltaDividesByUnitRate(t *testing.T) {
	start := &model.ChannelReconcileSnapshot{UpstreamTotalUsedQuota: 1000, QuotaPerUnit: 100}
	end := &model.ChannelReconcileSnapshot{UpstreamTotalUsedQuota: 1500, QuotaPerUnit: 100}

	cost, ok := newAPIUsageDelta(start, end, 1)
	require.True(t, ok)
	require.InDelta(t, 5.0, cost, 1e-9)

	cost, ok = newAPIUsageDelta(start, end, 10)
	require.True(t, ok)
	require.InDelta(t, 0.5, cost, 1e-9)
}
