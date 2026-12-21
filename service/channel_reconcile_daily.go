package service

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

const (
	reconcileDailyRefreshMinInterval = 60
	reconcileDailyHistoryMaxDays     = 90

	reconcileDailyNote = "Totals include only channels with known upstream cost. Profit = local cost - upstream cost."
)

type ReconcileDailyChannel struct {
	ChannelId          int      `json:"channel_id"`
	ChannelName        string   `json:"channel_name"`
	ChannelType        int      `json:"channel_type"`
	UpstreamType       string   `json:"upstream_type"`
	LocalCost          float64  `json:"local_cost"`
	UpstreamCost       *float64 `json:"upstream_cost"`
	Profit             *float64 `json:"profit"`
	UpstreamBalance    *float64 `json:"upstream_balance"`
	UpstreamUnitRate   float64  `json:"upstream_unit_rate"`
	Status             string   `json:"status"`
	Reason             string   `json:"reason"`
	ReasonCategory     string   `json:"reason_category"`
	Note               string   `json:"note"`
	ManualUpstreamCost *float64 `json:"manual_upstream_cost"`
	HandledAt          *int64   `json:"handled_at"`
	BalanceLow         bool     `json:"balance_low"`
	DuplicateKey       bool     `json:"duplicate_key"`
	DuplicateKeyGroup  []int    `json:"duplicate_key_group,omitempty"`
}

type ReconcileDailySummary struct {
	LocalCost           float64 `json:"local_cost"`
	CoveredLocalCost    float64 `json:"covered_local_cost"`
	UpstreamCost        float64 `json:"upstream_cost"`
	Profit              float64 `json:"profit"`
	CoveredChannels     int     `json:"covered_channels"`
	ChannelCount        int     `json:"channel_count"`
	LossChannels        int     `json:"loss_channels"`
	UnavailableChannels int     `json:"unavailable_channels"`
}

type ReconcileDailyView struct {
	Date        string                  `json:"date"`
	IsToday     bool                    `json:"is_today"`
	Timezone    string                  `json:"timezone"`
	FinalizedAt *int64                  `json:"finalized_at"`
	Summary     ReconcileDailySummary   `json:"summary"`
	Channels    []ReconcileDailyChannel `json:"channels"`
	Note        string                  `json:"note"`
	GeneratedAt int64                   `json:"generated_at"`
}

type ReconcileHistoryPoint struct {
	Date            string  `json:"date"`
	LocalCost       float64 `json:"local_cost"`
	UpstreamCost    float64 `json:"upstream_cost"`
	Profit          float64 `json:"profit"`
	CoveredChannels int     `json:"covered_channels"`
	ChannelCount    int     `json:"channel_count"`
	Finalized       bool    `json:"finalized"`
}

type ReconcileHistorySummary struct {
	LocalCost    float64 `json:"local_cost"`
	UpstreamCost float64 `json:"upstream_cost"`
	Profit       float64 `json:"profit"`
	Days         int     `json:"days"`
}

type ReconcileHistoryView struct {
	StartDate   string                  `json:"start_date"`
	EndDate     string                  `json:"end_date"`
	Days        int                     `json:"days"`
	Summary     ReconcileHistorySummary `json:"summary"`
	Points      []ReconcileHistoryPoint `json:"points"`
	Note        string                  `json:"note"`
	GeneratedAt int64                   `json:"generated_at"`
}

type ReconcileRangeChannel struct {
	ReconcileDailyChannel
	CoveredDays      int  `json:"covered_days"`
	TotalDays        int  `json:"total_days"`
	ExactDays        int  `json:"exact_days"`
	EstimatedDays    int  `json:"estimated_days"`
	UnavailableDays  int  `json:"unavailable_days"`
	KeyRotationCount int  `json:"key_rotation_count"`
	Adjusted         bool `json:"adjusted"`
}

// ReconcileDuplicateKeyGroup lists the channels that share one upstream key,
// whatever their status. Every member sees the whole upstream account's usage,
// so the shared cost is billed once and split by local usage share instead of
// being counted once per channel.
type ReconcileDuplicateKeyGroup struct {
	ChannelIds   []int    `json:"channel_ids"`
	ChannelNames []string `json:"channel_names"`
}

type ReconcileRangeView struct {
	StartDate          string                       `json:"start_date"`
	EndDate            string                       `json:"end_date"`
	Days               int                          `json:"days"`
	Summary            ReconcileDailySummary        `json:"summary"`
	Channels           []ReconcileRangeChannel      `json:"channels"`
	DuplicateKeyGroups []ReconcileDuplicateKeyGroup `json:"duplicate_key_groups"`
	Note               string                       `json:"note"`
	GeneratedAt        int64                        `json:"generated_at"`
}

// ReconcileCoverageView reports which days of a range already have ledger rows.
// It is a read-only probe, so the UI can warn before overwriting stored results.
type ReconcileCoverageView struct {
	StartDate      string   `json:"start_date"`
	EndDate        string   `json:"end_date"`
	TotalDays      int      `json:"total_days"`
	ExistingDates  []string `json:"existing_dates"`
	CompletedDates []string `json:"completed_dates"`
	MissingDates   []string `json:"missing_dates"`
}

var reconcileDailyRefresh = struct {
	sync.Mutex
	at map[string]int64
}{at: make(map[string]int64)}

var reconcileDailyComputeMutex sync.Mutex

// GetChannelReconcileDaily returns the ledger of one day, refreshing today's
// rows when they are older than the throttle window.
func GetChannelReconcileDaily(date string) (*ReconcileDailyView, error) {
	return buildReconcileDailyView(date, false)
}

// RefreshChannelReconcileDaily recomputes one day immediately and persists it.
func RefreshChannelReconcileDaily(date string) (*ReconcileDailyView, error) {
	return buildReconcileDailyView(date, true)
}

func RefreshTodayChannelReconcileDaily() (*ReconcileDailyView, error) {
	return RefreshChannelReconcileDaily(time.Now().In(GetReconcileLocation()).Format(reconcileTimeFormat))
}

// SettleYesterdayChannelReconcileDaily finalizes yesterday's ledger after the
// day has ended. It touches the upstream only while the day still has missing
// or unfinalized rows; the (date, channel_id) upsert keeps a settle from
// double-booking the day.
func SettleYesterdayChannelReconcileDaily() (bool, error) {
	loc := GetReconcileLocation()
	yesterday := time.Now().In(loc).AddDate(0, 0, -1).Format(reconcileTimeFormat)
	rows, err := model.GetChannelReconcileDailyRowsByDate(yesterday)
	if err != nil {
		return false, err
	}
	if len(rows) > 0 {
		settled := true
		for _, row := range rows {
			if row.FinalizedAt == nil {
				settled = false
				break
			}
		}
		if settled {
			return false, nil
		}
	}
	if _, err := RefreshChannelReconcileDaily(yesterday); err != nil {
		return false, err
	}
	return true, nil
}

func buildReconcileDailyView(date string, force bool) (*ReconcileDailyView, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)
	date, err := normalizeReconcileDailyDate(date, now, loc)
	if err != nil {
		return nil, err
	}
	today := now.Format(reconcileTimeFormat)
	isToday := date == today

	rows, err := model.GetChannelReconcileDailyRowsByDate(date)
	if err != nil {
		return nil, err
	}
	needCompute := force || len(rows) == 0
	if !needCompute && isToday && reconcileDailyRefreshDue(date) {
		needCompute = true
	}
	if needCompute {
		computed, computeErr := computeReconcileDailyRows([]string{date}, loc, now)
		if computeErr != nil {
			return nil, computeErr
		}
		if upsertErr := model.UpsertChannelReconcileDaily(computed); upsertErr != nil {
			return nil, upsertErr
		}
		rows = computed
		markReconcileDailyRefreshed(date)
	}

	return buildReconcileDailyResponse(date, isToday, loc, rows, now.Unix()), nil
}

