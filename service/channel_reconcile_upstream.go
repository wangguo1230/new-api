package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

const (
	upstreamRequestTimeout  = 15 * time.Second
	upstreamDetectionTTL    = 5 * time.Minute
	sub2APIMaxDailyWindow   = 90
	upstreamSub2APIUsageKey = "/v1/usage"

	// upstreamRateLimitCooldownMax caps how long one 429 can pause a host.
	upstreamRateLimitCooldownMax = 30 * time.Minute
)

// upstreamRateLimitCooldown remembers per-host 429 windows. New API allows only
// 20 critical requests per 20 minutes per IP, so after one 429 every channel on
// the same host stops requesting until the window resets.
var upstreamRateLimitCooldown = struct {
	sync.Mutex
	until map[string]int64
}{until: make(map[string]int64)}

func upstreamHostKey(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return rawURL
	}
	return parsed.Scheme + "://" + parsed.Host
}

func upstreamRateLimitRemaining(rawURL string) time.Duration {
	key := upstreamHostKey(rawURL)
	upstreamRateLimitCooldown.Lock()
	defer upstreamRateLimitCooldown.Unlock()
	until, ok := upstreamRateLimitCooldown.until[key]
	if !ok {
		return 0
	}
	remaining := until - common.GetTimestamp()
	if remaining <= 0 {
		delete(upstreamRateLimitCooldown.until, key)
		return 0
	}
	return time.Duration(remaining) * time.Second
}

func markUpstreamRateLimited(rawURL string, retryAfter time.Duration) time.Duration {
	if retryAfter <= 0 {
		retryAfter = time.Minute
	}
	if retryAfter > upstreamRateLimitCooldownMax {
		retryAfter = upstreamRateLimitCooldownMax
	}
	key := upstreamHostKey(rawURL)
	upstreamRateLimitCooldown.Lock()
	upstreamRateLimitCooldown.until[key] = common.GetTimestamp() + int64(retryAfter.Seconds())
	upstreamRateLimitCooldown.Unlock()
	return retryAfter
}

type UpstreamQuotaUsage struct {
	Type           string
	BalanceUsd     *float64
	TotalUsedQuota float64
	QuotaPerUnit   float64
	Raw            map[string]any
}

type Sub2APIUsageRange struct {
	TotalActualCost float64
	Daily           map[string]float64
	BalanceUsd      *float64
	Raw             map[string]any
	// WindowStart and WindowEnd bound the dates the upstream daily_usage
	// response can cover. Sub2API returns a rolling window of the most recent
	// `days` days ending today and ignores start_date/end_date for daily_usage.
	WindowStart string
	WindowEnd   string
}

type upstreamTypeCacheEntry struct {
	upstreamType string
	errMessage   string
	expiresAt    time.Time
}

var upstreamTypeCache sync.Map

func loadUpstreamTypeCache(channelId int) (upstreamTypeCacheEntry, bool) {
	value, ok := upstreamTypeCache.Load(channelId)
	if !ok {
		return upstreamTypeCacheEntry{}, false
	}
	entry, ok := value.(upstreamTypeCacheEntry)
	if !ok || time.Now().After(entry.expiresAt) {
		upstreamTypeCache.Delete(channelId)
		return upstreamTypeCacheEntry{}, false
	}
	return entry, true
}

func storeUpstreamTypeCache(channelId int, upstreamType string, errMessage string) {
	upstreamTypeCache.Store(channelId, upstreamTypeCacheEntry{
		upstreamType: upstreamType,
		errMessage:   errMessage,
		expiresAt:    time.Now().Add(upstreamDetectionTTL),
	})
}

// DetectUpstreamType decides whether a channel points at a New API or a
// Sub2API upstream. Channels with a known type skip probing; other channels
// are probed once and cached for 5 minutes.
func DetectUpstreamType(channel *model.Channel) (string, error) {
	if channel == nil {
		return "", errors.New("channel is nil")
	}
	switch channel.Type {
	case constant.ChannelTypeSub2API:
		return ReconcileUpstreamSub2API, nil
	case constant.ChannelTypeNewAPI:
		return ReconcileUpstreamNewAPI, nil
	}
	if entry, ok := loadUpstreamTypeCache(channel.Id); ok {
		if entry.errMessage != "" {
			return "", errors.New(entry.errMessage)
		}
		return entry.upstreamType, nil
	}
	upstreamType, err := probeUpstreamType(channel)
	if err != nil {
		storeUpstreamTypeCache(channel.Id, "", err.Error())
		return "", err
	}
	storeUpstreamTypeCache(channel.Id, upstreamType, "")
	return upstreamType, nil
}

