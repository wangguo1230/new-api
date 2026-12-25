package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"gorm.io/gorm"
)

const (
	upstreamRateSnapshotLockPrefix  = "urmon:lock:snapshot:"
	upstreamRateAlertCooldownPrefix = "urmon:alert-cooldown:"
	upstreamRateSnapshotLockTTL     = 30 * time.Second
)

// errUpstreamRateRoundInProgress means another node is storing the snapshots
// of this channel right now, so this round leaves them alone.
var errUpstreamRateRoundInProgress = errors.New("another node is storing the upstream rates of this channel")

// upstreamRateSnapshotWrite is one snapshot row a round wants to store.
// restart tells whether an already stored row of the same observation starts a
// new observation window or only refreshes the moment it was last seen.
type upstreamRateSnapshotWrite struct {
	row     model.UpstreamGroupRateSnapshot
	restart bool
}

// planUpstreamRateRound compares the observed multipliers with the stored
// snapshots of a channel. A group that appeared or vanished is not a price
// change, and an unchanged multiplier only refreshes the moment it was last
// seen, so neither the snapshot table nor the change table grows while nothing
// moves.
func planUpstreamRateRound(channelId int, platform string, groups []UpstreamGroupRate, complete bool, stored []*model.UpstreamGroupRateSnapshot, now int64, windowDays int) ([]upstreamRateSnapshotWrite, []*model.UpstreamGroupRateChange) {
	current := make(map[string]*model.UpstreamGroupRateSnapshot, len(stored))
	latestSeen := make(map[string]int64, len(stored))
	order := make([]string, 0, len(stored))
	for _, row := range stored {
		if _, seen := current[row.GroupId]; !seen {
			order = append(order, row.GroupId)
		}
		current[row.GroupId] = row
		latestSeen[row.GroupId] = max(latestSeen[row.GroupId], row.LastSeenAt)
	}

	writes := make([]upstreamRateSnapshotWrite, 0, len(groups))
	changes := make([]*model.UpstreamGroupRateChange, 0)
	observed := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		observed[group.GroupId] = struct{}{}
		at := upstreamRateObservationAt(now, latestSeen[group.GroupId])
		previous, known := current[group.GroupId]
		if known && !previous.Deleted && previous.Multiplier == group.Multiplier {
			writes = append(writes, upstreamRateSnapshotWrite{
				row: model.UpstreamGroupRateSnapshot{
					ChannelId:  channelId,
					GroupId:    group.GroupId,
					GroupName:  group.GroupName,
					Platform:   platform,
					Multiplier: group.Multiplier,
					LastSeenAt: at,
				},
			})
			continue
		}
		writes = append(writes, upstreamRateSnapshotWrite{
			row: model.UpstreamGroupRateSnapshot{
				ChannelId:   channelId,
				GroupId:     group.GroupId,
				GroupName:   group.GroupName,
				Platform:    platform,
				Multiplier:  group.Multiplier,
				FirstSeenAt: at,
				LastSeenAt:  at,
			},
			restart: true,
		})
		// A group that was never seen, one that came back and one whose old
		// multiplier cannot express a percentage are not price changes.
		if !known || previous.Deleted || previous.Multiplier <= 0 {
			continue
		}
		change := &model.UpstreamGroupRateChange{
			ChannelId:     channelId,
			GroupId:       group.GroupId,
			GroupName:     group.GroupName,
			OldMultiplier: previous.Multiplier,
			NewMultiplier: group.Multiplier,
			DeltaPercent:  (group.Multiplier/previous.Multiplier - 1) * 100,
			DetectedAt:    at,
		}
		change.AvgDailyCost, change.DailyImpact = estimateUpstreamRateImpact(channelId, previous.Multiplier, group.Multiplier, windowDays)
		changes = append(changes, change)
	}
	if !complete {
		return writes, changes
	}
	for _, groupId := range order {
		previous := current[groupId]
		if previous.Deleted {
			continue
		}
		if _, ok := observed[groupId]; ok {
			continue
		}
		at := upstreamRateObservationAt(now, latestSeen[groupId])
		writes = append(writes, upstreamRateSnapshotWrite{
			row: model.UpstreamGroupRateSnapshot{
				ChannelId:   channelId,
				GroupId:     groupId,
				GroupName:   previous.GroupName,
				Platform:    platform,
				Multiplier:  previous.Multiplier,
				Deleted:     true,
				FirstSeenAt: at,
				LastSeenAt:  at,
			},
			restart: true,
		})
	}
	return writes, changes
}