func buildReconcileDailyResponse(date string, isToday bool, loc *time.Location, rows []*model.ChannelReconcileDaily, generatedAt int64) *ReconcileDailyView {
	applyReconcileSharedKeyDedup(rows)
	channels := make([]ReconcileDailyChannel, 0, len(rows))
	var summary ReconcileDailySummary
	var finalizedAt *int64
	lowBalanceThreshold := ReconcileLowBalanceThreshold()
	for _, row := range rows {
		channel := ReconcileDailyChannel{
			ChannelId:          row.ChannelId,
			ChannelName:        row.ChannelName,
			ChannelType:        row.ChannelType,
			UpstreamType:       row.UpstreamType,
			LocalCost:          row.LocalCost,
			UpstreamCost:       row.UpstreamCost,
			Profit:             row.Profit,
			UpstreamBalance:    row.UpstreamBalance,
			UpstreamUnitRate:   reconcileRowUnitRate(row),
			Status:             row.Status,
			Reason:             row.Reason,
			ReasonCategory:     row.ReasonCategory,
			Note:               row.Note,
			ManualUpstreamCost: row.ManualUpstreamCost,
			HandledAt:          row.HandledAt,
			BalanceLow:         row.UpstreamBalance != nil && *row.UpstreamBalance < lowBalanceThreshold,
			DuplicateKey:       row.DuplicateKey,
			DuplicateKeyGroup:  row.DuplicateKeyGroup,
		}
		channels = append(channels, channel)

		summary.ChannelCount++
		summary.LocalCost += row.LocalCost
		if row.UpstreamCost == nil {
			summary.UnavailableChannels++
			continue
		}
		summary.CoveredChannels++
		summary.CoveredLocalCost += row.LocalCost
		summary.UpstreamCost += *row.UpstreamCost
		if row.Profit != nil {
			summary.Profit += *row.Profit
			if *row.Profit < 0 {
				summary.LossChannels++
			}
		}
		if row.FinalizedAt != nil && finalizedAt == nil {
			finalizedAt = row.FinalizedAt
		}
	}
	if !isToday && len(rows) > 0 {
		finalized := generatedAt
		finalizedAt = &finalized
	}

	return &ReconcileDailyView{
		Date:        date,
		IsToday:     isToday,
		Timezone:    loc.String(),
		FinalizedAt: finalizedAt,
		Summary:     summary,
		Channels:    channels,
		Note:        reconcileDailyNote,
		GeneratedAt: generatedAt,
	}
}

// GetChannelReconcileHistory returns the daily totals between two dates.
// Missing days are backfilled on demand (at most reconcileDailyHistoryMaxDays).
func GetChannelReconcileHistory(startDate, endDate string) (*ReconcileHistoryView, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)
	today := now.Format(reconcileTimeFormat)

	endDate, err := normalizeReconcileDailyDate(endDate, now, loc)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(startDate) == "" {
		start, parseErr := time.ParseInLocation(reconcileTimeFormat, endDate, loc)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: invalid date %q", ErrReconcileParameter, endDate)
		}
		startDate = start.AddDate(0, 0, -29).Format(reconcileTimeFormat)
	}
	startDate, err = normalizeReconcileDailyDate(startDate, now, loc)
	if err != nil {
		return nil, err
	}
	if startDate > endDate {
		return nil, fmt.Errorf("%w: start_date must not be after end_date", ErrReconcileParameter)
	}
	days := inclusiveDateSpan(startDate, endDate)
	if days > reconcileDailyHistoryMaxDays {
		return nil, fmt.Errorf("%w: date range must not exceed %d days", ErrReconcileParameter, reconcileDailyHistoryMaxDays)
	}

	dates, rows, err := loadReconcileDailyRange(startDate, endDate, loc, now)
	if err != nil {
		return nil, err
	}

	byDate := make(map[string][]*model.ChannelReconcileDaily, len(dates))
	for _, row := range rows {
		byDate[row.Date] = append(byDate[row.Date], row)
	}

	points := make([]ReconcileHistoryPoint, 0, len(dates))
	var total ReconcileHistorySummary
	for _, date := range dates {
		point := ReconcileHistoryPoint{Date: date}
		for _, row := range byDate[date] {
			point.ChannelCount++
			point.LocalCost += row.LocalCost
			if row.UpstreamCost == nil || row.Profit == nil {
				continue
			}
			point.CoveredChannels++
			point.UpstreamCost += *row.UpstreamCost
			point.Profit += *row.Profit
		}
		point.Finalized = date != today
		points = append(points, point)

		total.LocalCost += point.LocalCost
		total.UpstreamCost += point.UpstreamCost
		total.Profit += point.Profit
	}
	total.Days = len(points)

	return &ReconcileHistoryView{
		StartDate:   startDate,
		EndDate:     endDate,
		Days:        days,
		Summary:     total,
		Points:      points,
		Note:        reconcileDailyNote,
		GeneratedAt: now.Unix(),
	}, nil
}

// GetChannelReconcileRange aggregates the daily ledger into per-channel totals
// for [startDate, endDate]. Profit is covered local cost minus upstream cost,
// because channels without upstream data cannot be judged.
func GetChannelReconcileRange(startDate, endDate string) (*ReconcileRangeView, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)

	startDate, endDate, err := normalizeReconcileDailyRange(startDate, endDate, now, loc)
	if err != nil {
		return nil, err
	}
	days := inclusiveDateSpan(startDate, endDate)

	_, rows, err := loadReconcileDailyRange(startDate, endDate, loc, now)
	if err != nil {
		return nil, err
	}
	lowBalanceThreshold := ReconcileLowBalanceThreshold()

	type channelAggregate struct {
		channel         ReconcileDailyChannel
		latestDate      string
		localCost       float64
		coveredLocal    float64
		upstreamCost    float64
		profit          float64
		coveredDays     int
		totalDays       int
		exactDays       int
		estimatedDays   int
		unavailableDays int
		adjusted        bool
		reason          string
		reasonDate      string
	}
	aggregates := make(map[int]*channelAggregate)
	for _, row := range rows {
		aggregate, ok := aggregates[row.ChannelId]
		if !ok {
			aggregate = &channelAggregate{
				channel: ReconcileDailyChannel{ChannelId: row.ChannelId},
			}
			aggregates[row.ChannelId] = aggregate
		}
		aggregate.totalDays++
		aggregate.localCost += row.LocalCost
		if row.Date >= aggregate.latestDate {
			aggregate.latestDate = row.Date
			aggregate.channel.ChannelName = row.ChannelName
			aggregate.channel.ChannelType = row.ChannelType
			aggregate.channel.UpstreamType = row.UpstreamType
			aggregate.channel.ReasonCategory = row.ReasonCategory
			aggregate.channel.Note = row.Note
			aggregate.channel.ManualUpstreamCost = row.ManualUpstreamCost
			aggregate.channel.HandledAt = row.HandledAt
			aggregate.channel.UpstreamUnitRate = reconcileRowUnitRate(row)
			aggregate.channel.DuplicateKey = row.DuplicateKey
			aggregate.channel.DuplicateKeyGroup = row.DuplicateKeyGroup
			if row.UpstreamBalance != nil {
				aggregate.channel.UpstreamBalance = row.UpstreamBalance
			}
		}
		if row.Reason != "" && row.Date >= aggregate.reasonDate {
			aggregate.reason = row.Reason
			aggregate.reasonDate = row.Date
		}
		switch row.Status {
		case ReconcileStatusExact:
			aggregate.exactDays++
		case ReconcileStatusEstimated:
			aggregate.estimatedDays++
		case ReconcileStatusUnavailable:
			aggregate.unavailableDays++
		}
		if row.UpstreamCost == nil {
			continue
		}
		aggregate.coveredDays++
		aggregate.coveredLocal += row.LocalCost
		if row.ManualUpstreamCost != nil {
			aggregate.upstreamCost += *row.ManualUpstreamCost
			aggregate.adjusted = true
		} else {
			aggregate.upstreamCost += *row.UpstreamCost
		}
		if row.Profit != nil {
			aggregate.profit += *row.Profit
		}
	}

	channels := make([]ReconcileRangeChannel, 0, len(aggregates))
	var summary ReconcileDailySummary
	for _, aggregate := range aggregates {
		channel := aggregate.channel
		channel.LocalCost = aggregate.localCost
		channel.Reason = aggregate.reason
		channel.BalanceLow = channel.UpstreamBalance != nil && *channel.UpstreamBalance < lowBalanceThreshold
		summary.LocalCost += aggregate.localCost
		if aggregate.coveredDays == 0 {
			channel.Status = ReconcileStatusUnavailable
			summary.UnavailableChannels++
		} else {
			upstreamCost := aggregate.upstreamCost
			profit := aggregate.profit
			channel.UpstreamCost = &upstreamCost
			channel.Profit = &profit
			channel.Status = ReconcileStatusEstimated
			if aggregate.exactDays == aggregate.coveredDays {
				channel.Status = ReconcileStatusExact
			}
			summary.CoveredChannels++
			summary.CoveredLocalCost += aggregate.coveredLocal
			summary.UpstreamCost += upstreamCost
			summary.Profit += profit
			if profit < 0 {
				summary.LossChannels++
			}
		}
		channels = append(channels, ReconcileRangeChannel{
			ReconcileDailyChannel: channel,
			CoveredDays:           aggregate.coveredDays,
			TotalDays:             aggregate.totalDays,
			ExactDays:             aggregate.exactDays,
			EstimatedDays:         aggregate.estimatedDays,
			UnavailableDays:       aggregate.unavailableDays,
			Adjusted:              aggregate.adjusted,
		})
	}
	rotationCounts := reconcileKeyRotationCounts(channels, startDate, endDate)
	for i := range channels {
		channels[i].KeyRotationCount = rotationCounts[channels[i].ChannelId]
	}
	summary.ChannelCount = len(channels)
	sort.Slice(channels, func(i, j int) bool {
		return channels[i].ChannelId < channels[j].ChannelId
	})

	return &ReconcileRangeView{
		StartDate:          startDate,
		EndDate:            endDate,
		Days:               days,
		Summary:            summary,
		Channels:           channels,
		DuplicateKeyGroups: detectDuplicateReconcileKeys(rows),
		Note:               reconcileDailyNote,
		GeneratedAt:        now.Unix(),
	}, nil
}

