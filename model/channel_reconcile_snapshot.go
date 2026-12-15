package model

import (
	"errors"

	"gorm.io/gorm"
)

// ChannelReconcileSnapshot records one upstream usage reading captured for
// channel reconciliation. New API upstreams store their cumulative
// token_used value so that period usage can be derived from two snapshots.
type ChannelReconcileSnapshot struct {
	Id                     int64    `json:"id" gorm:"primaryKey"`
	ChannelId              int      `json:"channel_id" gorm:"index:idx_channel_captured,priority:1"`
	UpstreamType           string   `json:"upstream_type" gorm:"type:varchar(32)"`
	CapturedAt             int64    `json:"captured_at" gorm:"bigint;index:idx_channel_captured,priority:2"`
	BalanceUsd             *float64 `json:"balance_usd"`
	UpstreamTotalUsedQuota float64  `json:"upstream_total_used_quota"`
	QuotaPerUnit           float64  `json:"quota_per_unit"`
	RawData                string   `json:"raw_data" gorm:"type:text"`
}

func (ChannelReconcileSnapshot) TableName() string {
	return "channel_reconcile_snapshots"
}

func CreateChannelReconcileSnapshot(snapshot *ChannelReconcileSnapshot) error {
	return DB.Create(snapshot).Error
}

func GetReconcileSnapshotAtOrBefore(channelId int, timestamp int64) (*ChannelReconcileSnapshot, error) {
	var snapshot ChannelReconcileSnapshot
	err := DB.Where("channel_id = ? AND captured_at <= ?", channelId, timestamp).
		Order("captured_at DESC").
		First(&snapshot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func GetLatestReconcileSnapshot(channelId int) (*ChannelReconcileSnapshot, error) {
	var snapshot ChannelReconcileSnapshot
	err := DB.Where("channel_id = ?", channelId).
		Order("captured_at DESC").
		First(&snapshot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// GetEarliestReconcileSnapshotAfter returns the oldest snapshot captured at or
// after the timestamp. It lets the daily ledger fall back to a partial-day
// baseline when the process started after midnight.
func GetEarliestReconcileSnapshotAfter(channelId int, timestamp int64) (*ChannelReconcileSnapshot, error) {
	var snapshot ChannelReconcileSnapshot
	err := DB.Where("channel_id = ? AND captured_at >= ?", channelId, timestamp).
		Order("captured_at ASC").
		First(&snapshot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// GetReconcileSnapshotsBetween returns the snapshots captured inside
// [startTs, endTs], oldest first. It is used to detect upstream usage resets
// (for example after an API key replacement).
func GetReconcileSnapshotsBetween(channelId int, startTs, endTs int64) ([]*ChannelReconcileSnapshot, error) {
	var snapshots []*ChannelReconcileSnapshot
	err := DB.Where("channel_id = ? AND captured_at >= ? AND captured_at <= ?", channelId, startTs, endTs).
		Order("captured_at ASC").
		Find(&snapshots).Error
	if err != nil {
		return nil, err
	}
	return snapshots, nil
}

func GetReconcileSnapshotBounds(channelId int) (oldest int64, newest int64, ok bool, err error) {
	var bounds struct {
		Oldest *int64
		Newest *int64
	}
	err = DB.Model(&ChannelReconcileSnapshot{}).
		Where("channel_id = ?", channelId).
		Select("MIN(captured_at) AS oldest, MAX(captured_at) AS newest").
		Scan(&bounds).Error
	if err != nil {
		return 0, 0, false, err
	}
	if bounds.Oldest == nil || bounds.Newest == nil {
		return 0, 0, false, nil
	}
	return *bounds.Oldest, *bounds.Newest, true, nil
}

func DeleteChannelReconcileSnapshotsBefore(cutoff int64) (int64, error) {
	result := DB.Where("captured_at < ?", cutoff).Delete(&ChannelReconcileSnapshot{})
	return result.RowsAffected, result.Error
}
