package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// UpstreamRateChannelView is one monitored channel as the console shows it. It
// never carries a password, a token or a sealed value.
type UpstreamRateChannelView struct {
	ChannelId        int     `json:"channel_id"`
	ChannelName      string  `json:"channel_name"`
	Platform         string  `json:"platform"`
	BaseURL          string  `json:"base_url"`
	Account          string  `json:"account"`
	Enabled          bool    `json:"enabled"`
	MinChangePercent float64 `json:"min_change_percent"`
	HasCredential    bool    `json:"has_credential"`
	Status           string  `json:"status"`
	LastSuccessAt    *int64  `json:"last_success_at"`
	LastError        string  `json:"last_error"`
}

// UpstreamRateSettingsView is the stored configuration with the state of every
// monitored channel.
type UpstreamRateSettingsView struct {
	Enabled         bool                      `json:"enabled"`
	IntervalMinutes int                       `json:"interval_minutes"`
	WindowDays      int                       `json:"window_days"`
	Channels        []UpstreamRateChannelView `json:"channels"`
	Alert           UpstreamRateAlertSetting  `json:"alert"`
}

// UpstreamRateChangeView is one detected change of an upstream group
// multiplier. AvgDailyCost and DailyImpact are null when the impact could not
// be estimated.
type UpstreamRateChangeView struct {
	Id            int64    `json:"id"`
	ChannelId     int      `json:"channel_id"`
	ChannelName   string   `json:"channel_name"`
	GroupId       string   `json:"group_id"`
	GroupName     string   `json:"group_name"`
	OldMultiplier float64  `json:"old_multiplier"`
	NewMultiplier float64  `json:"new_multiplier"`
	DeltaPercent  float64  `json:"delta_percent"`
	DetectedAt    int64    `json:"detected_at"`
	AvgDailyCost  *float64 `json:"avg_daily_cost"`
	DailyImpact   *float64 `json:"daily_impact"`
	Notified      bool     `json:"notified"`
}

// UpstreamRateChangesView is one page of detected changes.
type UpstreamRateChangesView struct {
	Items []UpstreamRateChangeView `json:"items"`
	Total int64                    `json:"total"`
}

// UpstreamRateHistoryPoint is one observed multiplier of a group. A deleted
// point marks the moment the group vanished.
type UpstreamRateHistoryPoint struct {
	Multiplier float64 `json:"multiplier"`
	CreatedAt  int64   `json:"created_at"`
	Deleted    bool    `json:"deleted"`
}

// UpstreamRateHistoryView is the multiplier history of one group.
type UpstreamRateHistoryView struct {
	Items []UpstreamRateHistoryPoint `json:"items"`
}

// UpstreamRateMonitorResult summarizes one collection round.
type UpstreamRateMonitorResult struct {
	Channels  []UpstreamRateChannelView `json:"channels"`
	Succeeded int                       `json:"succeeded"`
	Failed    int                       `json:"failed"`
	Changes   int                       `json:"changes"`
	Notified  int                       `json:"notified"`
}

// ErrUpstreamRateParameter marks a request parameter the monitor rejects.
var ErrUpstreamRateParameter = errors.New("invalid upstream rate monitor parameter")

// GetUpstreamRateMonitorSettings returns the stored configuration together with
// the state of every monitored channel.
func GetUpstreamRateMonitorSettings() UpstreamRateSettingsView {
	settings := GetUpstreamRateSettings()
	return UpstreamRateSettingsView{
		Enabled:         settings.Enabled,
		IntervalMinutes: settings.IntervalMinutes,
		WindowDays:      settings.WindowDays,
		Channels:        buildUpstreamRateChannelViews(settings),
		Alert:           settings.Alert,
	}
}

