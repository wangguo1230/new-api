package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

const (
	ReconcilePeriodToday  = "today"
	ReconcilePeriodWeek   = "week"
	ReconcilePeriodMonth  = "month"
	ReconcilePeriodYear   = "year"
	ReconcilePeriodCustom = "custom"

	ReconcileUpstreamNewAPI  = "new-api"
	ReconcileUpstreamSub2API = "sub2api"
	ReconcileUpstreamUnknown = "unknown"

	ReconcileStatusExact       = "exact"
	ReconcileStatusEstimated   = "estimated"
	ReconcileStatusUnavailable = "unavailable"

	reconcileSnapshotRetentionDefault = 400
	reconcileRealtimeWindowSeconds    = 300 // period end must be this recent to count as live
	reconcileSnapshotMinInterval      = 60
	reconcileConcurrencyLimit         = 5

	reconcileTimeFormat = "2006-01-02"

	// reconcileDayBoundaryTolerance is how far a snapshot may sit from a day
	// boundary and still anchor that day. The counter delta between two readings
	// is exact; a snapshot this close to midnight only moves a few minutes of
	// usage into the neighbouring day.
	reconcileDayBoundaryTolerance = 10 * time.Minute
)

const (
	reconcileReasonNoStartSnapshot = "No snapshot at the start of the period"
	reconcileReasonNoEndSnapshot   = "No snapshot at the end of the period"
	reconcileReasonUsageDecreased  = "Upstream cumulative usage decreased; the key may have been replaced"
	reconcileReasonEstimated       = "Estimated from cumulative usage snapshots; accuracy depends on the snapshot interval"
	reconcileReasonPartialDay      = "Estimated from the first snapshot of the day; usage before it is missing"
	reconcileReasonRequestFailed   = "Upstream request failed"
	reconcileReasonUnknownUpstream = "Upstream type could not be detected"
	reconcileReasonMissingKey      = "Missing API key"

	reconcileNoteNewAPI  = "Upstream cost for New API is the cumulative usage counter delta between snapshots. A day whose boundary snapshot is within 10 minutes of midnight is exact; otherwise it is estimated"
	reconcileNoteSub2API = "Upstream cost for Sub2API is exact, based on actual_cost from the upstream usage API"
)

// ErrReconcileParameter marks request parameter problems so that the controller
// can answer with HTTP 400 instead of 500.
var ErrReconcileParameter = errors.New("invalid reconciliation parameter")

type ReconcilePeriod struct {
	Type     string `json:"type"`
	Start    int64  `json:"start"`
	End      int64  `json:"end"`
	Timezone string `json:"timezone"`
}

type ReconcileChannelRow struct {
	ChannelId       int      `json:"channel_id"`
	ChannelName     string   `json:"channel_name"`
	ChannelType     int      `json:"channel_type"`
	UpstreamType    string   `json:"upstream_type"`
	LocalCost       float64  `json:"local_cost"`
	UpstreamCost    *float64 `json:"upstream_cost"`
	Diff            *float64 `json:"diff"`
	UpstreamBalance *float64 `json:"upstream_balance"`
	Status          string   `json:"status"`
	Reason          string   `json:"reason"`
	Anomaly         bool     `json:"anomaly"`
}

type ReconcileSummary struct {
	LocalCost       float64 `json:"local_cost"`
	UpstreamCost    float64 `json:"upstream_cost"`
	Diff            float64 `json:"diff"`
	AnomalyChannels int     `json:"anomaly_channels"`
	ChannelCount    int     `json:"channel_count"`
}

type ReconcileOverview struct {
	Period      ReconcilePeriod       `json:"period"`
	Summary     ReconcileSummary      `json:"summary"`
	Channels    []ReconcileChannelRow `json:"channels"`
	GeneratedAt int64                 `json:"generated_at"`
}

type ReconcileDailyPoint struct {
	Date         string   `json:"date"`
	LocalCost    float64  `json:"local_cost"`
	UpstreamCost *float64 `json:"upstream_cost"`
	Diff         *float64 `json:"diff"`
}