// upstreamRateObservationAt keeps the observation moment of a group newer than
// every row already stored for it, so the newest row of a group stays
// unambiguous when two rounds land in the same second.
func upstreamRateObservationAt(now int64, latestSeen int64) int64 {
	return max(now, latestSeen+1)
}

// applyUpstreamRateRound stores the planned snapshots and changes in one
// transaction, so a snapshot never lands without the change it belongs to. The
// unique indexes keep a row another node already wrote from being duplicated.
func applyUpstreamRateRound(writes []upstreamRateSnapshotWrite, changes []*model.UpstreamGroupRateChange) error {
	return model.DB.Transaction(func(tx *gorm.DB) error {
		for _, write := range writes {
			row := write.row
			existing, err := model.FindUpstreamGroupRateSnapshot(tx, row.ChannelId, row.GroupId, row.Multiplier, row.Deleted)
			if err != nil {
				return err
			}
			if existing == nil {
				if row.FirstSeenAt == 0 {
					row.FirstSeenAt = row.LastSeenAt
				}
				if err := model.CreateUpstreamGroupRateSnapshot(tx, &row); err != nil {
					return err
				}
				continue
			}
			if write.restart {
				if err := model.RestartUpstreamGroupRateSnapshot(tx, existing.Id, row.GroupName, row.LastSeenAt); err != nil {
					return err
				}
				continue
			}
			if err := model.RefreshUpstreamGroupRateSnapshotSeen(tx, existing.Id, row.GroupName, row.LastSeenAt); err != nil {
				return err
			}
		}
		for _, change := range changes {
			if err := model.CreateUpstreamGroupRateChange(tx, change); err != nil {
				return err
			}
		}
		return nil
	})
}

// storeUpstreamRateRound writes one collection round of a channel. A Redis lock
// keeps two nodes from writing the same channel at once, and the unique indexes
// back it up.
func storeUpstreamRateRound(channelId int, platform string, groups []UpstreamGroupRate, complete bool, windowDays int) ([]*model.UpstreamGroupRateChange, error) {
	owner := common.GetRandomString(16)
	acquired, err := common.RDB.SetNX(context.Background(), upstreamRateSnapshotLockKey(channelId), owner, upstreamRateSnapshotLockTTL).Result()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstreamRateRedisUnavailable, err)
	}
	if !acquired {
		return nil, errUpstreamRateRoundInProgress
	}
	defer func() {
		_ = common.RDB.Eval(context.Background(), upstreamRateUnlockScript, []string{upstreamRateSnapshotLockKey(channelId)}, owner).Err()
	}()

	stored, err := model.ListUpstreamGroupRateSnapshots(channelId)
	if err != nil {
		return nil, err
	}
	writes, changes := planUpstreamRateRound(channelId, platform, groups, complete, stored, common.GetTimestamp(), windowDays)
	if err := applyUpstreamRateRound(writes, changes); err != nil {
		return nil, err
	}
	return changes, nil
}

func upstreamRateSnapshotLockKey(channelId int) string {
	return upstreamRateSnapshotLockPrefix + strconv.Itoa(channelId)
}

