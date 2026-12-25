package controller

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// RegisterScheduledSystemTasks wires the periodic channel test, balance update,
// upstream model update, async task polling (Midjourney / Suno / video) and
// task history cleanup jobs into the system task framework so a DB lease
// dedups execution across multiple master instances and each run is recorded
// as one task row. Call this before service.StartSystemTaskRunner.
func RegisterScheduledSystemTasks() {
	service.RegisterSystemTaskHandler(channelTestHandler{})
	service.RegisterSystemTaskHandler(pelicanTestHandler{})
	service.RegisterSystemTaskHandler(channelStatusProbeHandler{})
	service.RegisterSystemTaskHandler(channelBalanceHandler{})
	service.RegisterSystemTaskHandler(channelReconcileHandler{})
	service.RegisterSystemTaskHandler(upstreamRateMonitorHandler{})
	service.RegisterSystemTaskHandler(modelUpdateHandler{})
	service.RegisterSystemTaskHandler(midjourneyPollHandler{})
	service.RegisterSystemTaskHandler(asyncTaskPollHandler{})
	service.RegisterSystemTaskHandler(systemTaskCleanupHandler{})
}

// systemTaskCleanupHandler deletes, once a day, the finished system tasks
// older than the configured retention.
type systemTaskCleanupHandler struct{}

func (systemTaskCleanupHandler) Type() string { return model.SystemTaskTypeCleanup }

func (systemTaskCleanupHandler) Enabled() bool { return true }

func (systemTaskCleanupHandler) Interval() time.Duration { return 24 * time.Hour }

func (systemTaskCleanupHandler) NewPayload() any { return nil }

func (systemTaskCleanupHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	days := max(operation_setting.GetSystemTaskSetting().RetentionDays, 1)
	deleted, err := model.DeleteFinishedSystemTasks(ctx, common.GetTimestamp()-int64(days)*24*60*60)
	status := model.SystemTaskStatusSucceeded
	if err != nil {
		status = model.SystemTaskStatusFailed
	}
	finishSystemTaskHandler(task, runnerID, status, map[string]int64{"deleted_count": deleted}, err)
}

// pelicanTestHandler runs the pelican artwork test for user groups whose
// schedule is on and whose own period has elapsed. The per-type system task lock
// keeps one run at a time across nodes; each group also has a process lock so a
// manual trigger and this pass never test the same group at once.
type pelicanTestHandler struct{}

func (pelicanTestHandler) Type() string { return model.SystemTaskTypePelicanTest }

func (pelicanTestHandler) Enabled() bool { return model.HasPelicanEnabledGroups() }

func (pelicanTestHandler) Interval() time.Duration { return time.Minute }

func (pelicanTestHandler) NewPayload() any { return nil }

func (pelicanTestHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	summary, err := runPelicanDueGroups(ctx, service.NewSystemTaskProgressReporter(task, runnerID))
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, summary, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

// channelTestHandler runs the scheduled "test all channels" job. Enablement and
// cadence still come from the monitor settings; only the execution path moved
// into the system task runner.
type channelTestHandler struct{}

func (channelTestHandler) Type() string { return model.SystemTaskTypeChannelTest }

func (channelTestHandler) Enabled() bool {
	return operation_setting.GetMonitorSetting().AutoTestChannelEnabled
}

func (channelTestHandler) Interval() time.Duration {
	minutes := operation_setting.GetMonitorSetting().AutoTestChannelMinutes
	if minutes <= 0 {
		minutes = 10
	}
	return time.Duration(minutes * float64(time.Minute))
}

func (channelTestHandler) NewPayload() any { return nil }

// channelTestTaskPayload controls one channel_test run. A nil/empty payload is a
// scheduled run, which uses the configured monitor ChannelTestMode and does not
// notify. A manual "test all channels" trigger sets Mode=scheduled_all and
// Notify=true to reproduce the legacy manual behavior (test every channel and
// notify root on completion).
type channelTestTaskPayload struct {
	Mode   string `json:"mode,omitempty"`
	Notify bool   `json:"notify,omitempty"`
}

func (channelTestHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	payload := channelTestTaskPayload{}
	if err := task.DecodePayload(&payload); err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil, err)
		return
	}
	summary, err := runChannelTestTask(ctx, payload.Mode, payload.Notify, service.NewSystemTaskProgressReporter(task, runnerID))
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