// detectDuplicateReconcileKeys groups every channel that bills the same
// upstream key, whatever its status. A disabled channel still reports the whole
// shared account, so leaving it out would double-book the cost. A channel
// already deleted from the console has no key left to compare, so its recorded
// fingerprints are matched instead: its stored rows still carry the whole
// shared account cost and must be split with the twin that still exists.
func detectDuplicateReconcileKeys(rows []*model.ChannelReconcileDaily) []ReconcileDuplicateKeyGroup {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return []ReconcileDuplicateKeyGroup{}
	}

	byKey := make(map[string]map[int]string)
	existing := make(map[int]bool, len(channels))
	for _, channel := range channels {
		if channel == nil {
			continue
		}
		existing[channel.Id] = true
		for _, key := range channel.GetKeys() {
			fingerprint, _ := reconcileKeyFingerprint(key)
			if fingerprint == "" {
				continue
			}
			if byKey[fingerprint] == nil {
				byKey[fingerprint] = make(map[int]string)
			}
			byKey[fingerprint][channel.Id] = channel.Name
		}
	}

	removedNames := make(map[int]string)
	for _, row := range rows {
		if row == nil || existing[row.ChannelId] {
			continue
		}
		removedNames[row.ChannelId] = row.ChannelName
	}
	if len(removedNames) > 0 {
		removedIds := make([]int, 0, len(removedNames))
		for channelId := range removedNames {
			removedIds = append(removedIds, channelId)
		}
		history, historyErr := model.GetChannelReconcileKeyHistory(removedIds)
		if historyErr == nil {
			for _, entry := range history {
				if byKey[entry.Fingerprint] == nil {
					byKey[entry.Fingerprint] = make(map[int]string)
				}
				byKey[entry.Fingerprint][entry.ChannelId] = removedNames[entry.ChannelId]
			}
		}
	}

	groups := make([]ReconcileDuplicateKeyGroup, 0)
	seen := make(map[string]bool)
	for _, sharing := range byKey {
		if len(sharing) < 2 {
			continue
		}
		ordered := make([]int, 0, len(sharing))
		for channelId := range sharing {
			ordered = append(ordered, channelId)
		}
		sort.Ints(ordered)

		group := ReconcileDuplicateKeyGroup{
			ChannelIds:   ordered,
			ChannelNames: make([]string, 0, len(ordered)),
		}
		for _, channelId := range ordered {
			group.ChannelNames = append(group.ChannelNames, sharing[channelId])
		}
		signature := fmt.Sprint(group.ChannelIds)
		if seen[signature] {
			continue
		}
		seen[signature] = true
		groups = append(groups, group)
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].ChannelIds[0] < groups[j].ChannelIds[0]
	})
	return groups
}

// applyReconcileSharedKeyDedup marks rows whose channel shares an upstream key
// with other channels and bills that shared key's cost only once per day. Each
// member sees the whole account's usage, so the group cost is taken from the
// largest reading and split across members by local usage share. The transform
// only touches in-memory rows; stored readings stay raw.
func applyReconcileSharedKeyDedup(rows []*model.ChannelReconcileDaily) {
	if len(rows) == 0 {
		return
	}
	groups := detectDuplicateReconcileKeys(rows)
	if len(groups) == 0 {
		return
	}
	byDate := make(map[string]map[int]*model.ChannelReconcileDaily)
	for _, row := range rows {
		if byDate[row.Date] == nil {
			byDate[row.Date] = make(map[int]*model.ChannelReconcileDaily)
		}
		byDate[row.Date][row.ChannelId] = row
	}
	for _, group := range groups {
		ids := group.ChannelIds
		for _, byChannel := range byDate {
			members := make([]*model.ChannelReconcileDaily, 0, len(ids))
			sharedCost := 0.0
			hasReading := false
			for _, id := range ids {
				row, ok := byChannel[id]
				if !ok {
					continue
				}
				row.DuplicateKey = true
				row.DuplicateKeyGroup = append([]int(nil), ids...)
				if row.UpstreamCost == nil {
					continue
				}
				members = append(members, row)
				if !hasReading || *row.UpstreamCost > sharedCost {
					sharedCost = *row.UpstreamCost
					hasReading = true
				}
			}
			if !hasReading {
				continue
			}
			totalLocal := 0.0
			for _, row := range members {
				if row.LocalCost > 0 {
					totalLocal += row.LocalCost
				}
			}
			allocated := 0.0
			for i, row := range members {
				var share float64
				switch {
				case totalLocal > 0:
					if i == len(members)-1 {
						share = sharedCost - allocated
					} else {
						share = sharedCost * row.LocalCost / totalLocal
					}
				case i == 0:
					share = sharedCost
				}
				allocated += share
				value := share
				row.UpstreamCost = &value
				if row.ManualUpstreamCost == nil {
					row.Profit = reconcileDailyProfit(row.LocalCost, share)
				}
			}
		}
	}
}

// reconcileSharedKeyAdjustedRow loads the day's rows and returns the row with
// shared-key cost dedupe applied.
func reconcileSharedKeyAdjustedRow(row *model.ChannelReconcileDaily) *model.ChannelReconcileDaily {
	dateRows, err := model.GetChannelReconcileDailyRowsByDate(row.Date)
	if err != nil || len(dateRows) == 0 {
		return row
	}
	applyReconcileSharedKeyDedup(dateRows)
	for _, item := range dateRows {
		if item.ChannelId == row.ChannelId {
			return item
		}
	}
	return row
}

// GetChannelReconcileCoverage reports which days of the range already have a
// stored ledger, without backfilling or touching the upstream.
func GetChannelReconcileCoverage(startDate, endDate string) (*ReconcileCoverageView, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)

	startDate, endDate, err := normalizeReconcileDailyRange(startDate, endDate, now, loc)
	if err != nil {
		return nil, err
	}
	dates := reconcileDateRangeDates(startDate, endDate, loc)
	rows, err := model.GetChannelReconcileDailyRowsByRange(startDate, endDate)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(dates))
	for _, row := range rows {
		existing[row.Date] = true
	}

	today := now.Format(reconcileTimeFormat)
	view := &ReconcileCoverageView{
		StartDate:      startDate,
		EndDate:        endDate,
		TotalDays:      len(dates),
		ExistingDates:  make([]string, 0, len(dates)),
		CompletedDates: make([]string, 0, len(dates)),
		MissingDates:   make([]string, 0, len(dates)),
	}
	for _, date := range dates {
		if !existing[date] {
			view.MissingDates = append(view.MissingDates, date)
			continue
		}
		view.ExistingDates = append(view.ExistingDates, date)
		// Today's rows are still rolling, so only past days count as completed.
		if date != today {
			view.CompletedDates = append(view.CompletedDates, date)
		}
	}
	return view, nil
}

// RefreshChannelReconcileRange recomputes every day of the range immediately
// and persists it. The (date, channel_id) upsert overwrites existing rows, so a
// repeated reconciliation never double-books a day.
func RefreshChannelReconcileRange(startDate, endDate string) (*ReconcileRangeView, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)

	startDate, endDate, err := normalizeReconcileDailyRange(startDate, endDate, now, loc)
	if err != nil {
		return nil, err
	}
	dates := reconcileDateRangeDates(startDate, endDate, loc)
	computed, err := computeReconcileDailyRows(dates, loc, now)
	if err != nil {
		return nil, err
	}
	if err := model.UpsertChannelReconcileDaily(computed); err != nil {
		return nil, err
	}
	for _, date := range dates {
		markReconcileDailyRefreshed(date)
	}
	return GetChannelReconcileRange(startDate, endDate)
}