type ReconcileSnapshotInfo struct {
	Available        bool   `json:"available"`
	OldestCapturedAt *int64 `json:"oldest_captured_at"`
	NewestCapturedAt *int64 `json:"newest_captured_at"`
}

type ReconcileDetail struct {
	Channel  ReconcileChannelRow   `json:"channel"`
	Period   ReconcilePeriod       `json:"period"`
	Daily    []ReconcileDailyPoint `json:"daily"`
	Snapshot ReconcileSnapshotInfo `json:"snapshot"`
	Note     string                `json:"note"`
}

type ReconcileCaptureError struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Error       string `json:"error"`
}

type ReconcileCaptureResult struct {
	Queried   int                     `json:"queried"`
	Succeeded int                     `json:"succeeded"`
	Failed    int                     `json:"failed"`
	Errors    []ReconcileCaptureError `json:"errors"`
}

func GetReconcileLocation() *time.Location {
	name := strings.TrimSpace(common.GetEnvOrDefaultString("CHANNEL_RECONCILE_TIMEZONE", "Asia/Shanghai"))
	location, err := time.LoadLocation(name)
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return location
}

func ResolveReconcilePeriod(periodType string, startTs, endTs int64, now time.Time, loc *time.Location) (ReconcilePeriod, error) {
	if loc == nil {
		loc = GetReconcileLocation()
	}
	now = now.In(loc)
	var start, end time.Time
	switch periodType {
	case ReconcilePeriodToday:
		start = reconcileDayStart(now, loc)
		end = now
	case ReconcilePeriodWeek:
		weekdayOffset := (int(now.Weekday()) + 6) % 7
		start = reconcileDayStart(now, loc).AddDate(0, 0, -weekdayOffset)
		end = now
	case ReconcilePeriodMonth:
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		end = now
	case ReconcilePeriodYear:
		start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)
		end = now
	case ReconcilePeriodCustom:
		if startTs <= 0 || endTs <= 0 {
			return ReconcilePeriod{}, fmt.Errorf("%w: start and end are required for a custom period", ErrReconcileParameter)
		}
		if startTs > endTs {
			return ReconcilePeriod{}, fmt.Errorf("%w: start must not be after end", ErrReconcileParameter)
		}
		if endTs > now.Unix()+5 {
			return ReconcilePeriod{}, fmt.Errorf("%w: end must not be in the future", ErrReconcileParameter)
		}
		startTime := time.Unix(startTs, 0).In(loc)
		start = reconcileDayStart(startTime, loc)
		endTime := time.Unix(endTs, 0).In(loc)
		if reconcileSameDate(endTime, now) {
			end = now
		} else {
			end = time.Date(endTime.Year(), endTime.Month(), endTime.Day(), 23, 59, 59, 0, loc)
		}
		if start.After(end) {
			return ReconcilePeriod{}, fmt.Errorf("%w: start must not be after end", ErrReconcileParameter)
		}
	default:
		return ReconcilePeriod{}, fmt.Errorf("%w: unsupported period type %q", ErrReconcileParameter, periodType)
	}
	return ReconcilePeriod{
		Type:     periodType,
		Start:    start.Unix(),
		End:      end.Unix(),
		Timezone: loc.String(),
	}, nil
}

func GetReconcileOverview(periodType string, startTs, endTs int64) (*ReconcileOverview, error) {
	loc := GetReconcileLocation()
	now := time.Now()
	period, err := ResolveReconcilePeriod(periodType, startTs, endTs, now, loc)
	if err != nil {
		return nil, err
	}
	channels, err := reconcileEnabledChannels()
	if err != nil {
		return nil, err
	}
	quotaByChannel, err := model.SumUsedQuotaByChannelRange(period.Start, period.End)
	if err != nil {
		return nil, err
	}
	rows := make([]ReconcileChannelRow, len(channels))
	forEachChannelConcurrently(channels, func(index int, channel *model.Channel) {
		localCost := float64(quotaByChannel[channel.Id]) / common.QuotaPerUnit
		rows[index] = buildReconcileChannelRow(channel, period, now, loc, localCost)
	})
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].ChannelId < rows[j].ChannelId
	})
	return &ReconcileOverview{
		Period:      period,
		Summary:     summarizeReconcileRows(rows),
		Channels:    rows,
		GeneratedAt: common.GetTimestamp(),
	}, nil
}