// channelBalanceHandler runs an update of all balances, queued by an
// administrator or every CHANNEL_UPDATE_FREQUENCY minutes when that is set.
// Its progress is the task's state, so every node can show it.
type channelBalanceHandler struct{}

func (channelBalanceHandler) Type() string { return model.SystemTaskTypeChannelBalance }

func (channelBalanceHandler) Enabled() bool {
	return common.GetEnvOrDefault("CHANNEL_UPDATE_FREQUENCY", 0) > 0
}

func (channelBalanceHandler) Interval() time.Duration {
	return time.Duration(common.GetEnvOrDefault("CHANNEL_UPDATE_FREQUENCY", 0)) * time.Minute
}

func (channelBalanceHandler) NewPayload() any { return nil }

func (channelBalanceHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	summary, err := updateAllChannelsBalance(ctx, service.NewSystemTaskProgressReporter(task, runnerID))
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, summary, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

// channelReconcileHandler captures upstream usage snapshots for the channel
// reconciliation view and then prunes snapshots past the retention window.
type channelReconcileHandler struct{}

func (channelReconcileHandler) Type() string { return model.SystemTaskTypeChannelReconcile }

func (channelReconcileHandler) Enabled() bool { return true }

func (channelReconcileHandler) Interval() time.Duration {
	// The base cadence runs during the day; around midnight it tightens so the
	// counter reading still lands within reconcileDayBoundaryTolerance.
	return service.ChannelReconcileCurrentInterval()
}

func (channelReconcileHandler) NewPayload() any { return nil }

func (channelReconcileHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	result, err := service.CaptureChannelReconcileSnapshots(ctx)
	if err == nil {
		if _, cleanupErr := service.CleanupChannelReconcileSnapshots(400); cleanupErr != nil {
			common.SysLog(common.LogText("channel reconcile snapshot cleanup failed: %v", cleanupErr))
		}
		if _, ledgerErr := service.RefreshTodayChannelReconcileDaily(); ledgerErr != nil {
			common.SysLog(common.LogText("channel reconcile daily ledger refresh failed: %v", ledgerErr))
		}
		// Close the books of the previous day once midnight passed, so a day
		// is never left unfinalized when the ledger simply stopped refreshing.
		if settled, settleErr := service.SettleYesterdayChannelReconcileDaily(); settleErr != nil {
			common.SysLog(common.LogText("channel reconcile yesterday ledger settle failed: %v", settleErr))
		} else if settled {
			common.SysLog(common.LogText("channel reconcile yesterday ledger settled"))
		}
	}
	status := model.SystemTaskStatusSucceeded
	if err != nil {
		status = model.SystemTaskStatusFailed
	}
	finishSystemTaskHandler(task, runnerID, status, result, err)
}

// upstreamRateMonitorHandler collects the upstream group rates of the monitored
// channels. Monitoring pauses without Redis or without the credential key: the
// sessions are shared through Redis, so no node may read an upstream unlocked.
type upstreamRateMonitorHandler struct{}

func (upstreamRateMonitorHandler) Type() string { return model.SystemTaskTypeUpstreamRateMonitor }

func (upstreamRateMonitorHandler) Enabled() bool {
	return service.GetUpstreamRateSettings().Enabled &&
		service.UpstreamRateKeyAvailable() &&
		common.RedisEnabled && common.RDB != nil
}

func (upstreamRateMonitorHandler) Interval() time.Duration {
	return time.Duration(service.GetUpstreamRateSettings().IntervalMinutes) * time.Minute
}

func (upstreamRateMonitorHandler) NewPayload() any { return nil }

func (upstreamRateMonitorHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	result, err := service.RefreshUpstreamRateMonitor(ctx)
	status := model.SystemTaskStatusSucceeded
	if err != nil {
		status = model.SystemTaskStatusFailed
	}
	finishSystemTaskHandler(task, runnerID, status, result, err)
}

// modelUpdateHandler runs the scheduled upstream model update detection job.
type modelUpdateHandler struct{}

func (modelUpdateHandler) Type() string { return model.SystemTaskTypeModelUpdate }

func (modelUpdateHandler) Enabled() bool {
	return common.GetEnvOrDefaultBool("CHANNEL_UPSTREAM_MODEL_UPDATE_TASK_ENABLED", true)
}

func (modelUpdateHandler) Interval() time.Duration {
	intervalMinutes := common.GetEnvOrDefault(
		"CHANNEL_UPSTREAM_MODEL_UPDATE_TASK_INTERVAL_MINUTES",
		channelUpstreamModelUpdateTaskDefaultIntervalMinutes,
	)
	if intervalMinutes < 1 {
		intervalMinutes = channelUpstreamModelUpdateTaskDefaultIntervalMinutes
	}
	return time.Duration(intervalMinutes) * time.Minute
}

func (modelUpdateHandler) NewPayload() any { return nil }

// modelUpdateTaskPayload controls one model_update run. A scheduled run
// (Manual=false) respects the per-channel minimum check interval and may
// auto-apply detected models when a channel has auto-sync enabled. A manual
// "detect all" trigger sets Manual=true to reproduce the legacy detect-all
// semantics: force a re-check regardless of the interval and never auto-apply,
// so the admin reviews and applies changes explicitly.
type modelUpdateTaskPayload struct {
	Manual bool `json:"manual,omitempty"`
}

func (modelUpdateHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	payload := modelUpdateTaskPayload{}
	if err := task.DecodePayload(&payload); err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil, err)
		return
	}
	summary := runChannelUpstreamModelUpdateTaskOnce(ctx, payload.Manual, !payload.Manual, service.NewSystemTaskProgressReporter(task, runnerID))
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