// SaveUpstreamRateMonitorSettings stores the configuration and points every
// stored credential at the platform and address it now names, so the next login
// reaches the upstream the operator configured.
func SaveUpstreamRateMonitorSettings(settings UpstreamRateSettings) error {
	if err := SaveUpstreamRateSettings(settings); err != nil {
		return err
	}
	stored := GetUpstreamRateSettings()
	for _, setting := range stored.Channels {
		credential, err := model.GetUpstreamRateCredential(setting.ChannelId)
		if err != nil || credential == nil {
			continue
		}
		channel, err := model.GetChannelById(setting.ChannelId, false)
		if err != nil {
			continue
		}
		platform, baseURL := upstreamRateChannelDefaults(setting.ChannelId, channel)
		if platform == credential.Platform && baseURL == credential.BaseURL {
			continue
		}
		if err := model.UpdateUpstreamRateCredentialTarget(setting.ChannelId, platform, baseURL); err != nil {
			common.SysError(common.LogText("failed to point an upstream credential at its configured target: channel_id=%d error=%s", setting.ChannelId, err.Error()))
			continue
		}
		// A session opened against the previous address must not be reused.
		dropUpstreamRateSession(setting.ChannelId)
	}
	return nil
}

// RefreshUpstreamRateMonitor collects the upstream group rates of every enabled
// channel once. It never touches the scheduled task, so a manual refresh leaves
// the schedule alone. One failing channel never stops the others.
func RefreshUpstreamRateMonitor(ctx context.Context) (*UpstreamRateMonitorResult, error) {
	if err := upstreamRateSessionPreconditions(); err != nil {
		return nil, err
	}
	settings := GetUpstreamRateSettings()
	result := &UpstreamRateMonitorResult{}
	for _, setting := range settings.Channels {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !setting.Enabled {
			continue
		}
		changes, notified, err := collectUpstreamRateChannel(setting, settings)
		if errors.Is(err, errUpstreamRateRoundInProgress) {
			common.SysLog(common.LogText("upstream rate round skipped: channel_id=%d reason=another node is storing it", setting.ChannelId))
			continue
		}
		if err != nil {
			result.Failed++
			common.SysError(common.LogText("upstream rate collection failed: channel_id=%d error=%s", setting.ChannelId, maskUpstreamRateError(err.Error())))
			continue
		}
		result.Succeeded++
		result.Changes += changes
		result.Notified += notified
	}
	result.Channels = buildUpstreamRateChannelViews(settings)
	return result, nil
}

// collectUpstreamRateChannel reads one channel's upstream, stores what changed
// and alerts about it. It returns how many changes it recorded and how many of
// them were notified.
func collectUpstreamRateChannel(setting UpstreamRateChannelSetting, settings UpstreamRateSettings) (int, int, error) {
	credential, err := model.GetUpstreamRateCredential(setting.ChannelId)
	if err != nil {
		return 0, 0, err
	}
	if credential == nil || credential.PasswordCipher == "" {
		return 0, 0, fmt.Errorf("channel %d has no upstream credential", setting.ChannelId)
	}
	platform, baseURL, channelName, err := resolveUpstreamRateChannelTarget(setting, credential)
	if err != nil {
		return 0, 0, err
	}

	groups, complete, source, err := collectUpstreamGroupRates(setting.ChannelId, platform, baseURL)
	if err != nil {
		recordUpstreamRateFailure(credential, err)
		return 0, 0, err
	}
	if err := SetUpstreamRateCredentialStatus(setting.ChannelId, model.UpstreamRateStatusOK, ""); err != nil {
		common.SysError(common.LogText("failed to store the upstream rate credential state: channel_id=%d error=%s", setting.ChannelId, err.Error()))
	}

	changes, err := storeUpstreamRateRound(setting.ChannelId, platform, groups, complete, settings.WindowDays)
	if err != nil {
		return 0, 0, err
	}
	notified := 0
	for _, change := range changes {
		if !notifyUpstreamRateChange(change, channelName, baseURL, settings.Alert, setting.MinChangePercent) {
			continue
		}
		notified++
		if err := model.MarkUpstreamGroupRateChangeNotified(change); err != nil {
			common.SysError(common.LogText("failed to mark an upstream rate change as notified: channel_id=%d group_id=%s error=%s", change.ChannelId, change.GroupId, err.Error()))
		}
	}
	common.SysLog(common.LogText("upstream group rates collected: channel_id=%d platform=%s source=%s groups=%d complete=%t changes=%d",
		setting.ChannelId, platform, source, len(groups), complete, len(changes)))
	return len(changes), notified, nil
}