// loadReconcileDailyRange returns every date of the range with its ledger rows.
// Missing days are backfilled and today is refreshed when its throttle window
// elapsed, so callers always aggregate fresh data.
func loadReconcileDailyRange(startDate, endDate string, loc *time.Location, now time.Time) ([]string, []*model.ChannelReconcileDaily, error) {
	today := now.Format(reconcileTimeFormat)
	dates := reconcileDateRangeDates(startDate, endDate, loc)

	existing, err := model.GetChannelReconcileDailyRowsByRange(startDate, endDate)
	if err != nil {
		return nil, nil, err
	}
	covered := make(map[string]bool, len(dates))
	for _, row := range existing {
		covered[row.Date] = true
	}
	toCompute := make([]string, 0, len(dates))
	for _, date := range dates {
		if !covered[date] {
			toCompute = append(toCompute, date)
		}
	}
	if len(toCompute) > 0 {
		computed, computeErr := computeReconcileDailyRows(toCompute, loc, now)
		if computeErr != nil {
			return nil, nil, computeErr
		}
		if upsertErr := model.UpsertChannelReconcileDaily(computed); upsertErr != nil {
			return nil, nil, upsertErr
		}
		for _, date := range toCompute {
			markReconcileDailyRefreshed(date)
		}
		existing = append(existing, computed...)
	}

	// Today stays open: extend it to the current time when the throttle window
	// has elapsed, replacing the stored rows of the day.
	if today >= startDate && today <= endDate && reconcileDailyRefreshDue(today) {
		computed, computeErr := computeReconcileDailyRows([]string{today}, loc, now)
		if computeErr != nil {
			return nil, nil, computeErr
		}
		if upsertErr := model.UpsertChannelReconcileDaily(computed); upsertErr != nil {
			return nil, nil, upsertErr
		}
		markReconcileDailyRefreshed(today)
		kept := make([]*model.ChannelReconcileDaily, 0, len(existing))
		for _, row := range existing {
			if row.Date != today {
				kept = append(kept, row)
			}
		}
		existing = append(kept, computed...)
	}
	applyReconcileSharedKeyDedup(existing)
	return dates, existing, nil
}

// normalizeReconcileDailyRange validates and normalizes the [start, end] range
// shared by the range endpoints. An empty start defaults to the end date and
// the span is capped at reconcileDailyHistoryMaxDays.
func normalizeReconcileDailyRange(startDate, endDate string, now time.Time, loc *time.Location) (string, string, error) {
	endDate, err := normalizeReconcileDailyDate(endDate, now, loc)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(startDate) == "" {
		startDate = endDate
	}
	startDate, err = normalizeReconcileDailyDate(startDate, now, loc)
	if err != nil {
		return "", "", err
	}
	if startDate > endDate {
		return "", "", fmt.Errorf("%w: start_date must not be after end_date", ErrReconcileParameter)
	}
	if inclusiveDateSpan(startDate, endDate) > reconcileDailyHistoryMaxDays {
		return "", "", fmt.Errorf("%w: date range must not exceed %d days", ErrReconcileParameter, reconcileDailyHistoryMaxDays)
	}
	return startDate, endDate, nil
}

// reconcileDateRangeDates enumerates every date of [startDate, endDate].
func reconcileDateRangeDates(startDate, endDate string, loc *time.Location) []string {
	dates := make([]string, 0, inclusiveDateSpan(startDate, endDate))
	for current, _ := time.ParseInLocation(reconcileTimeFormat, startDate, loc); current.Format(reconcileTimeFormat) <= endDate; current = current.AddDate(0, 0, 1) {
		dates = append(dates, current.Format(reconcileTimeFormat))
	}
	return dates
}

func normalizeReconcileDailyDate(date string, now time.Time, loc *time.Location) (string, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return now.In(loc).Format(reconcileTimeFormat), nil
	}
	if _, err := time.ParseInLocation(reconcileTimeFormat, date, loc); err != nil {
		return "", fmt.Errorf("%w: invalid date %q (expected YYYY-MM-DD)", ErrReconcileParameter, date)
	}
	if date > now.In(loc).Format(reconcileTimeFormat) {
		return "", fmt.Errorf("%w: date must not be in the future", ErrReconcileParameter)
	}
	return date, nil
}

// computeReconcileDailyRows builds ledger rows for the given dates. Local
// consumption comes from songsong logs; upstream cost comes from Sub2API
// actual_cost or, for New API, from cumulative usage snapshot deltas.
func computeReconcileDailyRows(dates []string, loc *time.Location, now time.Time) ([]*model.ChannelReconcileDaily, error) {
	// Serialize refreshes so a burst of page loads does not fan out duplicate
	// upstream requests.
	reconcileDailyComputeMutex.Lock()
	defer reconcileDailyComputeMutex.Unlock()

	channels, err := reconcileEnabledChannels()
	if err != nil {
		return nil, err
	}
	now = time.Now().In(loc)
	today := now.Format(reconcileTimeFormat)

	localByDate := make(map[string]map[int]int64, len(dates))
	for _, date := range dates {
		dayStart, err := time.ParseInLocation(reconcileTimeFormat, date, loc)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid date %q", ErrReconcileParameter, date)
		}
		dayEnd := time.Date(dayStart.Year(), dayStart.Month(), dayStart.Day(), 23, 59, 59, 0, loc)
		if date == today {
			dayEnd = now
		}
		quotaByChannel, err := model.SumUsedQuotaByChannelRange(dayStart.Unix(), dayEnd.Unix())
		if err != nil {
			return nil, err
		}
		localByDate[date] = quotaByChannel
	}

	rows := make([]*model.ChannelReconcileDaily, 0, len(channels)*len(dates))
	var mutex sync.Mutex
	forEachChannelConcurrently(channels, func(_ int, channel *model.Channel) {
		channelRows := buildReconcileChannelDailyRows(channel, dates, today, now, loc, localByDate)
		mutex.Lock()
		rows = append(rows, channelRows...)
		mutex.Unlock()
	})
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date < rows[j].Date
		}
		return rows[i].ChannelId < rows[j].ChannelId
	})
	preserveReconcileAdjustments(rows, dates)
	return rows, nil
}

// preserveReconcileAdjustments keeps operator input (reason category, note,
// manual upstream cost and handled mark) when a day is recomputed. Without it
// every refresh would silently reset the difference workflow.
func preserveReconcileAdjustments(computed []*model.ChannelReconcileDaily, dates []string) {
	if len(computed) == 0 || len(dates) == 0 {
		return
	}
	existing, err := model.GetChannelReconcileDailyRowsByRange(dates[0], dates[len(dates)-1])
	if err != nil || len(existing) == 0 {
		return
	}
	type rowKey struct {
		date      string
		channelId int
	}
	saved := make(map[rowKey]*model.ChannelReconcileDaily, len(existing))
	for _, row := range existing {
		saved[rowKey{date: row.Date, channelId: row.ChannelId}] = row
	}
	for _, row := range computed {
		previous, ok := saved[rowKey{date: row.Date, channelId: row.ChannelId}]
		if !ok {
			continue
		}
		// A finalized day keeps its stored upstream reading when a recompute
		// cannot obtain one (for example the date fell out of the upstream
		// window). Otherwise a transient gap would blank a known cost. A stored
		// zero is never kept: an older build could not read historical buckets
		// and wrote 0 as exact, so preserving it would freeze a fake profit.
		if row.FinalizedAt != nil && previous.UpstreamCost != nil && *previous.UpstreamCost > 0 && previous.Profit != nil && row.UpstreamCost == nil {
			row.UpstreamCost = previous.UpstreamCost
			row.Profit = previous.Profit
			row.UpstreamBalance = previous.UpstreamBalance
			row.Status = previous.Status
			row.Reason = previous.Reason
			if previous.UpstreamType != "" {
				row.UpstreamType = previous.UpstreamType
			}
		}
		row.ReasonCategory = previous.ReasonCategory
		row.Note = previous.Note
		row.ManualUpstreamCost = previous.ManualUpstreamCost
		row.HandledAt = previous.HandledAt
		applyReconcileManualCost(row)
	}
}

