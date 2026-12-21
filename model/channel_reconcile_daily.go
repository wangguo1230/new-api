package model

import (
	"time"

	"gorm.io/gorm/clause"
)

// ChannelReconcileDaily is the reconciliation ledger: one row per channel per
// day. LocalCost is what songsong users consumed on the channel; UpstreamCost
// is what the channel was billed upstream. Profit = LocalCost - UpstreamCost.
// UpstreamCost/Profit stay nil when the upstream reading is unavailable so
// totals never mix unknown costs with real ones.
type ChannelReconcileDaily struct {
	Id              int64    `json:"id" gorm:"primaryKey"`
	Date            string   `json:"date" gorm:"type:varchar(10);uniqueIndex:idx_channel_reconcile_daily_date_channel,priority:1;index:idx_channel_reconcile_daily_date"`
	ChannelId       int      `json:"channel_id" gorm:"uniqueIndex:idx_channel_reconcile_daily_date_channel,priority:2"`
	ChannelName     string   `json:"channel_name" gorm:"type:varchar(255)"`
	ChannelType     int      `json:"channel_type"`
	UpstreamType    string   `json:"upstream_type" gorm:"type:varchar(32)"`
	LocalCost       float64  `json:"local_cost"`
	UpstreamCost    *float64 `json:"upstream_cost"`
	Profit          *float64 `json:"profit"`
	UpstreamBalance *float64 `json:"upstream_balance"`
	// UpstreamUnitRate is the rate the upstream readings were divided by when
	// the row was computed, so an adjusted row stays auditable.
	UpstreamUnitRate float64 `json:"upstream_unit_rate"`
	Status           string  `json:"status" gorm:"type:varchar(32)"`
	Reason           string  `json:"reason" gorm:"type:text"`
	FinalizedAt      *int64  `json:"finalized_at"`
	// Manual fields are filled by an operator when a diff needs a decision.
	// A manual upstream cost overrides the reading and is preserved across
	// recomputes.
	ReasonCategory     string   `json:"reason_category" gorm:"type:varchar(32)"`
	Note               string   `json:"note" gorm:"type:text"`
	ManualUpstreamCost *float64 `json:"manual_upstream_cost"`
	HandledAt          *int64   `json:"handled_at"`
	// DuplicateKey fields are derived on read: the channel shares its upstream
	// key with other channels and the shared cost is only billed once. They are
	// never persisted so stored readings stay raw.
	DuplicateKey      bool  `json:"duplicate_key" gorm:"-"`
	DuplicateKeyGroup []int `json:"duplicate_key_group,omitempty" gorm:"-"`
	CreatedAt         int64 `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt         int64 `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (ChannelReconcileDaily) TableName() string {
	return "channel_reconcile_daily"
}

// UpsertChannelReconcileDaily inserts or refreshes ledger rows. The unique
// (date, channel_id) index makes repeated refreshes idempotent.
func UpsertChannelReconcileDaily(rows []*ChannelReconcileDaily) error {
	if len(rows) == 0 {
		return nil
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "date"}, {Name: "channel_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"channel_name",
			"channel_type",
			"upstream_type",
			"local_cost",
			"upstream_cost",
			"profit",
			"upstream_balance",
			"upstream_unit_rate",
			"status",
			"reason",
			"finalized_at",
			"reason_category",
			"note",
			"manual_upstream_cost",
			"handled_at",
			"updated_at",
		}),
	}).Create(&rows).Error
}

func GetChannelReconcileDailyRowsByDate(date string) ([]*ChannelReconcileDaily, error) {
	var rows []*ChannelReconcileDaily
	err := DB.Where("date = ?", date).Order("channel_id ASC").Find(&rows).Error
	return rows, err
}

func GetChannelReconcileDailyRowsByRange(startDate, endDate string) ([]*ChannelReconcileDaily, error) {
	var rows []*ChannelReconcileDaily
	err := DB.Where("date >= ? AND date <= ?", startDate, endDate).
		Order("date ASC, channel_id ASC").
		Find(&rows).Error
	return rows, err
}

func GetChannelReconcileDailyRow(date string, channelId int) (*ChannelReconcileDaily, error) {
	row := &ChannelReconcileDaily{}
	err := DB.Where("date = ? AND channel_id = ?", date, channelId).First(row).Error
	return row, err
}

func UpdateChannelReconcileAdjustment(date string, channelId int, fields map[string]any) error {
	fields["updated_at"] = time.Now().Unix()
	return DB.Model(&ChannelReconcileDaily{}).
		Where("date = ? AND channel_id = ?", date, channelId).
		Updates(fields).Error
}

// ChannelReconcileKeyHistory keeps one row per upstream key fingerprint a
// channel has used. A rotated key therefore keeps its own first/last seen
// window instead of rewriting the channel's history.
type ChannelReconcileKeyHistory struct {
	Id          int64  `json:"id" gorm:"primaryKey"`
	ChannelId   int    `json:"channel_id" gorm:"uniqueIndex:idx_channel_reconcile_key,priority:1"`
	Fingerprint string `json:"fingerprint" gorm:"type:varchar(32);uniqueIndex:idx_channel_reconcile_key,priority:2"`
	KeyMasked   string `json:"key_masked" gorm:"type:varchar(64)"`
	FirstSeenAt int64  `json:"first_seen_at" gorm:"index:idx_channel_reconcile_key_first_seen"`
	LastSeenAt  int64  `json:"last_seen_at"`
}

func (ChannelReconcileKeyHistory) TableName() string {
	return "channel_reconcile_key_history"
}

func RecordChannelReconcileKey(channelId int, fingerprint, masked string, at int64) error {
	if channelId <= 0 || fingerprint == "" {
		return nil
	}
	if at <= 0 {
		at = time.Now().Unix()
	}
	row := &ChannelReconcileKeyHistory{
		ChannelId:   channelId,
		Fingerprint: fingerprint,
		KeyMasked:   masked,
		FirstSeenAt: at,
		LastSeenAt:  at,
	}
	return DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "channel_id"}, {Name: "fingerprint"}},
		DoUpdates: clause.Assignments(map[string]any{"last_seen_at": at}),
	}).Create(row).Error
}

func GetChannelReconcileKeyHistory(channelIds []int) ([]*ChannelReconcileKeyHistory, error) {
	if len(channelIds) == 0 {
		return nil, nil
	}
	var rows []*ChannelReconcileKeyHistory
	err := DB.Where("channel_id IN ?", channelIds).
		Order("channel_id ASC, first_seen_at ASC").
		Find(&rows).Error
	return rows, err
}
