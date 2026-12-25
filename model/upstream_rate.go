package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Statuses of a stored upstream account.
const (
	UpstreamRateStatusOK           = "ok"
	UpstreamRateStatusNeedReauth   = "need_reauth"
	UpstreamRateStatusNoPermission = "no_permission"
	UpstreamRateStatusDisabled     = "disabled"
)

// UpstreamRateCredential is the login of one channel's upstream account.
// PasswordCipher holds a value sealed by common.EncryptSecretBox and bound to
// the channel id, never a plaintext password.
type UpstreamRateCredential struct {
	ChannelId      int    `json:"channel_id" gorm:"primaryKey"`
	Platform       string `json:"platform" gorm:"type:varchar(32)"`
	BaseURL        string `json:"base_url" gorm:"type:varchar(255)"`
	Account        string `json:"account" gorm:"type:varchar(255)"`
	PasswordCipher string `json:"-" gorm:"type:text"`
	Status         string `json:"status" gorm:"type:varchar(32);index"`
	LastSuccessAt  int64  `json:"last_success_at"`
	LastError      string `json:"last_error" gorm:"type:text"`
	CreatedAt      int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (UpstreamRateCredential) TableName() string {
	return "upstream_rate_credentials"
}

// UpstreamGroupRateSnapshot is one observed upstream group multiplier. A row is
// added only when the multiplier changes, so the table keeps the price history
// of a group without growing while nothing changes.
type UpstreamGroupRateSnapshot struct {
	Id          int64   `json:"id" gorm:"primaryKey"`
	ChannelId   int     `json:"channel_id" gorm:"uniqueIndex:idx_upstream_group_rate_snapshot,priority:1"`
	GroupId     string  `json:"group_id" gorm:"type:varchar(128);uniqueIndex:idx_upstream_group_rate_snapshot,priority:2"`
	GroupName   string  `json:"group_name" gorm:"type:varchar(255)"`
	Platform    string  `json:"platform" gorm:"type:varchar(32)"`
	Multiplier  float64 `json:"multiplier" gorm:"uniqueIndex:idx_upstream_group_rate_snapshot,priority:3"`
	Deleted     bool    `json:"deleted" gorm:"uniqueIndex:idx_upstream_group_rate_snapshot,priority:4"`
	FirstSeenAt int64   `json:"first_seen_at"`
	LastSeenAt  int64   `json:"last_seen_at"`
}

func (UpstreamGroupRateSnapshot) TableName() string {
	return "upstream_group_rate_snapshots"
}

// UpstreamGroupRateChange is one detected price change of an upstream group.
// AvgDailyCost and DailyImpact stay nil when the local consumption of the group
// is unknown, so an unestimated change is never read as a zero impact.
type UpstreamGroupRateChange struct {
	Id            int64    `json:"id" gorm:"primaryKey"`
	ChannelId     int      `json:"channel_id" gorm:"uniqueIndex:idx_upstream_group_rate_change,priority:1"`
	GroupId       string   `json:"group_id" gorm:"type:varchar(128);uniqueIndex:idx_upstream_group_rate_change,priority:2"`
	GroupName     string   `json:"group_name" gorm:"type:varchar(255)"`
	OldMultiplier float64  `json:"old_multiplier" gorm:"uniqueIndex:idx_upstream_group_rate_change,priority:3"`
	NewMultiplier float64  `json:"new_multiplier" gorm:"uniqueIndex:idx_upstream_group_rate_change,priority:4"`
	DeltaPercent  float64  `json:"delta_percent"`
	DetectedAt    int64    `json:"detected_at" gorm:"uniqueIndex:idx_upstream_group_rate_change,priority:5"`
	AvgDailyCost  *float64 `json:"avg_daily_cost"`
	DailyImpact   *float64 `json:"daily_impact"`
	Notified      bool     `json:"notified"`
}

func (UpstreamGroupRateChange) TableName() string {
	return "upstream_group_rate_changes"
}

// GetUpstreamRateCredential returns the credential stored for a channel, or nil
// when the channel has none.
func GetUpstreamRateCredential(channelId int) (*UpstreamRateCredential, error) {
	var credential UpstreamRateCredential
	err := DB.Where("channel_id = ?", channelId).First(&credential).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &credential, nil
}

// UpsertUpstreamRateCredential writes the credential of a channel, replacing
// the stored one.
func UpsertUpstreamRateCredential(credential *UpstreamRateCredential) error {
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "channel_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"platform",
			"base_url",
			"account",
			"password_cipher",
			"status",
			"last_success_at",
			"last_error",
			"updated_at",
		}),
	}).Create(credential).Error
}

// UpdateUpstreamRateCredentialState stores the outcome of the latest login or
// read of a channel. succeededAt is nil unless that outcome was a success.
func UpdateUpstreamRateCredentialState(channelId int, status string, lastError string, succeededAt *int64) error {
	fields := map[string]any{
		"status":     status,
		"last_error": lastError,
		"updated_at": common.GetTimestamp(),
	}
	if succeededAt != nil {
		fields["last_success_at"] = *succeededAt
	}
	return DB.Model(&UpstreamRateCredential{}).
		Where("channel_id = ?", channelId).
		Updates(fields).Error
}

