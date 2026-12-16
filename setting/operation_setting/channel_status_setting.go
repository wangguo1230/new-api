package operation_setting

import (
	"fmt"
	"strconv"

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
	Enabled             bool     `json:"enabled"`
	MonitoredGroups     []string `json:"monitored_groups"`
	PollIntervalMinutes int      `json:"poll_interval_minutes"`
}

var channelStatusSetting = ChannelStatusSetting{
	Enabled:             true,
	MonitoredGroups:     []string{},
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
	if setting.PollIntervalMinutes < MinChannelStatusPollIntervalMinutes || setting.PollIntervalMinutes > MaxChannelStatusPollIntervalMinutes {
		setting.PollIntervalMinutes = DefaultChannelStatusPollIntervalMinutes
	}
	return setting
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