func applyReconcileManualCost(row *model.ChannelReconcileDaily) {
	if row.ManualUpstreamCost == nil {
		return
	}
	profit := row.LocalCost - *row.ManualUpstreamCost
	row.Profit = &profit
}

func buildReconcileChannelDailyRows(channel *model.Channel, dates []string, today string, now time.Time, loc *time.Location, localByDate map[string]map[int]int64) []*model.ChannelReconcileDaily {
	baseRow := func(date string) *model.ChannelReconcileDaily {
		var quota int64
		if byChannel, ok := localByDate[date]; ok {
			quota = byChannel[channel.Id]
		}
		row := &model.ChannelReconcileDaily{
			Date:             date,
			ChannelId:        channel.Id,
			ChannelName:      channel.Name,
			ChannelType:      channel.Type,
			UpstreamType:     ReconcileUpstreamUnknown,
			LocalCost:        float64(quota) / common.QuotaPerUnit,
			UpstreamUnitRate: ReconcileUpstreamUnitRate(channel.Id),
			Status:           ReconcileStatusUnavailable,
		}
		if date != today {
			finalized := now.Unix()
			row.FinalizedAt = &finalized
		}
		return row
	}

	rows := make([]*model.ChannelReconcileDaily, 0, len(dates))
	marksUnavailable := func(reason string) []*model.ChannelReconcileDaily {
		for _, date := range dates {
			row := baseRow(date)
			row.Reason = reason
			rows = append(rows, row)
		}
		return rows
	}

	if strings.TrimSpace(channel.Key) == "" {
		return marksUnavailable(reconcileReasonMissingKey)
	}
	upstreamType, err := DetectUpstreamType(channel)
	if err != nil {
		return marksUnavailable(reconcileReasonUnknownUpstream)
	}

	switch upstreamType {
	case ReconcileUpstreamSub2API:
		// One upstream read covers every date in the range. Sub2API returns a
		// rolling window ending today, so the fetch asks for enough days to
		// reach the earliest date; a date without a bucket is reported as
		// unavailable instead of a fake zero cost.
		startDate, endDate := dates[0], dates[len(dates)-1]
		usage, fetchErr := FetchSub2APIUsageRange(channel, startDate, endDate, loc.String())
		if fetchErr != nil {
			common.SysError(common.LogText("channel reconcile daily upstream request failed: channel_id=%d error=%s", channel.Id, fetchErr.Error()))
			return marksUnavailable(reconcileReasonRequestFailed)
		}
		for _, date := range dates {
			row := baseRow(date)
			row.UpstreamType = upstreamType
			row.UpstreamBalance = usage.BalanceUsd
			cost, ok := usage.Daily[date]
			if !ok {
				if date < usage.WindowStart || date > usage.WindowEnd {
					row.Reason = reconcileReasonSub2APIOutOfWindow
				} else {
					row.Reason = reconcileReasonSub2APINoDailyData
				}
				rows = append(rows, row)
				continue
			}
			row.UpstreamCost = &cost
			row.Profit = reconcileDailyProfit(row.LocalCost, cost)
			row.Status = ReconcileStatusExact
			rows = append(rows, row)
		}
		return rows
	case ReconcileUpstreamNewAPI:
		for _, date := range dates {
			row := baseRow(date)
			row.UpstreamType = upstreamType
			period := reconcileDailyPeriod(date, today, now, loc)
			cost, balance, status, reason := resolveNewAPIUpstreamCost(channel, period, now)
			if date == today && status == ReconcileStatusUnavailable &&
				(reason == reconcileReasonRequestFailed || reason == reconcileReasonNoStartSnapshot) {
				// A transient upstream failure or a missing midnight snapshot
				// must not blank the ledger: estimate from stored snapshots.
				cost, balance, status, reason = resolveNewAPIDayFallbackCost(channel, period)
			}
			row.UpstreamCost = cost
			row.UpstreamBalance = balance
			row.Status = status
			row.Reason = reason
			if cost != nil {
				row.Profit = reconcileDailyProfit(row.LocalCost, *cost)
			}
			rows = append(rows, row)
		}
		return rows
	default:
		return marksUnavailable(reconcileReasonUnknownUpstream)
	}
}

func reconcileDailyPeriod(date, today string, now time.Time, loc *time.Location) ReconcilePeriod {
	dayStart, _ := time.ParseInLocation(reconcileTimeFormat, date, loc)
	dayEnd := time.Date(dayStart.Year(), dayStart.Month(), dayStart.Day(), 23, 59, 59, 0, loc)
	if date == today {
		dayEnd = now
	}
	return ReconcilePeriod{
		Type:     ReconcilePeriodCustom,
		Start:    dayStart.Unix(),
		End:      dayEnd.Unix(),
		Timezone: loc.String(),
	}
}

func reconcileDailyProfit(localCost, upstreamCost float64) *float64 {
	profit := localCost - upstreamCost
	return &profit
}

// resolveNewAPIDayFallbackCost estimates today's upstream cost from stored
// snapshots when the live query failed or the day has no midnight snapshot.
// The estimate starts at the newest reset point, so a replaced upstream key
// does not mix the old and new counters, and is marked partial-day when the
// day lacks a midnight baseline.
func resolveNewAPIDayFallbackCost(channel *model.Channel, period ReconcilePeriod) (*float64, *float64, string, string) {
	baseline, err := model.GetReconcileSnapshotAtOrBefore(channel.Id, period.Start)
	if err != nil {
		common.SysError(common.LogText("failed to read reconcile snapshot: channel_id=%d error=%v", channel.Id, err))
		return nil, nil, ReconcileStatusUnavailable, reconcileReasonRequestFailed
	}
	partialDay := false
	if baseline == nil {
		baseline, err = model.GetEarliestReconcileSnapshotAfter(channel.Id, period.Start)
		if err != nil || baseline == nil {
			return nil, nil, ReconcileStatusUnavailable, reconcileReasonNoStartSnapshot
		}
		partialDay = true
	}
	latest, err := model.GetLatestReconcileSnapshot(channel.Id)
	if err != nil {
		common.SysError(common.LogText("failed to read latest reconcile snapshot: channel_id=%d error=%v", channel.Id, err))
		latest = nil
	}
	if latest == nil || latest.CapturedAt <= baseline.CapturedAt {
		return nil, baseline.BalanceUsd, ReconcileStatusUnavailable, reconcileReasonRequestFailed
	}
	cost, reset, ok := newAPIUsageDeltaWithResets(channel.Id, baseline, latest)
	if !ok {
		return nil, latest.BalanceUsd, ReconcileStatusUnavailable, reconcileReasonUsageDecreased
	}
	reason := reconcileReasonEstimated
	if partialDay {
		reason = reconcileReasonPartialDay
	}
	if reset {
		reason = reconcileReasonUsageDecreased
	}
	return &cost, latest.BalanceUsd, ReconcileStatusEstimated, reason
}

func reconcileDailyRefreshDue(date string) bool {
	reconcileDailyRefresh.Lock()
	defer reconcileDailyRefresh.Unlock()
	last, ok := reconcileDailyRefresh.at[date]
	if !ok {
		// Claim the refresh up front so parallel page queries (range history,
		// range summary) do not duplicate upstream reads within the window.
		reconcileDailyRefresh.at[date] = common.GetTimestamp()
		return true
	}
	if common.GetTimestamp()-last < reconcileDailyRefreshMinInterval {
		return false
	}
	reconcileDailyRefresh.at[date] = common.GetTimestamp()
	return true
}

func markReconcileDailyRefreshed(date string) {
	reconcileDailyRefresh.Lock()
	defer reconcileDailyRefresh.Unlock()
	reconcileDailyRefresh.at[date] = common.GetTimestamp()
}

// ReconcileSnapshotTaskType is the system task type that captures upstream
// usage snapshots and settles the previous day.
const ReconcileSnapshotTaskType = "channel_reconcile_snapshot"

const (
	channelReconcileSnapshotIntervalDefaultMinutes = 30
	// channelReconcileSnapshotIntervalMaxMinutes guards against a bad unit or
	// accidental huge value that would otherwise postpone snapshots indefinitely
	// (or overflow the duration multiply). Empty, non-numeric and out-of-range
	// settings fall back to the default.
	channelReconcileSnapshotIntervalMaxMinutes = 24 * 60
)