// midjourneyPollHandler runs one Midjourney polling pass per scheduled run.
// Enabled() folds the "are there unfinished tasks?" check into enablement so the
// scheduler creates no row when the system is idle; only when at least one
// Midjourney task is in progress does a row get scheduled.
type midjourneyPollHandler struct{}

func (midjourneyPollHandler) Type() string { return model.SystemTaskTypeMidjourneyPoll }

func (midjourneyPollHandler) Enabled() bool {
	return constant.UpdateTask && model.HasUnfinishedMidjourneyTasks()
}

func (midjourneyPollHandler) Interval() time.Duration { return 15 * time.Second }

func (midjourneyPollHandler) NewPayload() any { return nil }

func (midjourneyPollHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	summary := runMidjourneyTaskUpdateOnce(ctx, service.NewSystemTaskProgressReporter(task, runnerID))
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

// asyncTaskPollHandler runs one async-task (Suno/video) polling pass per
// scheduled run. Like midjourneyPollHandler, Enabled() folds in the unfinished
// task existence check so an idle system schedules no rows.
type asyncTaskPollHandler struct{}

func (asyncTaskPollHandler) Type() string { return model.SystemTaskTypeAsyncTaskPoll }

func (asyncTaskPollHandler) Enabled() bool {
	return constant.UpdateTask && model.HasUnfinishedSyncTasks()
}

func (asyncTaskPollHandler) Interval() time.Duration { return 15 * time.Second }

func (asyncTaskPollHandler) NewPayload() any { return nil }

func (asyncTaskPollHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	summary := service.RunTaskPollingOnce(ctx, service.NewSystemTaskProgressReporter(task, runnerID))
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

// channelStatusProbeHandler probes every monitored group on the configured
// polling interval. Enablement and cadence come from channel_status_setting.
type channelStatusProbeHandler struct{}

func (channelStatusProbeHandler) Type() string { return model.SystemTaskTypeChannelProbe }

func (channelStatusProbeHandler) Enabled() bool {
	setting := operation_setting.GetChannelStatusSetting()
	return setting.Enabled && len(setting.MonitoredGroups) > 0
}

func (channelStatusProbeHandler) Interval() time.Duration {
	minutes := operation_setting.GetChannelStatusSetting().PollIntervalMinutes
	if minutes <= 0 {
		minutes = operation_setting.DefaultChannelStatusPollIntervalMinutes
	}
	return time.Duration(minutes) * time.Minute
}

func (channelStatusProbeHandler) NewPayload() any { return nil }

type channelStatusProbeTaskPayload struct {
	Trigger string `json:"trigger,omitempty"`
}

func (channelStatusProbeHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	payload := channelStatusProbeTaskPayload{}
	if err := task.DecodePayload(&payload); err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil, err)
		return
	}
	trigger := payload.Trigger
	if trigger == "" {
		trigger = "scheduled"
	}
	summary, err := service.RunChannelProbe(ctx, trigger)
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, summary, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
}

func finishSystemTaskHandler(task *model.SystemTask, runnerID string, status model.SystemTaskStatus, result any, runErr error) {
	errorMessage := ""
	if runErr != nil {
		errorMessage = runErr.Error()
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, status, result, errorMessage); err != nil {
		common.SysLog(common.LogText("system task %s failed to persist result: %v", task.TaskID, err))
	}
}