func GetReconcileDetail(channelId int, periodType string, startTs, endTs int64) (*ReconcileDetail, error) {
	loc := GetReconcileLocation()
	now := time.Now()
	period, err := ResolveReconcilePeriod(periodType, startTs, endTs, now, loc)
	if err != nil {
		return nil, err
	}
	channel, err := model.GetChannelById(channelId, true)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: channel %d not found", ErrReconcileParameter, channelId)
		}
		return nil, err
	}

	localDaily, err := buildReconcileLocalDaily(channelId, period, loc)
	if err != nil {
		return nil, err
	}
	dates := reconcileDates(period, loc)
	row := ReconcileChannelRow{
		ChannelId:    channel.Id,
		ChannelName:  channel.Name,
		ChannelType:  channel.Type,
		UpstreamType: ReconcileUpstreamUnknown,
		LocalCost:    sumReconcileDaily(localDaily),
		Status:       ReconcileStatusUnavailable,
	}
	var upstreamDaily map[string]float64
	if strings.TrimSpace(channel.Key) == "" {
		row.Reason = reconcileReasonMissingKey
	} else if upstreamType, detectErr := DetectUpstreamType(channel); detectErr == nil {
		row.UpstreamType = upstreamType
		switch upstreamType {
		case ReconcileUpstreamNewAPI:
			cost, balance, status, reason := resolveNewAPIUpstreamCost(channel, period, now)
			row.UpstreamCost = cost
			row.UpstreamBalance = balance
			row.Status = status
			row.Reason = reason
			upstreamDaily = buildNewAPIReconcileDaily(channel, dates, now, loc)
		case ReconcileUpstreamSub2API:
			total, balance, daily, sub2apiErr := fetchSub2APIUpstreamUsage(channel, period, loc)
			if sub2apiErr != nil {
				row.Reason = reconcileReasonRequestFailed
				break
			}
			row.UpstreamCost = &total
			row.UpstreamBalance = balance
			row.Status = ReconcileStatusExact
			upstreamDaily = daily
		default:
			row.Reason = reconcileReasonUnknownUpstream
		}
	} else {
		row.Reason = reconcileReasonUnknownUpstream
	}
	finalizeReconcileRow(&row)

	info := ReconcileSnapshotInfo{}
	oldest, newest, ok, err := model.GetReconcileSnapshotBounds(channelId)
	if err != nil {
		return nil, err
	}
	if ok {
		info.Available = true
		info.OldestCapturedAt = &oldest
		info.NewestCapturedAt = &newest
	}

	return &ReconcileDetail{
		Channel:  row,
		Period:   period,
		Daily:    buildReconcileDailyPoints(dates, localDaily, upstreamDaily),
		Snapshot: info,
		Note:     reconcileNote(row.UpstreamType),
	}, nil
}

// CaptureChannelReconcileSnapshots records one upstream usage snapshot per
// enabled channel. Failures are isolated per channel and logged.
func CaptureChannelReconcileSnapshots(ctx context.Context) (*ReconcileCaptureResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	channels, err := reconcileEnabledChannels()
	if err != nil {
		return nil, err
	}
	loc := GetReconcileLocation()
	today := time.Now().In(loc).Format(reconcileTimeFormat)
	result := &ReconcileCaptureResult{Queried: len(channels), Errors: make([]ReconcileCaptureError, 0)}
	var mutex sync.Mutex
	forEachChannelConcurrently(channels, func(index int, channel *model.Channel) {
		err := captureChannelReconcileSnapshot(channel, today, loc)
		mutex.Lock()
		defer mutex.Unlock()
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ReconcileCaptureError{
				ChannelId:   channel.Id,
				ChannelName: channel.Name,
				Error:       err.Error(),
			})
			common.SysError(common.LogText("channel reconcile snapshot failed: channel_id=%d base_url=%s error=%s", channel.Id, channel.GetBaseURL(), err.Error()))
			return
		}
		result.Succeeded++
	})
	return result, nil
}

