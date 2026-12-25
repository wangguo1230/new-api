package service

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	// upstreamRateSettingsOptionKey stores the monitor configuration in the
	// options table, so every node reads the same value.
	upstreamRateSettingsOptionKey = "upstream_rate_monitor.settings"

	defaultUpstreamRateIntervalMinutes     = 10
	defaultUpstreamRateWindowDays          = 7
	defaultUpstreamRateAlertCooldownMinute = 360

	maxUpstreamRateIntervalMinutes = 24 * 60
	maxUpstreamRateWindowDays      = 90
	maxUpstreamRateCooldownMinutes = 7 * 24 * 60
)

// UpstreamRateChannelSetting is one monitored channel: which upstream it points
// at and whether the collector may query it.
type UpstreamRateChannelSetting struct {
	ChannelId        int     `json:"channel_id"`
	Platform         string  `json:"platform"`
	BaseURL          string  `json:"base_url"`
	Account          string  `json:"account"`
	Enabled          bool    `json:"enabled"`
	MinChangePercent float64 `json:"min_change_percent"`
}

// UpstreamRateAlertSetting controls the change notifications. CooldownMinutes
// is per channel and group.
type UpstreamRateAlertSetting struct {
	Enabled         bool `json:"enabled"`
	CooldownMinutes int  `json:"cooldown_minutes"`
}

// UpstreamRateSettings is the stored monitor configuration.
type UpstreamRateSettings struct {
	Enabled         bool                         `json:"enabled"`
	IntervalMinutes int                          `json:"interval_minutes"`
	WindowDays      int                          `json:"window_days"`
	Channels        []UpstreamRateChannelSetting `json:"channels"`
	Alert           UpstreamRateAlertSetting     `json:"alert"`
}

// GetUpstreamRateSettings reads the stored configuration. An unset or broken
// option yields the defaults, so a bad value never stops the collector.
func GetUpstreamRateSettings() UpstreamRateSettings {
	defaults := UpstreamRateSettings{
		IntervalMinutes: defaultUpstreamRateIntervalMinutes,
		WindowDays:      defaultUpstreamRateWindowDays,
		Alert: UpstreamRateAlertSetting{
			CooldownMinutes: defaultUpstreamRateAlertCooldownMinute,
		},
	}
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[upstreamRateSettingsOptionKey])
	common.OptionMapRWMutex.RUnlock()
	if raw == "" {
		return defaults
	}
	var stored UpstreamRateSettings
	if err := common.UnmarshalJsonStr(raw, &stored); err != nil {
		common.SysError(common.LogText("invalid upstream rate monitor settings: %s", err.Error()))
		return defaults
	}
	return normalizeUpstreamRateSettings(stored)
}

// SaveUpstreamRateSettings stores the configuration for every node.
func SaveUpstreamRateSettings(settings UpstreamRateSettings) error {
	if err := validateUpstreamRateSettings(settings); err != nil {
		return err
	}
	encoded, err := common.Marshal(normalizeUpstreamRateSettings(settings))
	if err != nil {
		return err
	}
	return model.UpdateOption(upstreamRateSettingsOptionKey, string(encoded))
}

// UpstreamRateKeyAvailable reports whether credentials can be sealed and
// opened. Without the master key the whole feature stays off.
func UpstreamRateKeyAvailable() bool {
	return common.SecretBoxKeyAvailable()
}

func validateUpstreamRateSettings(settings UpstreamRateSettings) error {
	if settings.IntervalMinutes < 0 || settings.IntervalMinutes > maxUpstreamRateIntervalMinutes {
		return fmt.Errorf("interval_minutes must be between 0 and %d", maxUpstreamRateIntervalMinutes)
	}
	if settings.WindowDays < 0 || settings.WindowDays > maxUpstreamRateWindowDays {
		return fmt.Errorf("window_days must be between 0 and %d", maxUpstreamRateWindowDays)
	}
	if settings.Alert.CooldownMinutes < 0 || settings.Alert.CooldownMinutes > maxUpstreamRateCooldownMinutes {
		return fmt.Errorf("alert cooldown_minutes must be between 0 and %d", maxUpstreamRateCooldownMinutes)
	}
	seen := make(map[int]struct{}, len(settings.Channels))
	for _, channel := range settings.Channels {
		if channel.ChannelId <= 0 {
			return errors.New("channel_id must be positive")
		}
		minChange := channel.MinChangePercent
		if math.IsNaN(minChange) || math.IsInf(minChange, 0) || minChange < 0 {
			return fmt.Errorf("channel %d min_change_percent must be a non-negative number", channel.ChannelId)
		}
		if _, exists := seen[channel.ChannelId]; exists {
			return fmt.Errorf("channel %d is listed twice", channel.ChannelId)
		}
		seen[channel.ChannelId] = struct{}{}
		switch strings.TrimSpace(channel.Platform) {
		case "", ReconcileUpstreamSub2API, ReconcileUpstreamNewAPI:
		default:
			return fmt.Errorf("unknown upstream platform %q of channel %d", channel.Platform, channel.ChannelId)
		}
	}
	return nil
}

func normalizeUpstreamRateSettings(settings UpstreamRateSettings) UpstreamRateSettings {
	if settings.IntervalMinutes <= 0 {
		settings.IntervalMinutes = defaultUpstreamRateIntervalMinutes
	}
	if settings.WindowDays <= 0 {
		settings.WindowDays = defaultUpstreamRateWindowDays
	}
	if settings.Alert.CooldownMinutes <= 0 {
		settings.Alert.CooldownMinutes = defaultUpstreamRateAlertCooldownMinute
	}
	channels := make([]UpstreamRateChannelSetting, 0, len(settings.Channels))
	seen := make(map[int]struct{}, len(settings.Channels))
	for _, channel := range settings.Channels {
		if channel.ChannelId <= 0 {
			continue
		}
		if _, exists := seen[channel.ChannelId]; exists {
			continue
		}
		seen[channel.ChannelId] = struct{}{}
		channel.Platform = strings.TrimSpace(channel.Platform)
		channel.BaseURL = strings.TrimRight(strings.TrimSpace(channel.BaseURL), "/")
		channel.Account = strings.TrimSpace(channel.Account)
		channels = append(channels, channel)
	}
	settings.Channels = channels
	return settings
}
