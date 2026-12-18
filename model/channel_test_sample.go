package model

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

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

// splitChannelGroups turns a channel's comma-separated group list into unique names.
func splitChannelGroups(group string) []string {
	parts := strings.Split(group, ",")
	groups := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		groups = append(groups, name)
	}
	return groups
}

// AvailableChannelGroups lists every group used by enabled channels.
func AvailableChannelGroups(ctx context.Context) ([]string, error) {
	var channels []Channel
	if err := DB.WithContext(ctx).Select("group").Where("status = ?", common.ChannelStatusEnabled).Order("id").Find(&channels).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	groups := make([]string, 0)
	for _, ch := range channels {
		for _, group := range splitChannelGroups(ch.Group) {
			if _, dup := seen[group]; dup {
				continue
			}
			seen[group] = struct{}{}
			groups = append(groups, group)
		}
	}
	slices.Sort(groups)
	return groups, nil
}