func CleanupChannelReconcileSnapshots(retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = reconcileSnapshotRetentionDefault
	}
	cutoff := common.GetTimestamp() - int64(retentionDays)*24*60*60
	return model.DeleteChannelReconcileSnapshotsBefore(cutoff)
}

// FetchSub2APIDailyChunked fetches upstream cost in windows of at most maxDays
// (default 90) and merges the daily usage by date. Both window ends are
// inclusive. The total is the sum of each window's in-range daily cost, so
// long ranges never re-add the key's cumulative usage.
func FetchSub2APIDailyChunked(channel *model.Channel, startDate, endDate, timezone string, maxDays int) (float64, *float64, map[string]float64, error) {
	start, err := time.Parse(reconcileTimeFormat, startDate)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("invalid start_date %q: %v", startDate, err)
	}
	end, err := time.Parse(reconcileTimeFormat, endDate)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("invalid end_date %q: %v", endDate, err)
	}
	if start.After(end) {
		return 0, nil, nil, errors.New("start_date must not be after end_date")
	}
	if maxDays <= 0 {
		maxDays = sub2APIMaxDailyWindow
	}
	var total float64
	var balance *float64
	merged := make(map[string]float64)
	for windowStart := start; !windowStart.After(end); {
		windowEnd := windowStart.AddDate(0, 0, maxDays-1)
		if windowEnd.After(end) {
			windowEnd = end
		}
		usage, err := FetchSub2APIUsageRange(channel, windowStart.Format(reconcileTimeFormat), windowEnd.Format(reconcileTimeFormat), timezone)
		if err != nil {
			return 0, nil, nil, err
		}
		total += usage.TotalActualCost
		balance = usage.BalanceUsd
		for date, cost := range usage.Daily {
			merged[date] = cost
		}
		windowStart = windowEnd.AddDate(0, 0, 1)
	}
	return total, balance, merged, nil
}

func reconcileEnabledChannels() ([]*model.Channel, error) {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return nil, err
	}
	result := make([]*model.Channel, 0, len(channels))
	for _, channel := range channels {
		if channel == nil || channel.Status != common.ChannelStatusEnabled {
			continue
		}
		result = append(result, channel)
	}
	return result, nil
}

func forEachChannelConcurrently(channels []*model.Channel, fn func(index int, channel *model.Channel)) {
	semaphore := make(chan struct{}, reconcileConcurrencyLimit)
	var waitGroup sync.WaitGroup
	for index, channel := range channels {
		waitGroup.Add(1)
		go func(index int, channel *model.Channel) {
			defer waitGroup.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			fn(index, channel)
		}(index, channel)
	}
	waitGroup.Wait()
}

func buildReconcileChannelRow(channel *model.Channel, period ReconcilePeriod, now time.Time, loc *time.Location, localCost float64) ReconcileChannelRow {
	row := ReconcileChannelRow{
		ChannelId:    channel.Id,
		ChannelName:  channel.Name,
		ChannelType:  channel.Type,
		UpstreamType: ReconcileUpstreamUnknown,
		LocalCost:    localCost,
		Status:       ReconcileStatusUnavailable,
	}
	if strings.TrimSpace(channel.Key) == "" {
		row.Reason = reconcileReasonMissingKey
		return row
	}
	upstreamType, err := DetectUpstreamType(channel)
	if err != nil {
		row.Reason = reconcileReasonUnknownUpstream
		return row
	}
	row.UpstreamType = upstreamType
	switch upstreamType {
	case ReconcileUpstreamNewAPI:
		cost, balance, status, reason := resolveNewAPIUpstreamCost(channel, period, now)
		row.UpstreamCost = cost
		row.UpstreamBalance = balance
		row.Status = status
		row.Reason = reason
	case ReconcileUpstreamSub2API:
		cost, balance, err := resolveSub2APIUpstreamCost(channel, period, loc)
		if err != nil {
			row.Reason = reconcileReasonRequestFailed
			break
		}
		row.UpstreamCost = cost
		row.UpstreamBalance = balance
		row.Status = ReconcileStatusExact
	default:
		row.Reason = reconcileReasonUnknownUpstream
	}
	finalizeReconcileRow(&row)
	return row
}