// ChannelReconcileSnapshotInterval is the base snapshot cadence. New API's
// critical endpoints allow only 20 requests per 20 minutes per IP and every
// snapshot spends one of them per channel, so the default trades some
// freshness for rate-limit headroom.
func ChannelReconcileSnapshotInterval() time.Duration {
	minutes := common.GetEnvOrDefault("CHANNEL_RECONCILE_SNAPSHOT_INTERVAL_MINUTES", channelReconcileSnapshotIntervalDefaultMinutes)
	if minutes < 1 || minutes > channelReconcileSnapshotIntervalMaxMinutes {
		minutes = channelReconcileSnapshotIntervalDefaultMinutes
	}
	return time.Duration(minutes) * time.Minute
}

const (
	// reconcileBoundaryInterval tightens captures around midnight so each day
	// still gets a snapshot within reconcileDayBoundaryTolerance of both ends.
	reconcileBoundaryInterval      = 5 * time.Minute
	reconcileBoundaryWindowStart   = 23*60 + 45
	reconcileBoundaryWindowEndHour = 10
)

func channelReconcileIntervalAt(now time.Time, base time.Duration) time.Duration {
	minuteOfDay := now.Hour()*60 + now.Minute()
	if minuteOfDay >= reconcileBoundaryWindowStart || minuteOfDay < reconcileBoundaryWindowEndHour {
		if reconcileBoundaryInterval < base {
			return reconcileBoundaryInterval
		}
	}
	return base
}

// ChannelReconcileCurrentInterval is the cadence the scheduler should use right
// now: the base interval during the day and a fast interval around midnight so
// an exact day boundary is still guaranteed.
func ChannelReconcileCurrentInterval() time.Duration {
	return channelReconcileIntervalAt(time.Now().In(GetReconcileLocation()), ChannelReconcileSnapshotInterval())
}

// reconcileSnapshotFreshWindowSeconds returns how old the newest snapshot may
// be before today's recompute reads the upstream live. It follows the capture
// cadence so page loads and manual reconciles reuse a scheduled snapshot
// instead of adding requests to an upstream that is near its rate limit.
func reconcileSnapshotFreshWindowSeconds() int64 {
	seconds := int64(ChannelReconcileSnapshotInterval().Seconds())
	if seconds < reconcileRealtimeWindowSeconds {
		seconds = reconcileRealtimeWindowSeconds
	}
	return seconds
}

// ReconcileLowBalanceThreshold is the upstream balance below which a channel is
// flagged in the range view.
func ReconcileLowBalanceThreshold() float64 {
	raw := strings.TrimSpace(common.GetEnvOrDefaultString("CHANNEL_RECONCILE_LOW_BALANCE_USD", "100"))
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 100
	}
	return value
}

// ---- Difference workflow ----

var reconcileDifferenceCategories = map[string]bool{
	"shared_key":     true,
	"key_rotated":    true,
	"price_diff":     true,
	"unit_rate":      true,
	"upstream_error": true,
	"other":          true,
}

type ReconcileDifferenceRow struct {
	Date               string   `json:"date"`
	ChannelId          int      `json:"channel_id"`
	ChannelName        string   `json:"channel_name"`
	UpstreamType       string   `json:"upstream_type"`
	LocalCost          float64  `json:"local_cost"`
	UpstreamCost       *float64 `json:"upstream_cost"`
	Profit             *float64 `json:"profit"`
	Status             string   `json:"status"`
	Reason             string   `json:"reason"`
	ReasonCategory     string   `json:"reason_category"`
	Note               string   `json:"note"`
	ManualUpstreamCost *float64 `json:"manual_upstream_cost"`
	HandledAt          *int64   `json:"handled_at"`
	UpstreamUnitRate   float64  `json:"upstream_unit_rate"`
	DuplicateKey       bool     `json:"duplicate_key"`
	DuplicateKeyGroup  []int    `json:"duplicate_key_group,omitempty"`
}

type ReconcileDifferenceView struct {
	StartDate   string                   `json:"start_date"`
	EndDate     string                   `json:"end_date"`
	Threshold   float64                  `json:"threshold"`
	Rows        []ReconcileDifferenceRow `json:"rows"`
	Pending     int                      `json:"pending"`
	GeneratedAt int64                    `json:"generated_at"`
}

type ReconcileDifferenceUpdate struct {
	Date               string   `json:"date" binding:"required"`
	ChannelId          int      `json:"channel_id" binding:"required"`
	ReasonCategory     string   `json:"reason_category"`
	Note               string   `json:"note"`
	ManualUpstreamCost *float64 `json:"manual_upstream_cost"`
	ClearManualCost    bool     `json:"clear_manual_cost"`
	Handled            *bool    `json:"handled"`
}

func reconcileDifferenceRow(row *model.ChannelReconcileDaily) ReconcileDifferenceRow {
	return ReconcileDifferenceRow{
		Date:               row.Date,
		ChannelId:          row.ChannelId,
		ChannelName:        row.ChannelName,
		UpstreamType:       row.UpstreamType,
		LocalCost:          row.LocalCost,
		UpstreamCost:       row.UpstreamCost,
		Profit:             row.Profit,
		Status:             row.Status,
		Reason:             row.Reason,
		ReasonCategory:     row.ReasonCategory,
		Note:               row.Note,
		ManualUpstreamCost: row.ManualUpstreamCost,
		HandledAt:          row.HandledAt,
		UpstreamUnitRate:   reconcileRowUnitRate(row),
		DuplicateKey:       row.DuplicateKey,
		DuplicateKeyGroup:  row.DuplicateKeyGroup,
	}
}

// reconcileRowUnitRate normalizes a stored rate: rows written before the field
// existed read as 1.
func reconcileRowUnitRate(row *model.ChannelReconcileDaily) float64 {
	if row.UpstreamUnitRate <= 0 {
		return 1
	}
	return row.UpstreamUnitRate
}

func reconcileDifferenceMagnitude(row ReconcileDifferenceRow) float64 {
	if row.Profit == nil {
		return math.MaxFloat64
	}
	return math.Abs(*row.Profit)
}

// GetReconcileDifferences lists stored ledger rows whose profit exceeds the
// threshold. Rows without upstream data always appear: they need a decision
// rather than a number.
func GetReconcileDifferences(startDate, endDate string, threshold float64) (*ReconcileDifferenceView, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)
	startDate, endDate, err := normalizeReconcileDailyRange(startDate, endDate, now, loc)
	if err != nil {
		return nil, err
	}
	if threshold < 0 {
		threshold = 0
	}
	rows, err := model.GetChannelReconcileDailyRowsByRange(startDate, endDate)
	if err != nil {
		return nil, err
	}
	applyReconcileSharedKeyDedup(rows)
	items := make([]ReconcileDifferenceRow, 0, len(rows))
	pending := 0
	for _, row := range rows {
		item := reconcileDifferenceRow(row)
		if item.Profit != nil && reconcileDifferenceMagnitude(item) < threshold {
			continue
		}
		items = append(items, item)
		if item.HandledAt == nil {
			pending++
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		left := reconcileDifferenceMagnitude(items[i])
		right := reconcileDifferenceMagnitude(items[j])
		if left != right {
			return left > right
		}
		if items[i].Date != items[j].Date {
			return items[i].Date > items[j].Date
		}
		return items[i].ChannelId < items[j].ChannelId
	})
	return &ReconcileDifferenceView{
		StartDate:   startDate,
		EndDate:     endDate,
		Threshold:   threshold,
		Rows:        items,
		Pending:     pending,
		GeneratedAt: now.Unix(),
	}, nil
}

