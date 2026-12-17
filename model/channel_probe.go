package model

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

const channelProbeRetention = 30 * 24 * time.Hour

const ChannelProbeStatusHealthy = "healthy"
const ChannelProbeStatusDegraded = "degraded"
const ChannelProbeStatusUnhealthy = "unhealthy"
const ChannelProbeStatusUnknown = "unknown"

// ChannelProbeLog stores one group-level probe result: the configured group,
// the API key used, the cheapest model chosen for that group and its latency.
type ChannelProbeLog struct {
	Id               int64  `json:"id" gorm:"primaryKey"`
	CreatedAt        int64  `json:"created_at" gorm:"not null;index"`
	GroupName        string `json:"group" gorm:"type:varchar(128);not null;index"`
	TokenId          int    `json:"token_id"`
	TokenName        string `json:"token_name" gorm:"type:varchar(128)"`
	ApiKey           string `json:"api_key" gorm:"type:varchar(128)"`
	Model            string `json:"model" gorm:"type:varchar(128)"`
	Success          bool   `json:"success" gorm:"not null"`
	StatusCode       int    `json:"status_code"`
	LatencyMs        int64  `json:"latency_ms" gorm:"not null"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	TotalTokens      int    `json:"total_tokens"`
	ErrorMessage     string `json:"error_message" gorm:"type:text"`
	AttemptCount     int    `json:"attempt_count"`
	Fallback         bool   `json:"fallback"`
	FailedAttempts   string `json:"failed_attempts" gorm:"type:text"`
	Trigger          string `json:"trigger" gorm:"type:varchar(32)"`
}

// ChannelStatusConfigLog records every change made to the channel status
// configuration so admins can trace who changed what and when.
type ChannelStatusConfigLog struct {
	Id           int64  `json:"id" gorm:"primaryKey"`
	CreatedAt    int64  `json:"created_at" gorm:"not null;index"`
	OperatorId   int    `json:"operator_id"`
	OperatorName string `json:"operator_name" gorm:"type:varchar(128)"`
	OldValue     string `json:"old_value" gorm:"type:text"`
	NewValue     string `json:"new_value" gorm:"type:text"`
}

func SaveChannelProbeLog(log *ChannelProbeLog) error {
	if log.CreatedAt == 0 {
		log.CreatedAt = time.Now().Unix()
	}
	if err := DB.Create(log).Error; err != nil {
		return err
	}
	cutoff := time.Now().Add(-channelProbeRetention).Unix()
	if err := DB.Where("created_at < ?", cutoff).Delete(&ChannelProbeLog{}).Error; err != nil {
		common.SysError(common.LogText("failed to prune channel probe logs: %v", err))
	}
	return nil
}

func SaveChannelStatusConfigLog(log *ChannelStatusConfigLog) error {
	if log.CreatedAt == 0 {
		log.CreatedAt = time.Now().Unix()
	}
	return DB.Create(log).Error
}

func ListChannelProbeLogs(ctx context.Context, group string, limit int) ([]ChannelProbeLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := DB.WithContext(ctx).Model(&ChannelProbeLog{}).Order("created_at DESC, id DESC").Limit(limit)
	if group != "" {
		query = query.Where("group_name = ?", group)
	}
	logs := make([]ChannelProbeLog, 0)
	if err := query.Find(&logs).Error; err != nil {
		return nil, err
	}
	return logs, nil
}

func ListChannelStatusConfigLogs(ctx context.Context, limit int) ([]ChannelStatusConfigLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	logs := make([]ChannelStatusConfigLog, 0)
	if err := DB.WithContext(ctx).Model(&ChannelStatusConfigLog{}).Order("created_at DESC, id DESC").Limit(limit).Find(&logs).Error; err != nil {
		return nil, err
	}
	return logs, nil
}

// PublicGroupStatusSample is one recent probe result shown on the status page.
type PublicGroupStatusSample struct {
	Succeeded bool  `json:"succeeded"`
	LatencyMs int64 `json:"latency_ms"`
	CreatedAt int64 `json:"created_at"`
}

type PublicGroupStatus struct {
	Group        string                    `json:"group"`
	Status       string                    `json:"status"`
	LatencyMs    *int64                    `json:"latency_ms"`
	Availability *float64                  `json:"availability"`
	LastProbedAt int64                     `json:"last_probed_at"`
	History      []PublicGroupStatusSample `json:"history"`
}

// MonitoredChannelStatusGroups returns the groups configured for probing.
func MonitoredChannelStatusGroups() []string {
	return operation_setting.GetChannelStatusSetting().MonitoredGroups
}

// PublicGroupStatuses builds the flat group status list from probe logs.
func PublicGroupStatuses(ctx context.Context, now time.Time, days int) ([]PublicGroupStatus, error) {
	days = NormalizeChannelStatusDays(days)
	window := time.Duration(days) * 24 * time.Hour
	start := now.Add(-window).Unix()
	end := now.Unix()
	groups := MonitoredChannelStatusGroups()
	out := make([]PublicGroupStatus, 0, len(groups))
	db := DB.WithContext(ctx)
	for _, group := range groups {
		item := PublicGroupStatus{
			Group:   group,
			Status:  ChannelProbeStatusUnknown,
			History: []PublicGroupStatusSample{},
		}
		var latest ChannelProbeLog
		err := db.Where("group_name = ? AND created_at BETWEEN ? AND ?", group, start, end).
			Order("created_at DESC, id DESC").Limit(1).Find(&latest).Error
		if err != nil {
			return nil, err
		}
		if latest.Id == 0 {
			out = append(out, item)
			continue
		}
		item.LastProbedAt = latest.CreatedAt
		latency := latest.LatencyMs
		item.LatencyMs = &latency
		if !latest.Success {
			item.Status = ChannelProbeStatusUnhealthy
		} else if latest.LatencyMs > 3000 {
			item.Status = ChannelProbeStatusDegraded
		} else {
			item.Status = ChannelProbeStatusHealthy
		}
		var total int64
		if err := db.Model(&ChannelProbeLog{}).Where("group_name = ? AND created_at BETWEEN ? AND ?", group, start, end).Count(&total).Error; err != nil {
			return nil, err
		}
		var passed int64
		if err := db.Model(&ChannelProbeLog{}).Where("group_name = ? AND created_at BETWEEN ? AND ? AND success = ?", group, start, end, true).Count(&passed).Error; err != nil {
			return nil, err
		}
		if total > 0 {
			pct := 100 * float64(passed) / float64(total)
			item.Availability = &pct
		}
		var logs []ChannelProbeLog
		err = db.Select("id", "success", "latency_ms", "created_at").
			Where("group_name = ? AND created_at BETWEEN ? AND ?", group, start, end).
			Order("created_at DESC, id DESC").Limit(60).Find(&logs).Error
		if err != nil {
			return nil, err
		}
		history := make([]PublicGroupStatusSample, 0, len(logs))
		for i := len(logs) - 1; i >= 0; i-- {
			history = append(history, PublicGroupStatusSample{
				Succeeded: logs[i].Success,
				LatencyMs: logs[i].LatencyMs,
				CreatedAt: logs[i].CreatedAt,
			})
		}
		item.History = history
		out = append(out, item)
	}
	return out, nil
}

// splitProbeGroupMatches reports whether the token can call models in group.
func tokenGroupMatches(token *Token, group string, userGroup lookupUserGroup) (bool, error) {
	if token.Group == "auto" {
		autoGroups, err := token.GetAutoGroups()
		if err != nil {
			return false, err
		}
		return slices.Contains(autoGroups, group), nil
	}
	tokenGroup := token.Group
	if tokenGroup == "" {
		if userGroup == nil {
			return false, nil
		}
		var err error
		tokenGroup, err = userGroup(token.UserId)
		if err != nil {
			return false, err
		}
	}
	return tokenGroup == group, nil
}

type lookupUserGroup func(userId int) (string, error)

func loadUserGroupLookup() lookupUserGroup {
	cache := map[int]string{}
	return func(userId int) (string, error) {
		if group, ok := cache[userId]; ok {
			return group, nil
		}
		var user User
		if err := DB.Select("id", "group").Where("id = ?", userId).First(&user).Error; err != nil {
			return "", err
		}
		cache[userId] = user.Group
		return user.Group, nil
	}
}

// FindProbeTokenForGroup finds an enabled API key (token) that belongs to the
// group and is allowed to call the model.
func FindProbeTokenForGroup(group string, modelName string) (*Token, error) {
	var tokens []Token
	if err := DB.Where("status = ?", common.TokenStatusEnabled).Order("id ASC").Find(&tokens).Error; err != nil {
		return nil, err
	}
	userGroup := loadUserGroupLookup()
	now := time.Now().Unix()
	bestScore := -1
	var best *Token
	for i := range tokens {
		token := &tokens[i]
		if token.ExpiredTime != -1 && token.ExpiredTime < now {
			continue
		}
		if !token.UnlimitedQuota && token.RemainQuota <= 0 {
			continue
		}
		if token.IsModelLimitsEnabled() && modelName != "" && !token.GetModelLimitsMap()[modelName] {
			continue
		}
		matched, err := tokenGroupMatches(token, group, userGroup)
		if err != nil || !matched {
			continue
		}
		score := 0
		if token.Group == group {
			score += 4
		}
		if token.UnlimitedQuota {
			score += 2
		}
		if len(token.GetIpLimits()) == 0 {
			score += 2
		}
		if score > bestScore {
			bestScore = score
			best = token
		}
	}
	if best == nil {
		return nil, errors.New("no api key available for group")
	}
	return best, nil
}

// CheapestModelsForGroup returns the group's chat-capable models sorted by
// price ascending, so the probe can try the cheapest usable one first.
func CheapestModelsForGroup(group string) []string {
	groupModels := GetGroupEnabledModels(group)
	if len(groupModels) == 0 {
		return nil
	}
	enabled := make(map[string]struct{}, len(groupModels))
	for _, name := range groupModels {
		enabled[name] = struct{}{}
	}
	type candidate struct {
		name   string
		cost   float64
		priced bool
	}
	type pricedInfo struct {
		cost   float64
		chat   bool
		priced bool
	}
	infoByModel := map[string]pricedInfo{}
	for _, p := range GetPricing() {
		if _, ok := enabled[p.ModelName]; !ok {
			continue
		}
		if !slices.Contains(p.EnableGroup, group) {
			continue
		}
		info := pricedInfo{chat: pricingSupportsChat(p)}
		if info.chat {
			if p.QuotaType == 1 {
				info.cost = p.ModelPrice
			} else {
				info.cost = p.ModelRatio
			}
			if info.cost > 0 {
				info.priced = true
			}
		}
		infoByModel[p.ModelName] = info
	}
	candidates := make([]candidate, 0, len(groupModels))
	for _, name := range groupModels {
		info, ok := infoByModel[name]
		if !ok {
			// No pricing entry: only consider obviously chat-like models.
			if looksLikeChatModel(name) {
				candidates = append(candidates, candidate{name: name})
			}
			continue
		}
		if !info.chat {
			continue
		}
		candidates = append(candidates, candidate{name: name, cost: info.cost, priced: info.priced})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priced != candidates[j].priced {
			return candidates[i].priced
		}
		if candidates[i].priced && candidates[i].cost != candidates[j].cost {
			return candidates[i].cost < candidates[j].cost
		}
		return candidates[i].name < candidates[j].name
	})
	result := make([]string, 0, len(candidates))
	for _, c := range candidates {
		result = append(result, c.name)
	}
	return result
}

func pricingSupportsChat(p Pricing) bool {
	if !looksLikeChatModel(p.ModelName) {
		return false
	}
	if len(p.SupportedEndpointTypes) == 0 {
		return true
	}
	return slices.Contains(p.SupportedEndpointTypes, constant.EndpointTypeOpenAI)
}

func looksLikeChatModel(name string) bool {
	lower := strings.ToLower(name)
	excluded := []string{
		"embed", "image", "dall", "flux", "tts", "whisper", "audio", "video",
		"sora", "veo", "kling", "suno", "midjourney", "rerank", "moderation",
		"realtime", "transcribe", "speech", "music", "stable-diffusion",
	}
	for _, keyword := range excluded {
		if strings.Contains(lower, keyword) {
			return false
		}
	}
	return true
}
