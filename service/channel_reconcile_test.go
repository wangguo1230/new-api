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
	require.InDelta(t, 3.5, usage.TotalActualCost, 1e-9)
	require.Equal(t, map[string]float64{"2026-12-10": 1.5, "2026-12-11": 2}, usage.Daily)
	require.NotNil(t, usage.BalanceUsd)
	require.InDelta(t, 12.5, *usage.BalanceUsd, 1e-9)
	mutex.Lock()
	require.Equal(t, "Bearer sk-first", authHeader)
	require.Equal(t, "2", daysParam)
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
	usage, err := FetchSub2APIUsageRange(channel, today, today, "Asia/Shanghai")
	require.NoError(t, err)
	require.InDelta(t, 0.25, usage.TotalActualCost, 1e-9)

	// A historical range without per-day buckets must not pick up today's cost
	// or the key's cumulative usage.
	historical, err := FetchSub2APIUsageRange(channel, "2026-01-01", "2026-01-02", "Asia/Shanghai")
	require.NoError(t, err)
	require.Zero(t, historical.TotalActualCost)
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

	require.InDelta(t, 10.0, total, 1e-9)
	require.NotNil(t, balance)
	require.InDelta(t, 7, *balance, 1e-9)
	require.Equal(t, map[string]float64{
		"2026-01-01": 2,
		"2026-03-31": 3,
		"2026-04-01": 2,
		"2026-04-30": 3,
	}, daily)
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
		{Date: "2026-12-14", ChannelId: 1, ChannelName: "渠道甲", UpstreamType: ReconcileUpstreamNewAPI, LocalCost: 3.75, UpstreamCost: &upstreamA, Profit: &profitA, Status: ReconcileStatusExact},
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

	summary := records[4]
	require.Equal(t, "合计", summary[0])
	require.Contains(t, summary[2], "上游覆盖 2 行")
	require.Equal(t, "4.6500", summary[4])
	require.Equal(t, "3.5000", summary[5])
	require.Equal(t, "0.7500", summary[6])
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