// UpdateReconcileDifference stores the operator decision for one ledger row.
// A manual upstream cost overrides the reading for profit, while the reading
// itself is kept for reference.
func UpdateReconcileDifference(req ReconcileDifferenceUpdate) (*ReconcileDifferenceRow, error) {
	loc := GetReconcileLocation()
	if _, err := time.ParseInLocation(reconcileTimeFormat, req.Date, loc); err != nil {
		return nil, fmt.Errorf("%w: invalid date %q", ErrReconcileParameter, req.Date)
	}
	category := strings.TrimSpace(req.ReasonCategory)
	if category != "" && !reconcileDifferenceCategories[category] {
		return nil, fmt.Errorf("%w: unsupported reason category %q", ErrReconcileParameter, category)
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > 2000 {
		return nil, fmt.Errorf("%w: note is too long", ErrReconcileParameter)
	}
	if req.ManualUpstreamCost != nil && *req.ManualUpstreamCost < 0 {
		return nil, fmt.Errorf("%w: manual upstream cost must not be negative", ErrReconcileParameter)
	}
	row, err := model.GetChannelReconcileDailyRow(req.Date, req.ChannelId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: no ledger row for %s channel %d", ErrReconcileParameter, req.Date, req.ChannelId)
		}
		return nil, err
	}

	fields := map[string]any{
		"reason_category": category,
		"note":            note,
	}
	var manual *float64
	if !req.ClearManualCost && req.ManualUpstreamCost != nil {
		value := *req.ManualUpstreamCost
		manual = &value
	}
	fields["manual_upstream_cost"] = manual
	measured := reconcileSharedKeyAdjustedRow(row)
	profit := measured.Profit
	if manual != nil {
		value := row.LocalCost - *manual
		profit = &value
	} else if measured.UpstreamCost != nil {
		// Clearing a manual override must restore the measured profit instead of
		// keeping the previously adjusted value.
		value := row.LocalCost - *measured.UpstreamCost
		profit = &value
	} else {
		profit = nil
	}
	fields["profit"] = profit
	var handledAt *int64
	if req.Handled != nil {
		if *req.Handled {
			now := common.GetTimestamp()
			handledAt = &now
		}
		fields["handled_at"] = handledAt
	}
	if err := model.UpdateChannelReconcileAdjustment(req.Date, req.ChannelId, fields); err != nil {
		return nil, err
	}

	row.ReasonCategory = category
	row.Note = note
	row.ManualUpstreamCost = manual
	row.Profit = profit
	row.UpstreamCost = measured.UpstreamCost
	row.DuplicateKey = measured.DuplicateKey
	row.DuplicateKeyGroup = measured.DuplicateKeyGroup
	if req.Handled != nil {
		row.HandledAt = handledAt
	}
	item := reconcileDifferenceRow(row)
	return &item, nil
}

// ExportReconcileCSV renders the stored ledger as CSV. A UTF-8 BOM keeps Excel
// from mangling non-ASCII channel names.
func ExportReconcileCSV(startDate, endDate string) (string, error) {
	loc := GetReconcileLocation()
	now := time.Now().In(loc)
	startDate, endDate, err := normalizeReconcileDailyRange(startDate, endDate, now, loc)
	if err != nil {
		return "", err
	}
	rows, err := model.GetChannelReconcileDailyRowsByRange(startDate, endDate)
	if err != nil {
		return "", err
	}
	applyReconcileSharedKeyDedup(rows)
	return renderReconcileCSV(rows)
}

var reconcileCSVHeaders = []string{
	"日期", "渠道ID", "渠道名称", "上游类型", "本地消费", "上游消费", "利润",
	"状态", "原因", "原因分类", "备注", "手工上游成本", "处理时间", "重复Key",
}

var reconcileCSVStatusLabels = map[string]string{
	ReconcileStatusExact:       "精确",
	ReconcileStatusEstimated:   "估算",
	ReconcileStatusUnavailable: "不可用",
}

var reconcileCSVUpstreamLabels = map[string]string{
	ReconcileUpstreamNewAPI:  "New API",
	ReconcileUpstreamSub2API: "Sub2API",
	ReconcileUpstreamUnknown: "未知",
}

var reconcileCSVReasonLabels = map[string]string{
	reconcileReasonNoStartSnapshot:    "缺少期初快照",
	reconcileReasonNoEndSnapshot:      "缺少期末快照",
	reconcileReasonUsageDecreased:     "上游累计用量下降，可能更换了 Key",
	reconcileReasonEstimated:          "根据累计用量快照估算，精度取决于快照间隔",
	reconcileReasonPartialDay:         "从当天首个快照开始估算，之前的用量缺失",
	reconcileReasonRequestFailed:      "上游请求失败",
	reconcileReasonUnknownUpstream:    "无法识别上游类型",
	reconcileReasonMissingKey:         "缺少 API Key",
	reconcileReasonSub2APINoDailyData: "Sub2API 未返回该日期的每日用量",
	reconcileReasonSub2APIOutOfWindow: "超出 Sub2API 每日用量可查询的 90 天范围",
}

var reconcileCSVCategoryLabels = map[string]string{
	"shared_key":     "共用 Key",
	"key_rotated":    "更换 Key",
	"price_diff":     "价格差异",
	"upstream_error": "上游异常",
	"other":          "其他",
}

