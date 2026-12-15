package model

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const channelStatusWindow = 7 * 24 * time.Hour

// channelSampleRetention keeps samples long enough for the widest status view.
const channelSampleRetention = 30 * 24 * time.Hour

// ChannelStatusWindowDays are the selectable status windows in days.
var ChannelStatusWindowDays = []int{7, 15, 30}

// NormalizeChannelStatusDays falls back to the widest window for unknown input.
func NormalizeChannelStatusDays(days int) int {
	for _, allowed := range ChannelStatusWindowDays {
		if days == allowed {
			return days
		}
	}
	return 30
}

type ChannelTestSample struct {
	ID        int64 `gorm:"primaryKey"`
	ChannelID int   `gorm:"not null"`
	TestedAt  int64 `gorm:"not null;index"`
	Succeeded bool  `gorm:"not null"`
	LatencyMs int64 `gorm:"not null"`
}

func RecordChannelTest(channelID int, succeeded bool, latencyMs int64) {
	now := time.Now()
	sample := ChannelTestSample{ChannelID: channelID, TestedAt: now.Unix(), Succeeded: succeeded, LatencyMs: latencyMs}
	if err := DB.Create(&sample).Error; err != nil {
		common.SysError(common.LogText("failed to record channel test: %v", err))
		return
	}
	if err := DB.Where("tested_at < ?", now.Add(-channelSampleRetention).Unix()).Delete(&ChannelTestSample{}).Error; err != nil {
		common.SysError(common.LogText("failed to prune channel tests: %v", err))
	}
}

// PublicChannelStatusSample is one recent probe result shown on the status page.
type PublicChannelStatusSample struct {
	Succeeded bool  `json:"succeeded"`
	LatencyMs int64 `json:"latency_ms"`
}

type PublicChannelStatus struct {
	ID           int                         `json:"id"`
	Name         string                      `json:"name"`
	Type         int                         `json:"type"`
	Model        string                      `json:"model"`
	Status       string                      `json:"status"`
	LatencyMs    *int64                      `json:"latency_ms"`
	Availability *float64                    `json:"availability"`
	History      []PublicChannelStatusSample `json:"history"`
}

func PublicChannelStatuses(ctx context.Context, now time.Time, days int) ([]PublicChannelStatus, error) {
	days = NormalizeChannelStatusDays(days)
	window := time.Duration(days) * 24 * time.Hour
	db := DB.WithContext(ctx)
	var channels []Channel
	if err := db.Select("id", "name", "type", "models", "status").Order("id").Find(&channels).Error; err != nil {
		return nil, err
	}
	out := make([]PublicChannelStatus, len(channels))
	byID := make(map[int]int, len(channels))
	for i, ch := range channels {
		model, _, _ := strings.Cut(ch.Models, ",")
		status := "unknown"
		if ch.Status == common.ChannelStatusManuallyDisabled || ch.Status == common.ChannelStatusAutoDisabled {
			status = "disabled"
		}
		out[i] = PublicChannelStatus{ID: ch.Id, Name: ch.Name, Type: ch.Type, Model: strings.TrimSpace(model), Status: status, History: []PublicChannelStatusSample{}}
		byID[ch.Id] = i
	}
	rows, err := db.Model(&ChannelTestSample{}).Select("channel_id, succeeded, latency_ms").Where("tested_at BETWEEN ? AND ?", now.Add(-window).Unix(), now.Unix()).Order("tested_at DESC, id DESC").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make([]struct{ passed, total int }, len(channels))
	for rows.Next() {
		var id int
		var ok bool
		var ms int64
		if err := rows.Scan(&id, &ok, &ms); err != nil {
			return nil, err
		}
		i, exists := byID[id]
		if !exists {
			continue
		}
		ch := &out[i]
		if counts[i].total == 0 {
			ch.LatencyMs = &ms
			if ch.Status != "disabled" {
				ch.Status = "unhealthy"
				if ok {
					ch.Status = "healthy"
				}
			}
		}
		counts[i].total++
		if ok {
			counts[i].passed++
		}
		if len(ch.History) < 60 {
			ch.History = append(ch.History, PublicChannelStatusSample{Succeeded: ok, LatencyMs: ms})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, count := range counts {
		if count.total == 0 {
			continue
		}
		pct := 100 * float64(count.passed) / float64(count.total)
		out[i].Availability = &pct
		slices.Reverse(out[i].History)
	}
	return out, nil
}