// ListUpstreamGroupRateSnapshots returns every snapshot row of a channel, the
// oldest observation first. The newest row of a group is therefore the last one
// of that group, whichever multiplier it holds.
func ListUpstreamGroupRateSnapshots(channelId int) ([]*UpstreamGroupRateSnapshot, error) {
	var rows []*UpstreamGroupRateSnapshot
	err := DB.Where("channel_id = ?", channelId).
		Order("last_seen_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// FindUpstreamGroupRateSnapshot returns the stored row of one channel, group,
// multiplier and deleted state, or nil when there is none.
func FindUpstreamGroupRateSnapshot(tx *gorm.DB, channelId int, groupId string, multiplier float64, deleted bool) (*UpstreamGroupRateSnapshot, error) {
	var row UpstreamGroupRateSnapshot
	err := tx.Where("channel_id = ? AND group_id = ? AND multiplier = ? AND deleted = ?", channelId, groupId, multiplier, deleted).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CreateUpstreamGroupRateSnapshot inserts a snapshot row. A row another node
// already wrote for the same observation is left untouched, so repeating a
// round never duplicates it.
func CreateUpstreamGroupRateSnapshot(tx *gorm.DB, row *UpstreamGroupRateSnapshot) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

// RefreshUpstreamGroupRateSnapshotSeen stamps the moment a stored multiplier
// was observed again, with the name the group carries now.
func RefreshUpstreamGroupRateSnapshotSeen(tx *gorm.DB, id int64, groupName string, at int64) error {
	return tx.Model(&UpstreamGroupRateSnapshot{}).
		Where("id = ?", id).
		Updates(map[string]any{"group_name": groupName, "last_seen_at": at}).Error
}

// RestartUpstreamGroupRateSnapshot stamps a stored row as observed again from
// at on. A multiplier that returns after another one keeps its single row, so
// its observation window restarts instead of pretending it never changed.
func RestartUpstreamGroupRateSnapshot(tx *gorm.DB, id int64, groupName string, at int64) error {
	return tx.Model(&UpstreamGroupRateSnapshot{}).
		Where("id = ?", id).
		Updates(map[string]any{"group_name": groupName, "first_seen_at": at, "last_seen_at": at}).Error
}

// CreateUpstreamGroupRateChange inserts a detected change. The unique index
// keeps a repeated round from recording the same change twice.
func CreateUpstreamGroupRateChange(tx *gorm.DB, row *UpstreamGroupRateChange) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

// MarkUpstreamGroupRateChangeNotified records that the alert of a detected
// change went out. The change is addressed by its unique key, so a row another
// node inserted first is marked too.
func MarkUpstreamGroupRateChangeNotified(change *UpstreamGroupRateChange) error {
	return DB.Model(&UpstreamGroupRateChange{}).
		Where("channel_id = ? AND group_id = ? AND old_multiplier = ? AND new_multiplier = ? AND detected_at = ?",
			change.ChannelId, change.GroupId, change.OldMultiplier, change.NewMultiplier, change.DetectedAt).
		Updates(map[string]any{"notified": true}).Error
}

// UpdateUpstreamRateCredentialTarget stores where a channel's upstream login is
// sent, so a configuration change reaches the next login.
func UpdateUpstreamRateCredentialTarget(channelId int, platform string, baseURL string) error {
	return DB.Model(&UpstreamRateCredential{}).
		Where("channel_id = ?", channelId).
		Updates(map[string]any{
			"platform":   platform,
			"base_url":   baseURL,
			"updated_at": common.GetTimestamp(),
		}).Error
}

// ListUpstreamGroupRateChanges returns the detected changes of the inclusive
// time range, newest first, with the total number of matching rows. A channel
// id of 0 and a zero timestamp leave that filter out.
func ListUpstreamGroupRateChanges(channelId int, startAt int64, endAt int64, offset int, limit int) ([]*UpstreamGroupRateChange, int64, error) {
	query := DB.Model(&UpstreamGroupRateChange{})
	if channelId > 0 {
		query = query.Where("channel_id = ?", channelId)
	}
	if startAt > 0 {
		query = query.Where("detected_at >= ?", startAt)
	}
	if endAt > 0 {
		query = query.Where("detected_at <= ?", endAt)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []*UpstreamGroupRateChange
	err := query.Order("detected_at DESC, id DESC").
		Offset(max(0, offset)).
		Limit(max(1, limit)).
		Find(&rows).Error
	return rows, total, err
}

// ListUpstreamGroupRateHistory returns every observed multiplier of one group,
// oldest first, including the row that marks the group as removed.
func ListUpstreamGroupRateHistory(channelId int, groupId string) ([]*UpstreamGroupRateSnapshot, error) {
	var rows []*UpstreamGroupRateSnapshot
	err := DB.Where("channel_id = ? AND group_id = ?", channelId, groupId).
		Order("first_seen_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}