func resolveNewAPIUpstreamCost(channel *model.Channel, period ReconcilePeriod, now time.Time) (*float64, *float64, string, string) {
	startSnapshot, err := model.GetReconcileSnapshotAtOrBefore(channel.Id, period.Start)
	if err != nil {
		common.SysError(common.LogText("failed to read reconcile snapshot: channel_id=%d error=%v", channel.Id, err))
		return nil, nil, ReconcileStatusUnavailable, reconcileReasonRequestFailed
	}
	if startSnapshot == nil {
		// The period's cost cannot be estimated without a starting snapshot, but
		// the current upstream balance is still useful, so fall back to the
		// newest snapshot and then to a live read.
		var balance *float64
		latest, latestErr := model.GetLatestReconcileSnapshot(channel.Id)
		if latestErr != nil {
			common.SysError(common.LogText("failed to read latest reconcile snapshot: channel_id=%d error=%v", channel.Id, latestErr))
		} else if latest != nil {
			balance = latest.BalanceUsd
		}
		if balance == nil {
			if usage, fetchErr := FetchNewAPIUsage(channel); fetchErr == nil {
				balance = usage.BalanceUsd
			}
		}
		return nil, balance, ReconcileStatusUnavailable, reconcileReasonNoStartSnapshot
	}

	var endSnapshot *model.ChannelReconcileSnapshot
	balance := startSnapshot.BalanceUsd
	if period.End >= now.Unix()-reconcileRealtimeWindowSeconds {
		// Prefer a snapshot captured after the period start that is still fresh,
		// so opening the ledger does not fire another burst at a rate-limited
		// upstream. Fall back to a live read only when the snapshot is stale.
		latest, latestErr := model.GetLatestReconcileSnapshot(channel.Id)
		if latestErr != nil {
			common.SysError(common.LogText("failed to read latest reconcile snapshot: channel_id=%d error=%v", channel.Id, latestErr))
			latest = nil
		}
		if latest != nil && latest.CapturedAt > startSnapshot.CapturedAt && now.Unix()-latest.CapturedAt <= reconcileSnapshotFreshWindowSeconds() {
			endSnapshot = latest
		} else {
			usage, err := FetchNewAPIUsage(channel)
			if err != nil {
				return nil, nil, ReconcileStatusUnavailable, reconcileReasonRequestFailed
			}
			endSnapshot = &model.ChannelReconcileSnapshot{
				ChannelId:              channel.Id,
				UpstreamType:           ReconcileUpstreamNewAPI,
				CapturedAt:             common.GetTimestamp(),
				UpstreamTotalUsedQuota: usage.TotalUsedQuota,
				QuotaPerUnit:           usage.QuotaPerUnit,
				BalanceUsd:             usage.BalanceUsd,
			}
			saveNewAPIReconcileSnapshotIfDue(channel, usage)
		}
		balance = endSnapshot.BalanceUsd
	} else {
		endSnapshot, err = model.GetReconcileSnapshotAtOrBefore(channel.Id, period.End)
		if err != nil {
			common.SysError(common.LogText("failed to read reconcile snapshot: channel_id=%d error=%v", channel.Id, err))
			return nil, nil, ReconcileStatusUnavailable, reconcileReasonRequestFailed
		}
		if endSnapshot == nil {
			return nil, nil, ReconcileStatusUnavailable, reconcileReasonNoEndSnapshot
		}
		balance = endSnapshot.BalanceUsd
	}

	cost, reset, ok := newAPIUsageDeltaWithResets(channel.Id, startSnapshot, endSnapshot)
	if !ok {
		return nil, balance, ReconcileStatusUnavailable, reconcileReasonUsageDecreased
	}
	if reset {
		return &cost, balance, ReconcileStatusEstimated, reconcileReasonUsageDecreased
	}
	status, reason := newAPIReconcileStatus(period, startSnapshot.CapturedAt, endSnapshot.CapturedAt)
	return &cost, balance, status, reason
}