// resolveUpstreamRateChannelTarget resolves where a monitored channel's upstream
// is read from: the configuration first, then the stored credential, then the
// channel itself.
func resolveUpstreamRateChannelTarget(setting UpstreamRateChannelSetting, credential *model.UpstreamRateCredential) (string, string, string, error) {
	channel, err := model.GetChannelById(setting.ChannelId, false)
	if err != nil {
		return "", "", "", fmt.Errorf("channel %d cannot be read: %w", setting.ChannelId, err)
	}
	platform, baseURL := upstreamRateChannelDefaults(setting.ChannelId, channel)
	if platform == "" && credential != nil {
		platform = strings.TrimSpace(credential.Platform)
	}
	if baseURL == "" && credential != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(credential.BaseURL), "/")
	}
	if platform == "" {
		return "", "", "", fmt.Errorf("upstream platform of channel %d is not configured", setting.ChannelId)
	}
	if baseURL == "" {
		return "", "", "", fmt.Errorf("upstream base url of channel %d is not configured", setting.ChannelId)
	}
	return platform, baseURL, channel.Name, nil
}

// recordUpstreamRateFailure stores why a read failed. A rejected session or a
// lost permission is a state an operator must act on; anything else keeps the
// stored state and only records the masked error.
func recordUpstreamRateFailure(credential *model.UpstreamRateCredential, err error) {
	var status, message string
	switch {
	case errors.Is(err, ErrUpstreamRateUnauthorized), errors.Is(err, ErrUpstreamRateForbidden):
		status, message = model.UpstreamRateStatusNoPermission, "no permission to read the upstream group rates"
	case errors.Is(err, ErrUpstreamRateLoginFailed),
		errors.Is(err, ErrUpstreamRateVerificationRequired),
		errors.Is(err, common.ErrSecretBoxDecryptFailed),
		errors.Is(err, common.ErrSecretBoxKeyUnavailable):
		status, message = model.UpstreamRateStatusNeedReauth, maskUpstreamRateError(err.Error())
	default:
		current := credential.Status
		if current == "" {
			current = model.UpstreamRateStatusNeedReauth
		}
		if updateErr := model.UpdateUpstreamRateCredentialState(credential.ChannelId, current, maskUpstreamRateError(err.Error()), nil); updateErr != nil {
			common.SysError(common.LogText("failed to store an upstream rate error: channel_id=%d error=%s", credential.ChannelId, updateErr.Error()))
		}
		return
	}
	if statusErr := SetUpstreamRateCredentialStatus(credential.ChannelId, status, message); statusErr != nil {
		common.SysError(common.LogText("failed to store the upstream rate credential state: channel_id=%d error=%s", credential.ChannelId, statusErr.Error()))
	}
}

// buildUpstreamRateChannelViews returns every configured channel with the state
// of its stored credential.
func buildUpstreamRateChannelViews(settings UpstreamRateSettings) []UpstreamRateChannelView {
	channelIds := make([]int, 0, len(settings.Channels))
	for _, setting := range settings.Channels {
		channelIds = append(channelIds, setting.ChannelId)
	}
	names := make(map[int]string, len(channelIds))
	if channels, err := model.GetChannelsByIds(channelIds); err == nil {
		for _, channel := range channels {
			names[channel.Id] = channel.Name
		}
	} else {
		common.SysError(common.LogText("failed to read the monitored channel names: %s", err.Error()))
	}

	views := make([]UpstreamRateChannelView, 0, len(settings.Channels))
	for _, setting := range settings.Channels {
		credential := GetUpstreamRateCredentialStatus(setting.ChannelId)
		channel, err := model.GetChannelById(setting.ChannelId, false)
		if err != nil {
			channel = nil
		}
		platform, baseURL := upstreamRateChannelDefaults(setting.ChannelId, channel)
		account := setting.Account
		if credential.Account != "" {
			account = credential.Account
		}
		view := UpstreamRateChannelView{
			ChannelId:        setting.ChannelId,
			ChannelName:      names[setting.ChannelId],
			Platform:         platform,
			BaseURL:          baseURL,
			Account:          account,
			Enabled:          setting.Enabled,
			MinChangePercent: setting.MinChangePercent,
			HasCredential:    credential.HasCredential,
			Status:           upstreamRateChannelStatus(setting, credential),
			LastError:        credential.LastError,
		}
		if credential.LastSuccessAt > 0 {
			lastSuccessAt := credential.LastSuccessAt
			view.LastSuccessAt = &lastSuccessAt
		}
		views = append(views, view)
	}
	return views
}

