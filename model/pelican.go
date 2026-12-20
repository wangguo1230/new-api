package model

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

const (
	PelicanStatusSuccess     = "success"
	PelicanStatusFailed      = "failed"
	PelicanStatusUnsupported = "unsupported"

	// PelicanHistoryLimit is how many runs of one model of one channel are kept.
	PelicanHistoryLimit = 7

	// PelicanTestLogLimit is how many audit log rows are kept.
	PelicanTestLogLimit = 5000

	PelicanDefaultIntervalMinutes = 1440
	PelicanMinIntervalMinutes     = 1
	PelicanMaxIntervalMinutes     = 10080

	PelicanNotifyConfigId = 1
	PelicanPromptConfigId = 1

	PelicanPromptMaxLength = 4000
	PelicanDefaultPrompt   = "Create a single HTML file containing an SVG animation of a pelican riding a bicycle."
)

// ErrPelicanGroupRunning reports a user group whose pelican test is already in
// progress in this process.
var ErrPelicanGroupRunning = errors.New("pelican test is already running for this group")

// PelicanGroupConfig is the pelican test schedule of one user group. Channels
// belong to the group through their group field, so a channel can be tested by
// more than one group schedule.
type PelicanGroupConfig struct {
	Group           string `json:"group" gorm:"primaryKey;type:varchar(64)"`
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"interval_minutes" gorm:"default:1440"`
	NextAt          int64  `json:"next_at" gorm:"bigint;default:0"`
}

// PelicanNotifyConfig stores which administrators are notified after a test
// round, and through which channels. There is only one row (id = 1).
type PelicanNotifyConfig struct {
	Id          int    `json:"id" gorm:"primaryKey"`
	AdminIds    string `json:"admin_ids" gorm:"type:text"`
	NotifyTypes string `json:"notify_types" gorm:"type:text"`
}

// PelicanSVG is the SVG answer of one model. MySQL needs mediumtext because an
// answer can be up to 600 KB; PostgreSQL and SQLite store it as text.
type PelicanSVG string

func (PelicanSVG) GormDBDataType(db *gorm.DB, _ *schema.Field) string {
	switch db.Dialector.Name() {
	case "mysql", "sqlite":
		return "mediumtext"
	default:
		return "text"
	}
}

// PelicanArtwork is one model answer to the pelican prompt for one channel.
// Svg is never serialized to API clients directly; it is served by a separate
// endpoint after the channel's display switch is checked again.
type PelicanArtwork struct {
	Id         int64      `json:"id" gorm:"primaryKey"`
	ChannelId  int        `json:"channel_id" gorm:"index:idx_pelican_artwork_lookup,priority:1"`
	ModelName  string     `json:"model" gorm:"column:model_name;type:varchar(255);index:idx_pelican_artwork_lookup,priority:2"`
	Status     string     `json:"status" gorm:"type:varchar(32)"`
	Svg        PelicanSVG `json:"-"`
	DurationMs int64      `json:"duration_ms"`
	CreatedAt  int64      `json:"created_at" gorm:"bigint;index:idx_pelican_artwork_lookup,priority:3"`
}

// PelicanPromptConfig stores the drawing prompt sent to every model. There is
// only one row (id = 1); an empty table means the built-in default prompt.
type PelicanPromptConfig struct {
	Id     int    `json:"id" gorm:"primaryKey"`
	Prompt string `json:"prompt" gorm:"type:text"`
}

// GetPelicanPrompt returns the configured prompt, falling back to the built-in
// default when it has never been changed.
func GetPelicanPrompt() (string, error) {
	config := &PelicanPromptConfig{Id: PelicanPromptConfigId}
	err := DB.First(config, "id = ?", PelicanPromptConfigId).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return PelicanDefaultPrompt, nil
	}
	if err != nil {
		return "", err
	}
	prompt := strings.TrimSpace(config.Prompt)
	if prompt == "" {
		return PelicanDefaultPrompt, nil
	}
	return prompt, nil
}

func SavePelicanPrompt(prompt string) error {
	config := &PelicanPromptConfig{
		Id:     PelicanPromptConfigId,
		Prompt: strings.TrimSpace(prompt),
	}
	return DB.Save(config).Error
}

// PelicanTestLog is one test attempt kept for the admin audit view. Unlike
// artwork it stores the failure detail, and it is not deleted when the artwork
// history is cleared.
type PelicanTestLog struct {
	Id          int64  `json:"id" gorm:"primaryKey"`
	GroupName   string `json:"group" gorm:"column:group_name;type:varchar(64);index:idx_pelican_test_log_created,priority:2"`
	ChannelId   int    `json:"channel_id" gorm:"index:idx_pelican_test_log_created,priority:3"`
	ChannelName string `json:"channel_name" gorm:"type:varchar(255)"`
	ModelName   string `json:"model" gorm:"column:model_name;type:varchar(255)"`
	Status      string `json:"status" gorm:"type:varchar(32)"`
	DurationMs  int64  `json:"duration_ms"`
	Detail      string `json:"detail" gorm:"type:text"`
	CreatedAt   int64  `json:"created_at" gorm:"bigint;index:idx_pelican_test_log_created,priority:1"`
}

// SavePelicanTestLog stores one audit row and keeps only the newest
// PelicanTestLogLimit rows.
func SavePelicanTestLog(entry *PelicanTestLog) error {
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	if err := tx.Create(entry).Error; err != nil {
		tx.Rollback()
		return err
	}
	var staleIds []int64
	err := tx.Model(&PelicanTestLog{}).
		Order("created_at desc, id desc").
		Offset(PelicanTestLogLimit).
		Pluck("id", &staleIds).Error
	if err != nil {
		tx.Rollback()
		return err
	}
	if len(staleIds) > 0 {
		if err := tx.Where("id IN ?", staleIds).Delete(&PelicanTestLog{}).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit().Error
}

// PelicanTestLogList returns the newest audit rows first.
func PelicanTestLogList(limit int) ([]*PelicanTestLog, error) {
	if limit <= 0 {
		limit = 200
	}
	var logs []*PelicanTestLog
	err := DB.Order("created_at desc, id desc").Limit(limit).Find(&logs).Error
	return logs, err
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

// GetPelicanModels returns the models the administrator selected for the
// pelican test on this channel.
func (channel *Channel) GetPelicanModels() []string {
	if channel.PelicanModels == "" {
		return nil
	}
	models := strings.Split(channel.PelicanModels, ",")
	result := make([]string, 0, len(models))
	for _, name := range models {
		name = strings.TrimSpace(name)
		if name != "" {
			result = append(result, name)
		}
	}
	return result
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

func GetPelicanGroupConfigs() ([]*PelicanGroupConfig, error) {
	var configs []*PelicanGroupConfig
	err := DB.Order(commonGroupCol + " asc").Find(&configs).Error
	return configs, err
}

func GetPelicanGroupConfig(group string) (*PelicanGroupConfig, error) {
	config := &PelicanGroupConfig{}
	if err := DB.First(config, commonGroupCol+" = ?", group).Error; err != nil {
		return nil, err
	}
	return config, nil
}

// SavePelicanGroupConfig writes the schedule of a group. Turning it on runs the
// first round right away; changing the period while it is on reschedules from
// now. Turning it off clears the next run.
func SavePelicanGroupConfig(group string, enabled bool, intervalMinutes int) error {
	group = strings.TrimSpace(group)
	if group == "" {
		return errors.New("group is required")
	}
	intervalMinutes = NormalizePelicanInterval(intervalMinutes)
	existing, err := GetPelicanGroupConfig(group)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if !enabled {
		return DB.Model(&PelicanGroupConfig{}).Where(commonGroupCol+" = ?", group).Updates(map[string]any{
			"enabled":          false,
			"interval_minutes": intervalMinutes,
			"next_at":          0,
		}).Error
	}
	now := time.Now().Unix()
	if existing == nil {
		return DB.Create(&PelicanGroupConfig{
			Group:           group,
			Enabled:         true,
			IntervalMinutes: intervalMinutes,
			NextAt:          now,
		}).Error
	}
	nextAt := existing.NextAt
	if !existing.Enabled || nextAt == 0 {
		nextAt = now
	} else if existing.IntervalMinutes != intervalMinutes {
		nextAt = now + int64(intervalMinutes)*60
	}
	return DB.Model(&PelicanGroupConfig{}).Where(commonGroupCol+" = ?", group).Updates(map[string]any{
		"enabled":          true,
		"interval_minutes": intervalMinutes,
		"next_at":          nextAt,
	}).Error
}

func SetPelicanGroupNextRun(group string, nextAt int64) error {
	return DB.Model(&PelicanGroupConfig{}).Where(commonGroupCol+" = ?", group).Update("next_at", nextAt).Error
}

func HasPelicanEnabledGroups() bool {
	var count int64
	if err := DB.Model(&PelicanGroupConfig{}).Where("enabled = ?", true).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func GetDuePelicanGroups(now int64) ([]*PelicanGroupConfig, error) {
	var configs []*PelicanGroupConfig
	err := DB.Where("enabled = ? AND (next_at = 0 OR next_at <= ?)", true, now).
		Order(commonGroupCol + " asc").
		Find(&configs).Error
	return configs, err
}

func GetPelicanNotifyConfig() (*PelicanNotifyConfig, error) {
	config := &PelicanNotifyConfig{Id: PelicanNotifyConfigId}
	err := DB.First(config, "id = ?", PelicanNotifyConfigId).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &PelicanNotifyConfig{Id: PelicanNotifyConfigId}, nil
	}
	if err != nil {
		return nil, err
	}
	return config, nil
}

func SavePelicanNotifyConfig(adminIds []int, notifyTypes []string) error {
	idStrings := make([]string, 0, len(adminIds))
	for _, id := range adminIds {
		if id > 0 {
			idStrings = append(idStrings, strconv.Itoa(id))
		}
	}
	config := &PelicanNotifyConfig{
		Id:          PelicanNotifyConfigId,
		AdminIds:    strings.Join(idStrings, ","),
		NotifyTypes: strings.Join(notifyTypes, ","),
	}
	return DB.Save(config).Error
}

func ParsePelicanAdminIds(raw string) []int {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]int, 0, len(parts))
	for _, part := range parts {
		id, err := strconv.Atoi(strings.TrimSpace(part))
		if err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func ParsePelicanNotifyTypes(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	types := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		types = append(types, value)
	}
	return types
}

func GetAllChannelsForPelican() ([]*Channel, error) {
	var channels []*Channel
	err := DB.Omit("key").Order("id asc").Find(&channels).Error
	return channels, err
}

// GetChannelsByGroupForPelican returns every channel that belongs to the given
// group, including disabled ones so their old artwork can be shown as removed.
func GetChannelsByGroupForPelican(group string) ([]*Channel, error) {
	var channels []*Channel
	err := DB.Where(commonGroupCol+" LIKE ?", "%"+group+"%").Order("id asc").Find(&channels).Error
	if err != nil {
		return nil, err
	}
	filtered := make([]*Channel, 0, len(channels))
	for _, channel := range channels {
		for _, name := range channel.GetGroups() {
			if name == group {
				filtered = append(filtered, channel)
				break
			}
		}
	}
	return filtered, nil
}

// PelicanGroupHasChannels reports whether any channel currently belongs to the
// group, so the admin API can reject a mis-typed group name.
func PelicanGroupHasChannels(group string) (bool, error) {
	channels, err := GetAllChannelsForPelican()
	if err != nil {
		return false, err
	}
	for _, channel := range channels {
		for _, name := range channel.GetGroups() {
			if name == group {
				return true, nil
			}
		}
	}
	return false, nil
}

func DeletePelicanArtworksByChannel(channelId int) error {
	return DB.Where("channel_id = ?", channelId).Delete(&PelicanArtwork{}).Error
}

// MigrateLegacyPelicanConfig converts the old per-channel switches to group
// schedules once. Channels that had the test enabled keep testing and get the
// whole model list selected.
func MigrateLegacyPelicanConfig() error {
	var legacyChannels []*Channel
	if err := DB.Omit("key").Where("pelican_enabled = ?", true).Find(&legacyChannels).Error; err != nil {
		return err
	}
	if len(legacyChannels) == 0 {
		return nil
	}
	var groupCount int64
	if err := DB.Model(&PelicanGroupConfig{}).Count(&groupCount).Error; err != nil {
		return err
	}
	if groupCount > 0 {
		// Group schedules already exist; only backfill the model selection.
		for _, channel := range legacyChannels {
			updates := map[string]any{"pelican_enabled": false}
			if channel.PelicanModels == "" {
				updates["pelican_models"] = channel.Models
			}
			if err := DB.Model(&Channel{}).Where("id = ?", channel.Id).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	}
	now := time.Now().Unix()
	seen := make(map[string]struct{})
	for _, channel := range legacyChannels {
		updates := map[string]any{"pelican_enabled": false}
		if channel.PelicanModels == "" {
			updates["pelican_models"] = channel.Models
		}
		if err := DB.Model(&Channel{}).Where("id = ?", channel.Id).Updates(updates).Error; err != nil {
			return err
		}
		for _, group := range channel.GetGroups() {
			if group == "" {
				continue
			}
			if _, ok := seen[group]; ok {
				continue
			}
			seen[group] = struct{}{}
			err := DB.Create(&PelicanGroupConfig{
				Group:           group,
				Enabled:         true,
				IntervalMinutes: NormalizePelicanInterval(channel.PelicanIntervalMinutes),
				NextAt:          now,
			}).Error
			if err != nil {
				return err
			}
		}
	}
	return nil
}