func renderReconcileCSV(rows []*model.ChannelReconcileDaily) (string, error) {
	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF")
	writer := csv.NewWriter(&buffer)
	if err := writer.Write(reconcileCSVHeaders); err != nil {
		return "", err
	}
	for _, row := range rows {
		record := []string{
			row.Date,
			strconv.Itoa(row.ChannelId),
			row.ChannelName,
			reconcileCSVLabel(reconcileCSVUpstreamLabels, row.UpstreamType, "未知"),
			formatReconcileCSVNumber(&row.LocalCost),
			formatReconcileCSVNumber(row.UpstreamCost),
			formatReconcileCSVNumber(row.Profit),
			reconcileCSVLabel(reconcileCSVStatusLabels, row.Status, "未知"),
			reconcileCSVLabel(reconcileCSVReasonLabels, row.Reason, "其他原因"),
			reconcileCSVLabel(reconcileCSVCategoryLabels, row.ReasonCategory, "其他"),
			row.Note,
			formatReconcileCSVNumber(row.ManualUpstreamCost),
			formatReconcileCSVTime(row.HandledAt),
			reconcileCSVDuplicateKeyLabel(row),
		}
		if err := writer.Write(record); err != nil {
			return "", err
		}
	}
	if err := writer.Write(reconcileCSVSummary(rows)); err != nil {
		return "", err
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

func reconcileCSVLabel(labels map[string]string, value, fallback string) string {
	if value == "" {
		return ""
	}
	if label, ok := labels[value]; ok {
		return label
	}
	return fallback
}

// reconcileCSVSummary appends the totals row. Upstream cost and profit only
// cover channels with a known upstream reading, matching the page summary.
func reconcileCSVSummary(rows []*model.ChannelReconcileDaily) []string {
	var localCost, upstreamCost, profit float64
	covered := 0
	channels := make(map[int]struct{}, len(rows))
	for _, row := range rows {
		channels[row.ChannelId] = struct{}{}
		localCost += row.LocalCost
		if row.UpstreamCost == nil {
			continue
		}
		covered++
		upstreamCost += *row.UpstreamCost
		if row.Profit != nil {
			profit += *row.Profit
		}
	}
	return []string{
		"合计",
		"",
		fmt.Sprintf("汇总（%d 个渠道，%d 行，上游覆盖 %d 行）", len(channels), len(rows), covered),
		"",
		formatReconcileCSVNumber(&localCost),
		formatReconcileCSVNumber(&upstreamCost),
		formatReconcileCSVNumber(&profit),
		"", "", "", "", "", "", "",
	}
}

// reconcileCSVDuplicateKeyLabel marks rows whose channel shares an upstream key
// so the exported file shows why the shared cost was only counted once.
func reconcileCSVDuplicateKeyLabel(row *model.ChannelReconcileDaily) string {
	if !row.DuplicateKey {
		return ""
	}
	others := make([]string, 0, len(row.DuplicateKeyGroup))
	for _, id := range row.DuplicateKeyGroup {
		if id != row.ChannelId {
			others = append(others, fmt.Sprintf("#%d", id))
		}
	}
	if len(others) == 0 {
		return "是"
	}
	return "是（与 " + strings.Join(others, "、") + " 共用）"
}

func formatReconcileCSVNumber(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', 4, 64)
}

func formatReconcileCSVTime(value *int64) string {
	if value == nil || *value <= 0 {
		return ""
	}
	return time.Unix(*value, 0).In(GetReconcileLocation()).Format("2006-01-02 15:04:05")
}

// ---- Scheduled task status ----

type ReconcileTaskStatusView struct {
	IntervalMinutes int    `json:"interval_minutes"`
	LastRunAt       *int64 `json:"last_run_at"`
	LastFinishedAt  *int64 `json:"last_finished_at"`
	LastStatus      string `json:"last_status"`
	LastError       string `json:"last_error"`
	NextRunAt       *int64 `json:"next_run_at"`
	RecentFailures  int    `json:"recent_failures"`
	Running         bool   `json:"running"`
}

func GetReconcileTaskStatus() (*ReconcileTaskStatusView, error) {
	interval := ChannelReconcileCurrentInterval()
	view := &ReconcileTaskStatusView{IntervalMinutes: int(interval / time.Minute)}
	tasks, _, err := model.ListSystemTasks(model.SystemTaskFilter{Type: ReconcileSnapshotTaskType}, 0, 10)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return view, nil
	}
	latest := tasks[0]
	view.LastRunAt = &latest.CreatedAt
	view.LastFinishedAt = &latest.UpdatedAt
	view.LastStatus = string(latest.Status)
	view.LastError = latest.Error
	view.Running = latest.Status == model.SystemTaskStatusPending || latest.Status == model.SystemTaskStatusRunning
	if !view.Running {
		next := latest.UpdatedAt + int64(interval.Seconds())
		view.NextRunAt = &next
	}
	for _, task := range tasks {
		if task.Status == model.SystemTaskStatusFailed {
			view.RecentFailures++
		}
	}
	return view, nil
}

// ---- Dimension breakdown ----

type ReconcileBreakdownRow struct {
	Key          string  `json:"key"`
	Label        string  `json:"label"`
	LocalCost    float64 `json:"local_cost"`
	UpstreamCost float64 `json:"upstream_cost"`
	Profit       float64 `json:"profit"`
	Share        float64 `json:"share"`
}

type ReconcileBreakdownView struct {
	StartDate           string                  `json:"start_date"`
	EndDate             string                  `json:"end_date"`
	Dimension           string                  `json:"dimension"`
	ChannelId           int                     `json:"channel_id"`
	Rows                []ReconcileBreakdownRow `json:"rows"`
	UnallocatedUpstream float64                 `json:"unallocated_upstream"`
	Note                string                  `json:"note"`
	GeneratedAt         int64                   `json:"generated_at"`
}

// GetReconcileBreakdown splits local usage by model, user or group and
// allocates each channel's upstream cost in proportion to that usage. Upstream
// APIs only expose one cumulative counter, so the split is an allocation, not a
// measurement.
func GetReconcileBreakdown(startDate, endDate, dimension string, channelId int) (*ReconcileBreakdownView, error) {
	switch dimension {
	case "model", "user", "group":
	default:
		return nil, fmt.Errorf("%w: unsupported dimension %q", ErrReconcileParameter, dimension)
	}
	loc := GetReconcileLocation()
	now := time.Now().In(loc)
	startDate, endDate, err := normalizeReconcileDailyRange(startDate, endDate, now, loc)
	if err != nil {
		return nil, err
	}
	period, err := ResolveReconcilePeriod(ReconcilePeriodCustom,
		mustDateStart(startDate, loc), mustDateEnd(endDate, now, loc), now, loc)
	if err != nil {
		return nil, err
	}

	_, ledgerRows, err := loadReconcileDailyRange(startDate, endDate, loc, now)
	if err != nil {
		return nil, err
	}
	channelUpstream := make(map[int]float64)
	for _, row := range ledgerRows {
		if channelId > 0 && row.ChannelId != channelId {
			continue
		}
		if row.ManualUpstreamCost != nil {
			channelUpstream[row.ChannelId] += *row.ManualUpstreamCost
			continue
		}
		if row.UpstreamCost != nil {
			channelUpstream[row.ChannelId] += *row.UpstreamCost
		}
	}

	buckets, err := model.SumUsedQuotaByDimension(period.Start, period.End, dimension, channelId)
	if err != nil {
		return nil, err
	}
	localByKey := make(map[string]float64)
	upstreamByKey := make(map[string]float64)
	channelLocal := make(map[int]float64)
	for _, bucket := range buckets {
		channelLocal[bucket.ChannelId] += float64(bucket.Quota) / common.QuotaPerUnit
	}
	for _, bucket := range buckets {
		usd := float64(bucket.Quota) / common.QuotaPerUnit
		localByKey[bucket.Key] += usd
		total := channelLocal[bucket.ChannelId]
		if total <= 0 {
			continue
		}
		upstreamByKey[bucket.Key] += channelUpstream[bucket.ChannelId] * (usd / total)
	}

	labels := make(map[string]string, len(localByKey))
	if dimension == "user" {
		ids := make([]int, 0, len(localByKey))
		for key := range localByKey {
			if id, err := strconv.Atoi(key); err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
		names, err := model.GetUsernamesByIds(ids)
		if err != nil {
			return nil, err
		}
		for id, name := range names {
			labels[strconv.Itoa(id)] = name
		}
	}

	totalLocal := 0.0
	for _, value := range localByKey {
		totalLocal += value
	}
	rows := make([]ReconcileBreakdownRow, 0, len(localByKey))
	for key, local := range localByKey {
		label := strings.TrimSpace(labels[key])
		if label == "" {
			label = key
			if dimension == "user" {
				label = "#" + key
			}
		}
		upstream := upstreamByKey[key]
		share := 0.0
		if totalLocal > 0 {
			share = local / totalLocal
		}
		rows = append(rows, ReconcileBreakdownRow{
			Key:          key,
			Label:        label,
			LocalCost:    local,
			UpstreamCost: upstream,
			Profit:       local - upstream,
			Share:        share,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].LocalCost > rows[j].LocalCost
	})

	allocated := 0.0
	for _, value := range upstreamByKey {
		allocated += value
	}
	totalUpstream := 0.0
	for _, value := range channelUpstream {
		totalUpstream += value
	}
	return &ReconcileBreakdownView{
		StartDate:           startDate,
		EndDate:             endDate,
		Dimension:           dimension,
		ChannelId:           channelId,
		Rows:                rows,
		UnallocatedUpstream: math.Max(0, totalUpstream-allocated),
		Note:                "Upstream cost is allocated by local usage share because upstream only reports one cumulative counter.",
		GeneratedAt:         now.Unix(),
	}, nil
}

func mustDateStart(date string, loc *time.Location) int64 {
	parsed, err := time.ParseInLocation(reconcileTimeFormat, date, loc)
	if err != nil {
		return 0
	}
	return parsed.Unix()
}

func mustDateEnd(date string, now time.Time, loc *time.Location) int64 {
	parsed, err := time.ParseInLocation(reconcileTimeFormat, date, loc)
	if err != nil {
		return 0
	}
	if parsed.Year() == now.Year() && parsed.YearDay() == now.YearDay() {
		return now.Unix()
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 23, 59, 59, 0, loc).Unix()
}

// ---- Key history ----

type ReconcileKeyHistoryEntry struct {
	Fingerprint string `json:"fingerprint"`
	KeyMasked   string `json:"key_masked"`
	FirstSeenAt int64  `json:"first_seen_at"`
	LastSeenAt  int64  `json:"last_seen_at"`
	Current     bool   `json:"current"`
}

func GetReconcileKeyHistory(channelId int) ([]ReconcileKeyHistoryEntry, error) {
	rows, err := model.GetChannelReconcileKeyHistory([]int{channelId})
	if err != nil {
		return nil, err
	}
	entries := make([]ReconcileKeyHistoryEntry, 0, len(rows))
	for index, row := range rows {
		entries = append(entries, ReconcileKeyHistoryEntry{
			Fingerprint: row.Fingerprint,
			KeyMasked:   row.KeyMasked,
			FirstSeenAt: row.FirstSeenAt,
			LastSeenAt:  row.LastSeenAt,
			Current:     index == len(rows)-1,
		})
	}
	return entries, nil
}

// reconcileKeyRotationCounts counts key changes seen inside the range. The
// channel's first fingerprint is its original key, not a rotation.
func reconcileKeyRotationCounts(channels []ReconcileRangeChannel, startDate, endDate string) map[int]int {
	counts := make(map[int]int)
	if len(channels) == 0 {
		return counts
	}
	ids := make([]int, len(channels))
	for index := range channels {
		ids[index] = channels[index].ChannelId
	}
	history, err := model.GetChannelReconcileKeyHistory(ids)
	if err != nil || len(history) == 0 {
		return counts
	}
	loc := GetReconcileLocation()
	start, err := time.ParseInLocation(reconcileTimeFormat, startDate, loc)
	if err != nil {
		return counts
	}
	end, err := time.ParseInLocation(reconcileTimeFormat, endDate, loc)
	if err != nil {
		return counts
	}
	endTimestamp := time.Date(end.Year(), end.Month(), end.Day(), 23, 59, 59, 0, loc).Unix()
	earliest := make(map[int]int64)
	for _, row := range history {
		if current, ok := earliest[row.ChannelId]; !ok || row.FirstSeenAt < current {
			earliest[row.ChannelId] = row.FirstSeenAt
		}
	}
	for _, row := range history {
		if row.FirstSeenAt <= earliest[row.ChannelId] {
			continue
		}
		if row.FirstSeenAt >= start.Unix() && row.FirstSeenAt <= endTimestamp {
			counts[row.ChannelId]++
		}
	}
	return counts
}
