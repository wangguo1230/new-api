package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func findDiagnosticGroup(t *testing.T, result groupDiagnosticsResult, name string) groupDiagnosticItem {
	t.Helper()
	for _, group := range result.Groups {
		if group.Name == name {
			return group
		}
	}
	require.FailNowf(t, "group not found", "group %q not found in diagnostics result", name)
	return groupDiagnosticItem{}
}

func issueTypesOf(group groupDiagnosticItem) []string {
	return group.IssueTypes
}

func TestBuildGroupDiagnostics(t *testing.T) {
	result := buildGroupDiagnostics(groupDiagnosticsInputs{
		GroupRatios: map[string]float64{
			"normal":       1,
			"unselectable": 2,
			"nochannel":    1.5,
			"ghost":        1,
		},
		UserUsableGroups: map[string]string{
			"normal":    "Normal",
			"nochannel": "No channel",
			"phantom":   "Phantom",
		},
		GroupGroupRatios: map[string]map[string]float64{
			"proxy": {"normal": 0.2},
		},
		AutoGroups: []string{"normal"},
		Usage: &model.GroupUsageStats{
			Channels: []model.GroupUsageChannel{
				{Id: 1, Name: "legacy-on", Status: common.ChannelStatusEnabled, Group: "legacy, normal"},
				{Id: 2, Name: "legacy-off", Status: common.ChannelStatusManuallyDisabled, Group: " legacy "},
			},
			UserCounts: map[string]int{
				"normal": 3,
			},
			TokenCounts: map[string]int{
				"normal":  2,
				"phantom": 1,
			},
			EnabledTokenCounts: map[string]int{
				"normal":  1,
				"phantom": 1,
			},
		},
	})

	legacy := findDiagnosticGroup(t, result, "legacy")
	assert.True(t, legacy.InGroupRatio == false)
	assert.Equal(t, 2, legacy.TotalChannelCount)
	assert.Equal(t, 1, legacy.EnabledChannelCount)
	assert.Contains(t, issueTypesOf(legacy), "channel_group_not_configured")
	assert.Contains(t, legacy.Actions, groupDiagnosticActionConfigureRatio)
	require.Len(t, legacy.Channels, 2)
	assert.Equal(t, 1, legacy.Channels[0].Id)
	assert.Equal(t, 2, legacy.Channels[1].Id)

	unselectable := findDiagnosticGroup(t, result, "unselectable")
	assert.Contains(t, issueTypesOf(unselectable), "group_not_user_selectable")
	assert.Contains(t, issueTypesOf(unselectable), "no_linked_users_or_tokens")

	nochannel := findDiagnosticGroup(t, result, "nochannel")
	assert.Contains(t, issueTypesOf(nochannel), "user_selectable_no_enabled_channel")

	phantom := findDiagnosticGroup(t, result, "phantom")
	assert.Contains(t, issueTypesOf(phantom), "config_usable_missing_ratio")
	assert.Contains(t, issueTypesOf(phantom), "tokens_in_unusable_group")

	proxy := findDiagnosticGroup(t, result, "proxy")
	assert.True(t, proxy.Internal)
	assert.NotContains(t, issueTypesOf(proxy), "group_not_user_selectable")

	ghost := findDiagnosticGroup(t, result, "ghost")
	assert.Contains(t, issueTypesOf(ghost), "no_linked_users_or_tokens")
	assert.Contains(t, ghost.Actions, groupDiagnosticActionCleanup)

	normal := findDiagnosticGroup(t, result, "normal")
	assert.Empty(t, normal.Issues)
	assert.True(t, normal.AutoGroup)

	assert.Equal(t, len(result.Groups), result.Summary.TotalGroups)
	assert.Equal(t, 1, result.Summary.ErrorGroups)
}
