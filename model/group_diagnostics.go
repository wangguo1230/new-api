package model

import "context"

type GroupUsageChannel struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Status int    `json:"status"`
	Group  string `json:"group"`
}

type GroupUsageStats struct {
	Channels           []GroupUsageChannel
	UserCounts         map[string]int
	TokenCounts        map[string]int
	EnabledTokenCounts map[string]int
}

// GetGroupUsageStats collects the raw references to groups across channels,
// users and API tokens so administrators can inspect group configuration drift.
func GetGroupUsageStats(ctx context.Context) (*GroupUsageStats, error) {
	stats := &GroupUsageStats{
		Channels:           make([]GroupUsageChannel, 0),
		UserCounts:         make(map[string]int),
		TokenCounts:        make(map[string]int),
		EnabledTokenCounts: make(map[string]int),
	}

	var channelRows []struct {
		Id        int
		Name      string
		Status    int
		GroupName string
	}
	if err := DB.WithContext(ctx).Model(&Channel{}).
		Select("id, name, status, " + commonGroupCol + " AS group_name").
		Order("id").
		Find(&channelRows).Error; err != nil {
		return nil, err
	}
	for _, row := range channelRows {
		stats.Channels = append(stats.Channels, GroupUsageChannel{
			Id:     row.Id,
			Name:   row.Name,
			Status: row.Status,
			Group:  row.GroupName,
		})
	}

	var userRows []struct {
		GroupName string
		Count     int64
	}
	if err := DB.WithContext(ctx).Model(&User{}).
		Select(commonGroupCol + " AS group_name, COUNT(*) AS count").
		Group(commonGroupCol).
		Scan(&userRows).Error; err != nil {
		return nil, err
	}
	for _, row := range userRows {
		if row.GroupName == "" {
			continue
		}
		stats.UserCounts[row.GroupName] = int(row.Count)
	}

	var tokenRows []struct {
		GroupName    string
		Count        int64
		EnabledCount int64
	}
	if err := DB.WithContext(ctx).Model(&Token{}).
		Select(commonGroupCol + " AS group_name, COUNT(*) AS count, SUM(CASE WHEN status = 1 THEN 1 ELSE 0 END) AS enabled_count").
		Group(commonGroupCol).
		Scan(&tokenRows).Error; err != nil {
		return nil, err
	}
	for _, row := range tokenRows {
		if row.GroupName == "" {
			continue
		}
		stats.TokenCounts[row.GroupName] = int(row.Count)
		stats.EnabledTokenCounts[row.GroupName] = int(row.EnabledCount)
	}

	return stats, nil
}
