package controller

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

const (
	groupDiagnosticSeverityError   = "error"
	groupDiagnosticSeverityWarning = "warning"
	groupDiagnosticSeverityInfo    = "info"
)

const (
	groupDiagnosticActionConfigureRatio   = "configure_group_ratio"
	groupDiagnosticActionEditChannels     = "edit_channel_group"
	groupDiagnosticActionEnableSelectable = "enable_user_selectable"
	groupDiagnosticActionAddChannel       = "add_or_enable_channel"
	groupDiagnosticActionCleanup          = "cleanup_group"
	groupDiagnosticActionReview           = "review_group"
)

type groupDiagnosticChannel struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Status int    `json:"status"`
}

type groupDiagnosticIssue struct {
	Type     string `json:"type"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type groupDiagnosticItem struct {
	Name                string                   `json:"name"`
	InGroupRatio        bool                     `json:"in_group_ratio"`
	Ratio               *float64                 `json:"ratio,omitempty"`
	UserUsable          bool                     `json:"user_usable"`
	Internal            bool                     `json:"internal"`
	AutoGroup           bool                     `json:"auto_group"`
	Channels            []groupDiagnosticChannel `json:"channels"`
	TotalChannelCount   int                      `json:"total_channel_count"`
	EnabledChannelCount int                      `json:"enabled_channel_count"`
	UserCount           int                      `json:"user_count"`
	TokenCount          int                      `json:"token_count"`
	EnabledTokenCount   int                      `json:"enabled_token_count"`
	IssueTypes          []string                 `json:"issue_types"`
	Issues              []groupDiagnosticIssue   `json:"issues"`
	Actions             []string                 `json:"actions"`
}

type groupDiagnosticsSummary struct {
	TotalGroups   int `json:"total_groups"`
	ErrorGroups   int `json:"error_groups"`
	WarningGroups int `json:"warning_groups"`
	InfoGroups    int `json:"info_groups"`
	HealthyGroups int `json:"healthy_groups"`
}

type groupDiagnosticsResult struct {
	GeneratedAt int64                   `json:"generated_at"`
	Summary     groupDiagnosticsSummary `json:"summary"`
	Groups      []groupDiagnosticItem   `json:"groups"`
}

type groupDiagnosticsInputs struct {
	GroupRatios         map[string]float64
	UserUsableGroups    map[string]string
	GroupGroupRatios    map[string]map[string]float64
	SpecialUsableGroups map[string]map[string]string
	AutoGroups          []string
	Usage               *model.GroupUsageStats
}

func GetGroupDiagnostics(c *gin.Context) {
	usage, err := model.GetGroupUsageStats(c.Request.Context())
	if err != nil {
		common.ApiError(c, err)
		return
	}

	groupSetting := ratio_setting.GetGroupRatioSetting()
	groupGroupRatios := map[string]map[string]float64{}
	if groupSetting.GroupGroupRatio != nil {
		groupGroupRatios = groupSetting.GroupGroupRatio.ReadAll()
	}
	specialUsableGroups := map[string]map[string]string{}
	if groupSetting.GroupSpecialUsableGroup != nil {
		specialUsableGroups = groupSetting.GroupSpecialUsableGroup.ReadAll()
	}

	result := buildGroupDiagnostics(groupDiagnosticsInputs{
		GroupRatios:         ratio_setting.GetGroupRatioCopy(),
		UserUsableGroups:    setting.GetUserUsableGroupsCopy(),
		GroupGroupRatios:    groupGroupRatios,
		SpecialUsableGroups: specialUsableGroups,
		AutoGroups:          setting.GetAutoGroups(),
		Usage:               usage,
	})

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    result,
	})
}

func buildGroupDiagnostics(inputs groupDiagnosticsInputs) groupDiagnosticsResult {
	if inputs.Usage == nil {
		inputs.Usage = &model.GroupUsageStats{}
	}

	specialGroups := make(map[string]bool)
	for userGroup, ratios := range inputs.GroupGroupRatios {
		specialGroups[userGroup] = true
		for group := range ratios {
			specialGroups[group] = true
		}
	}
	for _, groups := range inputs.SpecialUsableGroups {
		for rawName := range groups {
			name := rawName
			if strings.HasPrefix(name, "-:") || strings.HasPrefix(name, "+:") {
				name = name[2:]
			}
			if name != "" {
				specialGroups[name] = true
			}
		}
	}

	autoGroupSet := make(map[string]bool)
	for _, group := range inputs.AutoGroups {
		if group != "" {
			autoGroupSet[group] = true
		}
	}

	channelsByGroup := make(map[string][]model.GroupUsageChannel)
	for _, channel := range inputs.Usage.Channels {
		for _, group := range splitDiagnosticGroups(channel.Group) {
			channelsByGroup[group] = append(channelsByGroup[group], channel)
		}
	}

	groupNames := make(map[string]struct{})
	addGroupName := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || name == "auto" {
			return
		}
		groupNames[name] = struct{}{}
	}
	for name := range inputs.GroupRatios {
		addGroupName(name)
	}
	for name := range inputs.UserUsableGroups {
		addGroupName(name)
	}
	for name := range inputs.GroupGroupRatios {
		addGroupName(name)
	}
	for name := range inputs.Usage.UserCounts {
		addGroupName(name)
	}
	for name := range inputs.Usage.TokenCounts {
		addGroupName(name)
	}
	for name := range channelsByGroup {
		addGroupName(name)
	}
	for _, group := range inputs.AutoGroups {
		addGroupName(group)
	}

	groups := make([]groupDiagnosticItem, 0, len(groupNames))
	summary := groupDiagnosticsSummary{}
	for name := range groupNames {
		ratio, inRatio := inputs.GroupRatios[name]
		_, userUsable := inputs.UserUsableGroups[name]
		internal := specialGroups[name]
		autoGroup := autoGroupSet[name]

		channels := channelsByGroup[name]
		diagnosticChannels := make([]groupDiagnosticChannel, 0, len(channels))
		enabledChannels := 0
		for _, channel := range channels {
			diagnosticChannels = append(diagnosticChannels, groupDiagnosticChannel{
				Id:     channel.Id,
				Name:   channel.Name,
				Status: channel.Status,
			})
			if channel.Status == common.ChannelStatusEnabled {
				enabledChannels++
			}
		}
		sort.Slice(diagnosticChannels, func(i, j int) bool {
			if diagnosticChannels[i].Status == common.ChannelStatusEnabled && diagnosticChannels[j].Status != common.ChannelStatusEnabled {
				return true
			}
			if diagnosticChannels[i].Status != common.ChannelStatusEnabled && diagnosticChannels[j].Status == common.ChannelStatusEnabled {
				return false
			}
			return diagnosticChannels[i].Id < diagnosticChannels[j].Id
		})

		item := groupDiagnosticItem{
			Name:                name,
			InGroupRatio:        inRatio,
			UserUsable:          userUsable,
			Internal:            internal,
			AutoGroup:           autoGroup,
			Channels:            diagnosticChannels,
			TotalChannelCount:   len(channels),
			EnabledChannelCount: enabledChannels,
			UserCount:           inputs.Usage.UserCounts[name],
			TokenCount:          inputs.Usage.TokenCounts[name],
			EnabledTokenCount:   inputs.Usage.EnabledTokenCounts[name],
			IssueTypes:          make([]string, 0),
			Issues:              make([]groupDiagnosticIssue, 0),
			Actions:             make([]string, 0),
		}
		if inRatio {
			ratioValue := ratio
			item.Ratio = &ratioValue
		}

		addIssue := func(issueType, severity, message string) {
			item.IssueTypes = append(item.IssueTypes, issueType)
			item.Issues = append(item.Issues, groupDiagnosticIssue{
				Type:     issueType,
				Severity: severity,
				Message:  message,
			})
		}
		addAction := func(action string) {
			for _, existing := range item.Actions {
				if existing == action {
					return
				}
			}
			item.Actions = append(item.Actions, action)
		}

		if enabledChannels > 0 && !inRatio {
			addIssue(
				"channel_group_not_configured",
				groupDiagnosticSeverityError,
				"Enabled channels use this group, but it is not configured in group pricing.",
			)
			addAction(groupDiagnosticActionConfigureRatio)
			addAction(groupDiagnosticActionEditChannels)
		}

		if inRatio && !userUsable && !internal {
			addIssue(
				"group_not_user_selectable",
				groupDiagnosticSeverityWarning,
				"This group has a ratio but is not enabled for user selection.",
			)
			addAction(groupDiagnosticActionEnableSelectable)
		}

		if userUsable && !inRatio {
			addIssue(
				"config_usable_missing_ratio",
				groupDiagnosticSeverityWarning,
				"This group is marked user-selectable but has no ratio configured.",
			)
			addAction(groupDiagnosticActionConfigureRatio)
		}

		if inRatio && userUsable && enabledChannels == 0 {
			addIssue(
				"user_selectable_no_enabled_channel",
				groupDiagnosticSeverityWarning,
				"Users can select this group, but no enabled channel is serving it.",
			)
			addAction(groupDiagnosticActionAddChannel)
		}

		if item.EnabledTokenCount > 0 && (!inRatio || !userUsable) && !internal {
			addIssue(
				"tokens_in_unusable_group",
				groupDiagnosticSeverityWarning,
				"Enabled API keys still reference this group, but it is not usable.",
			)
			addAction(groupDiagnosticActionReview)
		}

		if autoGroup && (!inRatio || !userUsable) {
			addIssue(
				"auto_group_unusable",
				groupDiagnosticSeverityWarning,
				"This group is listed in AutoGroups but is not usable by users.",
			)
			addAction(groupDiagnosticActionReview)
		}

		if item.UserCount == 0 && item.TokenCount == 0 {
			addIssue(
				"no_linked_users_or_tokens",
				groupDiagnosticSeverityInfo,
				"No users or API keys are linked to this group.",
			)
			if item.TotalChannelCount == 0 && !internal && !autoGroup {
				addAction(groupDiagnosticActionCleanup)
			} else {
				addAction(groupDiagnosticActionReview)
			}
		}

		hasError := false
		hasWarning := false
		hasInfo := false
		for _, issue := range item.Issues {
			switch issue.Severity {
			case groupDiagnosticSeverityError:
				hasError = true
			case groupDiagnosticSeverityWarning:
				hasWarning = true
			default:
				hasInfo = true
			}
		}
		switch {
		case hasError:
			summary.ErrorGroups++
		case hasWarning:
			summary.WarningGroups++
		case hasInfo:
			summary.InfoGroups++
		default:
			summary.HealthyGroups++
		}

		groups = append(groups, item)
	}

	sort.Slice(groups, func(i, j int) bool {
		leftRank := groupDiagnosticRank(groups[i])
		rightRank := groupDiagnosticRank(groups[j])
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		return groups[i].Name < groups[j].Name
	})

	summary.TotalGroups = len(groups)
	return groupDiagnosticsResult{
		GeneratedAt: time.Now().Unix(),
		Summary:     summary,
		Groups:      groups,
	}
}

func groupDiagnosticRank(item groupDiagnosticItem) int {
	rank := 3
	for _, issue := range item.Issues {
		switch issue.Severity {
		case groupDiagnosticSeverityError:
			return 0
		case groupDiagnosticSeverityWarning:
			if rank > 1 {
				rank = 1
			}
		case groupDiagnosticSeverityInfo:
			if rank > 2 {
				rank = 2
			}
		}
	}
	return rank
}

func splitDiagnosticGroups(group string) []string {
	parts := strings.Split(group, ",")
	groups := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		groups = append(groups, name)
	}
	return groups
}