// newAPIReconcileStatus marks a New API period exact when both counter readings
// sit within the day-boundary tolerance. A reading further away still yields a
// real delta, but up to one snapshot interval of usage may belong to the
// neighbouring day, so the period is reported as estimated.
func newAPIReconcileStatus(period ReconcilePeriod, startCapturedAt, endCapturedAt int64) (string, string) {
	tolerance := int64(reconcileDayBoundaryTolerance.Seconds())
	startGap := period.Start - startCapturedAt
	endGap := period.End - endCapturedAt
	if startGap >= 0 && endGap >= 0 && startGap <= tolerance && endGap <= tolerance {
		return ReconcileStatusExact, ""
	}
	return ReconcileStatusEstimated, reconcileReasonEstimated
}

func resolveSub2APIUpstreamCost(channel *model.Channel, period ReconcilePeriod, loc *time.Location) (*float64, *float64, error) {
	total, balance, _, err := fetchSub2APIUpstreamUsage(channel, period, loc)
	if err != nil {
		return nil, nil, err
	}
	return &total, balance, nil
}

func fetchSub2APIUpstreamUsage(channel *model.Channel, period ReconcilePeriod, loc *time.Location) (float64, *float64, map[string]float64, error) {
	startDate, endDate := reconcileDateRange(period, loc)
	if inclusiveDateSpan(startDate, endDate) > sub2APIMaxDailyWindow {
		total, balance, daily, err := FetchSub2APIDailyChunked(channel, startDate, endDate, loc.String(), sub2APIMaxDailyWindow)
		if err != nil {
			return 0, nil, nil, err
		}
		return total, balance, daily, nil
	}
	result, err := FetchSub2APIUsageRange(channel, startDate, endDate, loc.String())
	if err != nil {
		return 0, nil, nil, err
	}
	return result.TotalActualCost, result.BalanceUsd, result.Daily, nil
}

func captureChannelReconcileSnapshot(channel *model.Channel, today string, loc *time.Location) error {
	if strings.TrimSpace(channel.Key) == "" {
		return errors.New("channel is missing key")
	}
	capturedAt := common.GetTimestamp()
	recordChannelKeyFingerprint(channel, capturedAt)
	upstreamType, err := DetectUpstreamType(channel)
	if err != nil {
		return err
	}
	switch upstreamType {
	case ReconcileUpstreamNewAPI:
		usage, err := FetchNewAPIUsage(channel)
		if err != nil {
			return err
		}
		return createNewAPIReconcileSnapshot(channel.Id, usage, capturedAt)
	case ReconcileUpstreamSub2API:
		usage, err := FetchSub2APIUsageRange(channel, today, today, loc.String())
		if err != nil {
			return err
		}
		return createSub2APIReconcileSnapshot(channel.Id, usage, capturedAt)
	default:
		return fmt.Errorf("unsupported upstream type %q", upstreamType)
	}
}

// reconcileKeyFingerprint identifies an upstream key without storing it. The
// masked form is safe to show in the console.
func reconcileKeyFingerprint(key string) (string, string) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "", ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	fingerprint := hex.EncodeToString(sum[:8])
	masked := trimmed
	if len(masked) > 12 {
		masked = masked[:6] + "..." + masked[len(masked)-4:]
	}
	return fingerprint, masked
}

func recordChannelKeyFingerprint(channel *model.Channel, at int64) {
	if channel == nil {
		return
	}
	fingerprint, masked := reconcileKeyFingerprint(channel.Key)
	if fingerprint == "" {
		return
	}
	if err := model.RecordChannelReconcileKey(channel.Id, fingerprint, masked, at); err != nil {
		common.SysError(common.LogText("failed to record reconcile key fingerprint: channel_id=%d error=%v", channel.Id, err))
	}
}

func createNewAPIReconcileSnapshot(channelId int, usage *UpstreamQuotaUsage, capturedAt int64) error {
	return model.CreateChannelReconcileSnapshot(&model.ChannelReconcileSnapshot{
		ChannelId:              channelId,
		UpstreamType:           ReconcileUpstreamNewAPI,
		CapturedAt:             capturedAt,
		BalanceUsd:             usage.BalanceUsd,
		UpstreamTotalUsedQuota: usage.TotalUsedQuota,
		QuotaPerUnit:           usage.QuotaPerUnit,
		RawData:                reconcileRawData(usage.Raw),
	})
}