func probeUpstreamType(channel *model.Channel) (string, error) {
	baseURL, err := upstreamBaseURL(channel)
	if err != nil {
		return "", err
	}

	statusErr := errors.New("api/status probe failed")
	if body, err := fetchUpstreamBody(channel, baseURL+"/api/status", false); err == nil {
		var status struct {
			Data struct {
				QuotaPerUnit float64 `json:"quota_per_unit"`
			} `json:"data"`
		}
		if err := common.UnmarshalJsonStr(string(body), &status); err == nil && status.Data.QuotaPerUnit > 0 {
			return ReconcileUpstreamNewAPI, nil
		}
		statusErr = errors.New("api/status did not advertise quota_per_unit")
	} else {
		statusErr = fmt.Errorf("api/status probe failed: %v", err)
	}

	usageBody, usageErr := fetchUpstreamBody(channel, baseURL+upstreamSub2APIUsageKey, true)
	if usageErr == nil {
		var payload map[string]any
		if err := common.UnmarshalJsonStr(string(usageBody), &payload); err == nil {
			for _, key := range []string{"isValid", "remaining", "usage"} {
				if _, ok := payload[key]; ok {
					return ReconcileUpstreamSub2API, nil
				}
			}
			usageErr = errors.New("v1/usage response has no Sub2API fields")
		} else {
			usageErr = fmt.Errorf("v1/usage response is not valid JSON: %v", err)
		}
	} else {
		usageErr = fmt.Errorf("v1/usage probe failed: %v", usageErr)
	}
	return "", fmt.Errorf("failed to detect upstream type: %v; %v", statusErr, usageErr)
}

// FetchNewAPIUsage reads quota config plus token usage from a New API upstream.
func FetchNewAPIUsage(channel *model.Channel) (*UpstreamQuotaUsage, error) {
	baseURL, err := upstreamBaseURL(channel)
	if err != nil {
		return nil, err
	}
	statusBody, err := fetchUpstreamBody(channel, baseURL+"/api/status", false)
	if err != nil {
		return nil, fmt.Errorf("failed to query New API status: %v", err)
	}
	var status struct {
		Data struct {
			QuotaPerUnit float64 `json:"quota_per_unit"`
		} `json:"data"`
	}
	if err := common.UnmarshalJsonStr(string(statusBody), &status); err != nil {
		return nil, fmt.Errorf("failed to parse New API status: %v", err)
	}
	quotaPerUnit := status.Data.QuotaPerUnit
	if quotaPerUnit <= 0 {
		return nil, errors.New("New API status did not report a positive quota_per_unit")
	}

	usageBody, err := fetchUpstreamBody(channel, baseURL+"/api/usage/token/", true)
	if err != nil {
		return nil, fmt.Errorf("failed to query New API token usage: %v", err)
	}
	var usage struct {
		Code    bool   `json:"code"`
		Message string `json:"message"`
		Data    struct {
			TotalUsed      float64 `json:"total_used"`
			TotalAvailable float64 `json:"total_available"`
			UnlimitedQuota bool    `json:"unlimited_quota"`
			UserQuota      *struct {
				Quota          float64 `json:"quota"`
				UsedQuota      float64 `json:"used_quota"`
				TotalUsed      float64 `json:"total_used"`
				TotalAvailable float64 `json:"total_available"`
			} `json:"user_quota"`
		} `json:"data"`
	}
	if err := common.UnmarshalJsonStr(string(usageBody), &usage); err != nil {
		return nil, fmt.Errorf("failed to parse New API token usage: %v", err)
	}
	if !usage.Code {
		return nil, fmt.Errorf("New API token usage query failed: %s", usage.Message)
	}

	remaining := usage.Data.TotalAvailable
	if usage.Data.UnlimitedQuota {
		remaining = math.Inf(1)
	}
	if usage.Data.UserQuota != nil {
		remaining = math.Min(remaining, usage.Data.UserQuota.TotalAvailable)
	}
	// The upstream account may credit and bill at a multiple of the paid
	// amount, so the balance is divided by the channel's unit rate. The
	// cumulative usage counter stays raw: the ledger converts it when it
	// derives a period cost.
	unitRate := ReconcileUpstreamUnitRate(channel.Id)
	var balance *float64
	if !math.IsInf(remaining, 1) {
		value := remaining / quotaPerUnit / unitRate
		balance = &value
	}

	raw := map[string]any{
		"quota_per_unit":     quotaPerUnit,
		"upstream_unit_rate": unitRate,
		"total_used":         usage.Data.TotalUsed,
		"total_available":    usage.Data.TotalAvailable,
		"unlimited_quota":    usage.Data.UnlimitedQuota,
		"balance_available":  balance != nil,
	}
	if usage.Data.UserQuota != nil {
		raw["user_quota_total_available"] = usage.Data.UserQuota.TotalAvailable
	}
	if balance != nil {
		raw["balance_usd"] = *balance
	}
	return &UpstreamQuotaUsage{
		Type:           ReconcileUpstreamNewAPI,
		BalanceUsd:     balance,
		TotalUsedQuota: usage.Data.TotalUsed,
		QuotaPerUnit:   quotaPerUnit,
		Raw:            raw,
	}, nil
}