// upstreamRateChannelStatus is the state the console shows: a channel that is
// not collected is disabled, and one without a usable credential needs one.
func upstreamRateChannelStatus(setting UpstreamRateChannelSetting, credential UpstreamRateCredentialStatus) string {
	if !setting.Enabled {
		return model.UpstreamRateStatusDisabled
	}
	if !credential.HasCredential || credential.Status == "" {
		return model.UpstreamRateStatusNeedReauth
	}
	return credential.Status
}

// ListUpstreamRateChanges returns one page of detected changes. startDate and
// endDate are inclusive YYYY-MM-DD days in the reconciliation timezone; an
// empty one leaves that side open.
func ListUpstreamRateChanges(channelId int, startDate string, endDate string, page int, pageSize int) (UpstreamRateChangesView, error) {
	view := UpstreamRateChangesView{Items: []UpstreamRateChangeView{}}
	startAt, endAt, err := upstreamRateDateRange(startDate, endDate)
	if err != nil {
		return view, err
	}
	page = max(page, 1)
	pageSize = min(max(pageSize, 1), 100)
	rows, total, err := model.ListUpstreamGroupRateChanges(channelId, startAt, endAt, (page-1)*pageSize, pageSize)
	if err != nil {
		return view, err
	}
	channelIds := make([]int, 0, len(rows))
	for _, row := range rows {
		channelIds = append(channelIds, row.ChannelId)
	}
	names := make(map[int]string, len(channelIds))
	if channels, err := model.GetChannelsByIds(channelIds); err == nil {
		for _, channel := range channels {
			names[channel.Id] = channel.Name
		}
	}
	for _, row := range rows {
		view.Items = append(view.Items, UpstreamRateChangeView{
			Id:            row.Id,
			ChannelId:     row.ChannelId,
			ChannelName:   names[row.ChannelId],
			GroupId:       row.GroupId,
			GroupName:     row.GroupName,
			OldMultiplier: row.OldMultiplier,
			NewMultiplier: row.NewMultiplier,
			DeltaPercent:  row.DeltaPercent,
			DetectedAt:    row.DetectedAt,
			AvgDailyCost:  row.AvgDailyCost,
			DailyImpact:   row.DailyImpact,
			Notified:      row.Notified,
		})
	}
	view.Total = total
	return view, nil
}

// GetUpstreamRateHistory returns every observed multiplier of one group, oldest
// first.
func GetUpstreamRateHistory(channelId int, groupId string) (UpstreamRateHistoryView, error) {
	view := UpstreamRateHistoryView{Items: []UpstreamRateHistoryPoint{}}
	rows, err := model.ListUpstreamGroupRateHistory(channelId, groupId)
	if err != nil {
		return view, err
	}
	for _, row := range rows {
		view.Items = append(view.Items, UpstreamRateHistoryPoint{
			Multiplier: row.Multiplier,
			CreatedAt:  row.FirstSeenAt,
			Deleted:    row.Deleted,
		})
	}
	return view, nil
}

func upstreamRateDateRange(startDate string, endDate string) (int64, int64, error) {
	location := GetReconcileLocation()
	var startAt, endAt int64
	if trimmed := strings.TrimSpace(startDate); trimmed != "" {
		start, err := time.ParseInLocation(reconcileTimeFormat, trimmed, location)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: invalid start_date %q", ErrUpstreamRateParameter, startDate)
		}
		startAt = start.Unix()
	}
	if trimmed := strings.TrimSpace(endDate); trimmed != "" {
		end, err := time.ParseInLocation(reconcileTimeFormat, trimmed, location)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: invalid end_date %q", ErrUpstreamRateParameter, endDate)
		}
		endAt = end.AddDate(0, 0, 1).Unix() - 1
	}
	if startAt > 0 && endAt > 0 && startAt > endAt {
		return 0, 0, fmt.Errorf("%w: start_date must not be after end_date", ErrUpstreamRateParameter)
	}
	return startAt, endAt, nil
}