// estimateUpstreamRateImpact estimates what a multiplier change costs per day.
// The monitor has no map from an upstream group to local consumption, so the
// estimate is per channel: the channel's local consumption of the window in
// USD, spread over the window days and scaled by the channel's upstream unit
// rate. Both values stay nil when the window holds no consumption or the old
// multiplier cannot express a percentage, so an unestimated change is never
// read as a zero impact.
func estimateUpstreamRateImpact(channelId int, oldMultiplier float64, newMultiplier float64, windowDays int) (*float64, *float64) {
	if windowDays <= 0 || oldMultiplier <= 0 {
		return nil, nil
	}
	end := common.GetTimestamp()
	quotaByChannel, err := model.SumUsedQuotaByChannelRange(end-int64(windowDays)*24*60*60, end)
	if err != nil {
		common.SysError(common.LogText("failed to read local consumption of an upstream rate change: channel_id=%d error=%s", channelId, err.Error()))
		return nil, nil
	}
	quota, ok := quotaByChannel[channelId]
	if !ok || quota <= 0 {
		return nil, nil
	}
	avgDailyCost := float64(quota) / common.QuotaPerUnit / float64(windowDays) * ReconcileUpstreamUnitRate(channelId)
	dailyImpact := avgDailyCost * (newMultiplier/oldMultiplier - 1)
	return &avgDailyCost, &dailyImpact
}

// notifyUpstreamRateChange alerts the administrators who enabled upstream rate
// change notices. A change smaller than minChangePercent is left unnotified.
// Redis must be available: its cooldown keeps two nodes from alerting the same
// change twice, so without it nothing is sent.
func notifyUpstreamRateChange(change *model.UpstreamGroupRateChange, channelName string, site string, alert UpstreamRateAlertSetting, minChangePercent float64) bool {
	if !alert.Enabled {
		return false
	}
	if minChangePercent > 0 && math.Abs(change.DeltaPercent) < minChangePercent {
		return false
	}
	if !common.RedisEnabled || common.RDB == nil {
		return false
	}
	cooldown := time.Duration(max(alert.CooldownMinutes, 1)) * time.Minute
	acquired, err := common.RDB.SetNX(context.Background(), upstreamRateAlertCooldownKey(change.ChannelId, change.GroupId), "1", cooldown).Result()
	if err != nil || !acquired {
		return false
	}
	return notifyAdmins(dto.NotifyTypeUpstreamRateChange, func(_ int, setting dto.UserSetting) bool {
		return setting.UpstreamRateChangeNotifyEnabled
	}, func(lang string) (string, string) {
		return renderUpstreamRateChange(lang, change, channelName, site)
	}) > 0
}

func upstreamRateAlertCooldownKey(channelId int, groupId string) string {
	return upstreamRateAlertCooldownPrefix + strconv.Itoa(channelId) + ":" + groupId
}

func renderUpstreamRateChange(lang string, change *model.UpstreamGroupRateChange, channelName string, site string) (string, string) {
	impact := i18n.Translate(lang, i18n.MsgUpstreamRateChangeCannotEstimate)
	if change.DailyImpact != nil {
		impact = fmt.Sprintf("%+.2f USD", *change.DailyImpact)
	}
	subject := i18n.Translate(lang, i18n.MsgUpstreamRateChangeSubject, map[string]any{"Channel": channelName})
	content := i18n.Translate(lang, i18n.MsgUpstreamRateChangeContent, map[string]any{
		"Channel":   channelName,
		"ChannelId": change.ChannelId,
		"Site":      site,
		"Group":     change.GroupName,
		"GroupId":   change.GroupId,
		"Old":       formatUpstreamRateMultiplier(change.OldMultiplier),
		"New":       formatUpstreamRateMultiplier(change.NewMultiplier),
		"Delta":     fmt.Sprintf("%+.2f%%", change.DeltaPercent),
		"Impact":    impact,
	})
	return subject, content
}

// formatUpstreamRateMultiplier keeps every decimal an upstream price carries,
// so a small change stays visible in a notice.
func formatUpstreamRateMultiplier(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