func sub2APIUsageLocation(timezone string) *time.Location {
	if trimmed := strings.TrimSpace(timezone); trimmed != "" {
		if loc, err := time.LoadLocation(trimmed); err == nil {
			return loc
		}
	}
	return GetReconcileLocation()
}

// FetchSub2APIUsageRange queries the Sub2API usage API for a date range.
// start_date and end_date are inclusive and formatted as YYYY-MM-DD.
//
// Sub2API's daily_usage only honours `days`: it always returns a rolling window
// of the most recent `days` days ending today in the requested timezone and
// ignores start_date/end_date. We therefore ask for enough days to reach
// startDate (capped at 90) and report the covered window so callers can tell a
// missing day apart from a day the upstream cannot provide.
func FetchSub2APIUsageRange(channel *model.Channel, startDate, endDate, timezone string) (*Sub2APIUsageRange, error) {
	baseURL, err := upstreamBaseURL(channel)
	if err != nil {
		return nil, err
	}
	start, err := time.Parse(reconcileTimeFormat, startDate)
	if err != nil {
		return nil, fmt.Errorf("invalid start_date %q: %v", startDate, err)
	}
	end, err := time.Parse(reconcileTimeFormat, endDate)
	if err != nil {
		return nil, fmt.Errorf("invalid end_date %q: %v", endDate, err)
	}
	if start.After(end) {
		return nil, errors.New("start_date must not be after end_date")
	}

	loc := sub2APIUsageLocation(timezone)
	today := time.Now().In(loc).Format(reconcileTimeFormat)
	todayDate, err := time.Parse(reconcileTimeFormat, today)
	if err != nil {
		return nil, err
	}
	days := int(todayDate.Sub(start).Hours()/24) + 1
	if days < 1 {
		days = 1
	}
	if days > sub2APIMaxDailyWindow {
		days = sub2APIMaxDailyWindow
	}
	windowStart := todayDate.AddDate(0, 0, -(days - 1)).Format(reconcileTimeFormat)
	windowEnd := today

	values := url.Values{}
	values.Set("start_date", startDate)
	values.Set("end_date", endDate)
	values.Set("days", strconv.Itoa(days))
	if trimmedTimezone := strings.TrimSpace(timezone); trimmedTimezone != "" {
		values.Set("timezone", trimmedTimezone)
	}

	body, err := fetchUpstreamBody(channel, baseURL+upstreamSub2APIUsageKey+"?"+values.Encode(), true)
	if err != nil {
		return nil, fmt.Errorf("failed to query Sub2API usage: %v", err)
	}
	var usage struct {
		IsValid      *bool    `json:"isValid"`
		Remaining    *float64 `json:"remaining"`
		Balance      *float64 `json:"balance"`
		Subscription any      `json:"subscription"`
		Usage        *struct {
			Today *struct {
				ActualCost float64 `json:"actual_cost"`
			} `json:"today"`
			Total *struct {
				ActualCost float64 `json:"actual_cost"`
			} `json:"total"`
		} `json:"usage"`
		DailyUsage []struct {
			Date       string  `json:"date"`
			ActualCost float64 `json:"actual_cost"`
		} `json:"daily_usage"`
		ModelStats []struct {
			ActualCost float64 `json:"actual_cost"`
		} `json:"model_stats"`
	}
	if err := common.UnmarshalJsonStr(string(body), &usage); err != nil {
		return nil, fmt.Errorf("failed to parse Sub2API usage: %v", err)
	}
	if usage.IsValid != nil && !*usage.IsValid {
		return nil, errors.New("Sub2API rejected the key (isValid=false)")
	}

	daily := make(map[string]float64, len(usage.DailyUsage))
	var dailyTotal float64
	for _, item := range usage.DailyUsage {
		date := strings.TrimSpace(item.Date)
		if date == "" {
			continue
		}
		dailyTotal += item.ActualCost
		// The rolling window also contains days outside the requested range;
		// keep only requested dates so the total matches the query.
		if date < startDate || date > endDate {
			continue
		}
		daily[date] += item.ActualCost
	}
	total := 0.0
	for _, cost := range daily {
		total += cost
	}
	usedModelStats := false
	// The in-range cost comes from the daily_usage buckets. model_stats is
	// filtered by start_date/end_date and only exposes a whole-range total, so
	// it is used as a total fallback when daily_usage is empty and never split
	// across days. usage.today only describes today.
	if len(usage.DailyUsage) == 0 {
		if startDate == today && endDate == today && usage.Usage != nil && usage.Usage.Today != nil {
			total = usage.Usage.Today.ActualCost
			daily[today] = total
		} else if len(usage.ModelStats) > 0 {
			var modelTotal float64
			for _, item := range usage.ModelStats {
				modelTotal += item.ActualCost
			}
			total = modelTotal
			usedModelStats = true
			if startDate == endDate && startDate >= windowStart && startDate <= windowEnd {
				daily[startDate] = total
			}
		}
	}

	balance := usage.Remaining
	if balance == nil {
		balance = usage.Balance
	}
	raw := map[string]any{
		"daily_usage_count":    len(usage.DailyUsage),
		"daily_usage_in_range": len(daily),
		"daily_usage_total":    dailyTotal,
		"requested_days":       days,
		"window_start":         windowStart,
		"window_end":           windowEnd,
		"model_stats_count":    len(usage.ModelStats),
		"model_stats_fallback": usedModelStats,
		"remaining_present":    usage.Remaining != nil,
		"balance_present":      usage.Balance != nil,
		"subscription_present": usage.Subscription != nil,
	}
	if usage.Usage != nil && usage.Usage.Today != nil {
		raw["usage_today_actual_cost"] = usage.Usage.Today.ActualCost
	}
	if usage.Usage != nil && usage.Usage.Total != nil {
		raw["usage_total_actual_cost"] = usage.Usage.Total.ActualCost
	}
	if usage.Remaining != nil {
		raw["remaining"] = *usage.Remaining
	}
	if usage.Balance != nil {
		raw["balance"] = *usage.Balance
	}
	if usage.Subscription != nil {
		raw["subscription"] = usage.Subscription
	}

	// An upstream account may credit and bill at a multiple of the paid amount.
	// Divide cost and balance by the channel's unit rate so the ledger stores
	// real USD, and keep the raw readings in Raw for troubleshooting.
	unitRate := ReconcileUpstreamUnitRate(channel.Id)
	if unitRate != 1 {
		for date, cost := range daily {
			daily[date] = cost / unitRate
		}
		total /= unitRate
		if balance != nil {
			converted := *balance / unitRate
			balance = &converted
		}
	}
	raw["upstream_unit_rate"] = unitRate

	return &Sub2APIUsageRange{
		TotalActualCost: total,
		Daily:           daily,
		BalanceUsd:      balance,
		Raw:             raw,
		WindowStart:     windowStart,
		WindowEnd:       windowEnd,
	}, nil
}