func createSub2APIReconcileSnapshot(channelId int, usage *Sub2APIUsageRange, capturedAt int64) error {
	return model.CreateChannelReconcileSnapshot(&model.ChannelReconcileSnapshot{
		ChannelId:    channelId,
		UpstreamType: ReconcileUpstreamSub2API,
		CapturedAt:   capturedAt,
		BalanceUsd:   usage.BalanceUsd,
		RawData:      reconcileRawData(usage.Raw),
	})
}

func saveNewAPIReconcileSnapshotIfDue(channel *model.Channel, usage *UpstreamQuotaUsage) {
	capturedAt := common.GetTimestamp()
	latest, err := model.GetLatestReconcileSnapshot(channel.Id)
	if err != nil {
		common.SysError(common.LogText("failed to read latest reconcile snapshot: channel_id=%d error=%v", channel.Id, err))
		return
	}
	if latest != nil && capturedAt-latest.CapturedAt < reconcileSnapshotMinInterval {
		return
	}
	if err := createNewAPIReconcileSnapshot(channel.Id, usage, capturedAt); err != nil {
		common.SysError(common.LogText("failed to save reconcile snapshot: channel_id=%d error=%v", channel.Id, err))
	}
}

func reconcileRawData(raw map[string]any) string {
	if len(raw) == 0 {
		return ""
	}
	data, err := common.Marshal(raw)
	if err != nil {
		return ""
	}
	return string(data)
}

func newAPIUsageDelta(startSnapshot, endSnapshot *model.ChannelReconcileSnapshot) (float64, bool) {
	if startSnapshot == nil || endSnapshot == nil {
		return 0, false
	}
	if endSnapshot.UpstreamTotalUsedQuota < startSnapshot.UpstreamTotalUsedQuota {
		return 0, false
	}
	unit := endSnapshot.QuotaPerUnit
	if unit <= 0 {
		unit = startSnapshot.QuotaPerUnit
	}
	if unit <= 0 {
		unit = common.QuotaPerUnit
	}
	return (endSnapshot.UpstreamTotalUsedQuota - startSnapshot.UpstreamTotalUsedQuota) / unit, true
}

// newAPIUsageDeltaWithResets measures usage between two snapshots and restarts
// the baseline at the newest reset point in between. Replacing an upstream key
// resets its cumulative counter, which would otherwise make the delta invalid.
func newAPIUsageDeltaWithResets(channelId int, startSnapshot, endSnapshot *model.ChannelReconcileSnapshot) (cost float64, reset bool, ok bool) {
	if startSnapshot == nil || endSnapshot == nil {
		return 0, false, false
	}
	baseline := startSnapshot
	if endSnapshot.CapturedAt > startSnapshot.CapturedAt {
		snapshots, err := model.GetReconcileSnapshotsBetween(channelId, startSnapshot.CapturedAt+1, endSnapshot.CapturedAt)
		if err == nil {
			previous := startSnapshot
			for _, snapshot := range snapshots {
				if snapshot.UpstreamTotalUsedQuota < previous.UpstreamTotalUsedQuota {
					baseline = snapshot
				}
				previous = snapshot
			}
		}
	}
	cost, ok = newAPIUsageDelta(baseline, endSnapshot)
	if !ok {
		return 0, false, false
	}
	return cost, baseline != startSnapshot, true
}

func buildNewAPIReconcileDaily(channel *model.Channel, dates []string, now time.Time, loc *time.Location) map[string]float64 {
	result := make(map[string]float64)
	today := now.In(loc).Format(reconcileTimeFormat)
	for _, date := range dates {
		dayStart, err := time.ParseInLocation(reconcileTimeFormat, date, loc)
		if err != nil {
			continue
		}
		dayEnd := time.Date(dayStart.Year(), dayStart.Month(), dayStart.Day(), 23, 59, 59, 0, loc)
		if date == today {
			dayEnd = time.Now().In(loc)
		}
		startSnapshot, err := model.GetReconcileSnapshotAtOrBefore(channel.Id, dayStart.Unix())
		if err != nil || startSnapshot == nil {
			continue
		}
		endSnapshot, err := model.GetReconcileSnapshotAtOrBefore(channel.Id, dayEnd.Unix())
		if err != nil || endSnapshot == nil {
			continue
		}
		if cost, ok := newAPIUsageDelta(startSnapshot, endSnapshot); ok {
			result[date] = cost
		}
	}
	return result
}

