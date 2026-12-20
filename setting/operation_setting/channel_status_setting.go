package operation_setting

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	DefaultChannelStatusPollIntervalMinutes = 5
	MinChannelStatusPollIntervalMinutes     = 1
	MaxChannelStatusPollIntervalMinutes     = 1440
)

// ChannelStatusSetting controls the group-level probing that feeds the channel
// status dashboard.
type ChannelStatusSetting struct {
	Enabled             bool              `json:"enabled"`
	MonitoredGroups     []string          `json:"monitored_groups"`
	MonitoredModels     map[string]string `json:"monitored_models"`
	PollIntervalMinutes int               `json:"poll_interval_minutes"`
}

var channelStatusSetting = ChannelStatusSetting{
	Enabled:             true,
	MonitoredGroups:     []string{},
	MonitoredModels:     map[string]string{},
	PollIntervalMinutes: DefaultChannelStatusPollIntervalMinutes,
}

func init() {
	config.GlobalConfig.Register("channel_status_setting", &channelStatusSetting)
}

// GetChannelStatusSetting returns a normalized copy of the current setting.
func GetChannelStatusSetting() ChannelStatusSetting {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	setting := channelStatusSetting
	setting.MonitoredGroups = NormalizeMonitoredGroups(setting.MonitoredGroups)
	setting.MonitoredModels = NormalizeMonitoredModels(setting.MonitoredModels, setting.MonitoredGroups)
	if setting.PollIntervalMinutes < MinChannelStatusPollIntervalMinutes || setting.PollIntervalMinutes > MaxChannelStatusPollIntervalMinutes {
		setting.PollIntervalMinutes = DefaultChannelStatusPollIntervalMinutes
	}
	return setting
}

// NormalizeMonitoredModels trims group/model names and drops entries for groups
// that are not monitored. It always returns a non-nil map.
func NormalizeMonitoredModels(models map[string]string, groups []string) map[string]string {
	allowed := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		allowed[group] = struct{}{}
	}
	normalized := make(map[string]string, len(models))
	for group, modelName := range models {
		group = strings.TrimSpace(group)
		modelName = strings.TrimSpace(modelName)
		if group == "" || modelName == "" {
			continue
		}
		if _, ok := allowed[group]; !ok {
			continue
		}
		normalized[group] = modelName
	}
	return normalized
}

// ParseMonitoredModelsValue parses the JSON object stored in the option table.
func ParseMonitoredModelsValue(value string) (map[string]string, error) {
	if value == "" {
		return map[string]string{}, nil
	}
	var models map[string]string
	if err := common.UnmarshalJsonStr(value, &models); err != nil {
		return nil, err
	}
	normalized := make(map[string]string, len(models))
	for group, modelName := range models {
		group = strings.TrimSpace(group)
		modelName = strings.TrimSpace(modelName)
		if group != "" && modelName != "" {
			normalized[group] = modelName
		}
	}
	return normalized, nil
}

// ParseMonitoredGroupsValue parses the JSON array stored in the option table.
func ParseMonitoredGroupsValue(value string) ([]string, error) {
	if value == "" {
		return []string{}, nil
	}
	var groups []string
	if err := common.UnmarshalJsonStr(value, &groups); err != nil {
		return nil, err
	}
	return NormalizeMonitoredGroups(groups), nil
}

// ValidateChannelStatusPollInterval checks the configured polling cadence.
func ValidateChannelStatusPollInterval(minutes int) error {
	if minutes < MinChannelStatusPollIntervalMinutes || minutes > MaxChannelStatusPollIntervalMinutes {
		return fmt.Errorf("poll interval minutes must be between %d and %d", MinChannelStatusPollIntervalMinutes, MaxChannelStatusPollIntervalMinutes)
	}
	return nil
}

// ValidateChannelStatusPollIntervalValue validates the option string value.
func ValidateChannelStatusPollIntervalValue(value string) error {
	minutes, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("poll interval minutes must be an integer")
	}
	return ValidateChannelStatusPollInterval(minutes)
}