func upstreamBaseURL(channel *model.Channel) (string, error) {
	if channel == nil {
		return "", errors.New("channel is nil")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(channel.GetBaseURL()), "/")
	if baseURL == "" {
		return "", errors.New("channel is missing base_url")
	}
	return baseURL, nil
}

func firstUpstreamKeyLine(key string) string {
	lines := strings.Split(strings.TrimSpace(key), "\n")
	return strings.TrimSpace(lines[0])
}

func fetchUpstreamBody(channel *model.Channel, rawURL string, withAuth bool) (body []byte, err error) {
	defer func() {
		if err == nil {
			return
		}
		channelId := 0
		if channel != nil {
			channelId = channel.Id
		}
		common.SysError(common.LogText("channel reconcile upstream request failed: channel_id=%d url=%s error=%v", channelId, rawURL, err))
	}()
	if remaining := upstreamRateLimitRemaining(rawURL); remaining > 0 {
		return nil, fmt.Errorf("upstream rate limited (429), retry in %s", remaining)
	}
	ctx, cancel := context.WithTimeout(context.Background(), upstreamRequestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if withAuth {
		key := firstUpstreamKeyLine(channel.Key)
		if key == "" {
			return nil, errors.New("channel is missing key")
		}
		request.Header.Set("Authorization", "Bearer "+key)
	}
	setting := channel.GetSetting()
	client, err := GetHttpClientWithProxySettings(setting.Proxy, setting)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusTooManyRequests {
		response.Body.Close()
		retryAfter := time.Duration(0)
		if seconds, parseErr := strconv.Atoi(strings.TrimSpace(response.Header.Get("Retry-After"))); parseErr == nil && seconds > 0 {
			retryAfter = time.Duration(seconds) * time.Second
		}
		cooldown := markUpstreamRateLimited(rawURL, retryAfter)
		return nil, fmt.Errorf("upstream rate limited (429); pausing this host for %s", cooldown)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream returned status code %d", response.StatusCode)
	}
	return io.ReadAll(response.Body)
}
