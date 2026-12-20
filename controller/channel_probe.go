package controller

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

type channelStatusConfigPayload struct {
	Enabled             bool              `json:"enabled"`
	MonitoredGroups     []string          `json:"monitored_groups"`
	MonitoredModels     map[string]string `json:"monitored_models"`
	PollIntervalMinutes int               `json:"poll_interval_minutes"`
}

type channelStatusProbePayload struct {
	Trigger string `json:"trigger,omitempty"`
}

func GetChannelStatusConfig(c *gin.Context) {
	setting := operation_setting.GetChannelStatusSetting()
	availableGroups, err := model.AvailableChannelGroups(c.Request.Context())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if availableGroups == nil {
		availableGroups = []string{}
	}
	availableModels := make(map[string][]string, len(availableGroups))
	for _, group := range availableGroups {
		models := model.ChatModelsForGroup(group)
		if models == nil {
			models = []string{}
		}
		availableModels[group] = models
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"enabled":                       setting.Enabled,
			"monitored_groups":              setting.MonitoredGroups,
			"monitored_models":              setting.MonitoredModels,
			"poll_interval_minutes":         setting.PollIntervalMinutes,
			"available_groups":              availableGroups,
			"available_models":              availableModels,
			"default_poll_interval_minutes": operation_setting.DefaultChannelStatusPollIntervalMinutes,
			"min_poll_interval_minutes":     operation_setting.MinChannelStatusPollIntervalMinutes,
			"max_poll_interval_minutes":     operation_setting.MaxChannelStatusPollIntervalMinutes,
		},
	})
}

func UpdateChannelStatusConfig(c *gin.Context) {
	var req channelStatusConfigPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := operation_setting.ValidateChannelStatusPollInterval(req.PollIntervalMinutes); err != nil {
		common.ApiError(c, common.NewMessage(err.Error()))
		return
	}

	oldSetting := operation_setting.GetChannelStatusSetting()
	newSetting := operation_setting.ChannelStatusSetting{
		Enabled:             req.Enabled,
		MonitoredGroups:     operation_setting.NormalizeMonitoredGroups(req.MonitoredGroups),
		PollIntervalMinutes: req.PollIntervalMinutes,
	}
	if newSetting.MonitoredGroups == nil {
		newSetting.MonitoredGroups = []string{}
	}
	newSetting.MonitoredModels = operation_setting.NormalizeMonitoredModels(req.MonitoredModels, newSetting.MonitoredGroups)
	for _, group := range newSetting.MonitoredGroups {
		if strings.TrimSpace(newSetting.MonitoredModels[group]) == "" {
			common.ApiError(c, common.NewMessage("Each monitored group must have a probe model selected"))
			return
		}
	}

	changed := oldSetting.Enabled != newSetting.Enabled ||
		oldSetting.PollIntervalMinutes != newSetting.PollIntervalMinutes ||
		!slices.Equal(oldSetting.MonitoredGroups, newSetting.MonitoredGroups) ||
		!maps.Equal(oldSetting.MonitoredModels, newSetting.MonitoredModels)
	if changed {
		groupsJSON, err := common.Marshal(newSetting.MonitoredGroups)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		modelsJSON, err := common.Marshal(newSetting.MonitoredModels)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		values := map[string]string{
			"channel_status_setting.enabled":               strconv.FormatBool(newSetting.Enabled),
			"channel_status_setting.monitored_groups":      string(groupsJSON),
			"channel_status_setting.monitored_models":      string(modelsJSON),
			"channel_status_setting.poll_interval_minutes": strconv.Itoa(newSetting.PollIntervalMinutes),
		}
		if err := model.UpdateOptionsBulk(values); err != nil {
			common.ApiError(c, err)
			return
		}
		oldJSON, err := common.Marshal(channelStatusConfigPayload{
			Enabled:             oldSetting.Enabled,
			MonitoredGroups:     oldSetting.MonitoredGroups,
			MonitoredModels:     oldSetting.MonitoredModels,
			PollIntervalMinutes: oldSetting.PollIntervalMinutes,
		})
		if err != nil {
			common.ApiError(c, err)
			return
		}
		newJSON, err := common.Marshal(channelStatusConfigPayload{
			Enabled:             newSetting.Enabled,
			MonitoredGroups:     newSetting.MonitoredGroups,
			MonitoredModels:     newSetting.MonitoredModels,
			PollIntervalMinutes: newSetting.PollIntervalMinutes,
		})
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if err := model.SaveChannelStatusConfigLog(&model.ChannelStatusConfigLog{
			OperatorId:   c.GetInt("id"),
			OperatorName: c.GetString("username"),
			OldValue:     string(oldJSON),
			NewValue:     string(newJSON),
		}); err != nil {
			common.SysError(common.LogText("failed to save channel status config log: %v", err))
		}
	}

	GetChannelStatusConfig(c)
}

func RunChannelStatusProbe(c *gin.Context) {
	setting := operation_setting.GetChannelStatusSetting()
	if len(setting.MonitoredGroups) == 0 {
		common.ApiError(c, common.NewMessage("No monitored groups configured"))
		return
	}
	task, created, err := service.EnqueueSystemTask(model.SystemTaskTypeChannelProbe, channelStatusProbePayload{
		Trigger: "manual",
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !created {
		msg := common.NewMessage("A channel status probe task is already running or queued. Cannot start this manual task")
		common.ApiErrorStatus(c, http.StatusConflict, msg, gin.H{"data": gin.H{
			"task_id": task.TaskID,
			"status":  task.Status,
			"type":    task.Type,
		}})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"task_id": task.TaskID,
			"status":  task.Status,
		},
	})
}

func GetChannelProbeLogs(c *gin.Context) {
	limit := 100
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	logs, err := model.ListChannelProbeLogs(c.Request.Context(), c.Query("group"), limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    logs,
	})
}

func GetChannelStatusConfigLogs(c *gin.Context) {
	limit := 100
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	logs, err := model.ListChannelStatusConfigLogs(c.Request.Context(), limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    logs,
	})
}