func buildReconcileLocalDaily(channelId int, period ReconcilePeriod, loc *time.Location) (map[string]float64, error) {
	hourlyQuota, err := model.SumUsedQuotaByChannelHourly(channelId, period.Start, period.End)
	if err != nil {
		return nil, err
	}
	result := make(map[string]float64)
	for bucket, quota := range hourlyQuota {
		date := time.Unix(bucket*3600, 0).In(loc).Format(reconcileTimeFormat)
		result[date] += float64(quota) / common.QuotaPerUnit
	}
	return result, nil
}

func buildReconcileDailyPoints(dates []string, localDaily, upstreamDaily map[string]float64) []ReconcileDailyPoint {
	points := make([]ReconcileDailyPoint, 0, len(dates))
	for _, date := range dates {
		point := ReconcileDailyPoint{
			Date:      date,
			LocalCost: localDaily[date],
		}
		if upstreamDaily != nil {
			if cost, ok := upstreamDaily[date]; ok {
				upstreamCost := cost
				point.UpstreamCost = &upstreamCost
				diff := point.LocalCost - upstreamCost
				point.Diff = &diff
			}
		}
		points = append(points, point)
	}
	return points
}

func summarizeReconcileRows(rows []ReconcileChannelRow) ReconcileSummary {
	summary := ReconcileSummary{ChannelCount: len(rows)}
	var localWithUpstream float64
	for _, row := range rows {
		summary.LocalCost += row.LocalCost
		if row.UpstreamCost == nil {
			continue
		}
		summary.UpstreamCost += *row.UpstreamCost
		localWithUpstream += row.LocalCost
		if row.Anomaly {
			summary.AnomalyChannels++
		}
	}
	summary.Diff = localWithUpstream - summary.UpstreamCost
	return summary
}

func finalizeReconcileRow(row *ReconcileChannelRow) {
	if row.UpstreamCost == nil {
		return
	}
	diff := row.LocalCost - *row.UpstreamCost
	row.Diff = &diff
	row.Anomaly = math.Abs(diff) >= 1 && math.Abs(diff) > math.Abs(row.LocalCost)*0.05
}

func reconcileDateRange(period ReconcilePeriod, loc *time.Location) (string, string) {
	start := time.Unix(period.Start, 0).In(loc)
	end := time.Unix(period.End, 0).In(loc)
	return start.Format(reconcileTimeFormat), end.Format(reconcileTimeFormat)
}

func inclusiveDateSpan(startDate, endDate string) int {
	start, err := time.Parse(reconcileTimeFormat, startDate)
	if err != nil {
		return 1
	}
	end, err := time.Parse(reconcileTimeFormat, endDate)
	if err != nil {
		return 1
	}
	days := int(end.Sub(start).Hours()/24) + 1
	if days < 1 {
		return 1
	}
	return days
}

func reconcileDates(period ReconcilePeriod, loc *time.Location) []string {
	start := time.Unix(period.Start, 0).In(loc)
	end := time.Unix(period.End, 0).In(loc)
	dayStart := reconcileDayStart(start, loc)
	lastDay := reconcileDayStart(end, loc)
	dates := make([]string, 0, int(lastDay.Sub(dayStart).Hours()/24)+1)
	for current := dayStart; !current.After(lastDay); current = current.AddDate(0, 0, 1) {
		dates = append(dates, current.Format(reconcileTimeFormat))
	}
	return dates
}

func reconcileDayStart(t time.Time, loc *time.Location) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func reconcileSameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

func sumReconcileDaily(daily map[string]float64) float64 {
	var total float64
	for _, cost := range daily {
		total += cost
	}
	return total
}

func reconcileNote(upstreamType string) string {
	switch upstreamType {
	case ReconcileUpstreamNewAPI:
		return reconcileNoteNewAPI
	case ReconcileUpstreamSub2API:
		return reconcileNoteSub2API
	}
	return ""
}
