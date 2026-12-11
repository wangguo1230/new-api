package model

import (
	"errors"
	"time"
)

const (
	PelicanStatusSuccess     = "success"
	PelicanStatusFailed      = "failed"
	PelicanStatusUnsupported = "unsupported"

	// PelicanHistoryLimit is how many runs of one model of one channel are kept.
	PelicanHistoryLimit = 7

	PelicanDefaultIntervalMinutes = 1440
	PelicanMinIntervalMinutes     = 1
	PelicanMaxIntervalMinutes     = 10080
)

// ErrPelicanChannelRunning reports a channel whose pelican test is already in
// progress in this process.
var ErrPelicanChannelRunning = errors.New("pelican test is already running for this channel")

// PelicanArtwork is one model answer to the pelican prompt for one channel.
// Svg is never serialized to API clients directly; it is served by a separate
// endpoint after the channel's display switch is checked again.
type PelicanArtwork struct {
	Id         int64  `json:"id" gorm:"primaryKey"`
	ChannelId  int    `json:"channel_id" gorm:"index:idx_pelican_artwork_lookup,priority:1"`
	ModelName  string `json:"model" gorm:"column:model_name;type:varchar(255);index:idx_pelican_artwork_lookup,priority:2"`
	Status     string `json:"status" gorm:"type:varchar(32)"`
	Svg        string `json:"-" gorm:"type:mediumtext"`
	DurationMs int64  `json:"duration_ms"`
	CreatedAt  int64  `json:"created_at" gorm:"bigint;index:idx_pelican_artwork_lookup,priority:3"`
}

func NormalizePelicanInterval(minutes int) int {
	if minutes < PelicanMinIntervalMinutes {
		return PelicanMinIntervalMinutes
	}
	if minutes > PelicanMaxIntervalMinutes {
		return PelicanMaxIntervalMinutes
	}
	return minutes
}

// SavePelicanArtwork stores one result and keeps only the newest
// PelicanHistoryLimit rows for its channel and model.
func SavePelicanArtwork(artwork *PelicanArtwork) error {
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	if err := tx.Create(artwork).Error; err != nil {
		tx.Rollback()
		return err
	}
	var staleIds []int64
	err := tx.Model(&PelicanArtwork{}).
		Where("channel_id = ? AND model_name = ?", artwork.ChannelId, artwork.ModelName).
		Order("created_at desc, id desc").
		Offset(PelicanHistoryLimit).
		Pluck("id", &staleIds).Error
	if err != nil {
		tx.Rollback()
		return err
	}
	if len(staleIds) > 0 {
		if err := tx.Where("id IN ?", staleIds).Delete(&PelicanArtwork{}).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit().Error
}

func GetPelicanArtworkById(id int64) (*PelicanArtwork, error) {
	artwork := &PelicanArtwork{}
	if err := DB.First(artwork, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return artwork, nil
}

// PelicanArtworkList returns the recent results of the given channels, newest
// first, so the caller can group them without one query per model.
func PelicanArtworkList(channelIds []int) ([]*PelicanArtwork, error) {
	if len(channelIds) == 0 {
		return nil, nil
	}
	var artworks []*PelicanArtwork
	err := DB.Where("channel_id IN ?", channelIds).
		Order("created_at desc, id desc").
		Find(&artworks).Error
	if err != nil {
		return nil, err
	}
	return artworks, nil
}

func GetPelicanEnabledChannels() ([]*Channel, error) {
	var channels []*Channel
	err := DB.Omit("key").Where("pelican_enabled = ?", true).Order("id desc").Find(&channels).Error
	return channels, err
}

func GetAllChannelsForPelican() ([]*Channel, error) {
	var channels []*Channel
	err := DB.Omit("key").Order("id desc").Find(&channels).Error
	return channels, err
}

func HasPelicanEnabledChannels() bool {
	var count int64
	if err := DB.Model(&Channel{}).Where("pelican_enabled = ?", true).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func GetDuePelicanChannels(now int64) ([]*Channel, error) {
	var channels []*Channel
	err := DB.Where("pelican_enabled = ? AND (pelican_next_at = 0 OR pelican_next_at <= ?)", true, now).
		Order("id asc").
		Find(&channels).Error
	return channels, err
}

// UpdatePelicanConfig writes the display/schedule switch and the period. The
// update uses a column map so disabling, which is the zero value, is written.
func UpdatePelicanConfig(channelId int, enabled bool, intervalMinutes int) error {
	intervalMinutes = NormalizePelicanInterval(intervalMinutes)
	nextAt := int64(0)
	if enabled {
		nextAt = time.Now().Unix()
	}
	return DB.Model(&Channel{}).Where("id = ?", channelId).Updates(map[string]any{
		"pelican_enabled":          enabled,
		"pelican_interval_minutes": intervalMinutes,
		"pelican_next_at":          nextAt,
	}).Error
}

func SetPelicanNextRun(channelId int, nextAt int64) error {
	return DB.Model(&Channel{}).Where("id = ?", channelId).Update("pelican_next_at", nextAt).Error
}

func DeletePelicanArtworksByChannel(channelId int) error {
	return DB.Where("channel_id = ?", channelId).Delete(&PelicanArtwork{}).Error
}
