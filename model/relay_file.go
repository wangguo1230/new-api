package model

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"gorm.io/gorm"
)

var fileChannelTypes = []int{constant.ChannelTypeOpenAI, constant.ChannelTypeSub2API, constant.ChannelTypeNewAPI}

func (channel *Channel) ValidateFileUploadGroups(fixed []string) error {
	if len(fixed) == 0 {
		return nil
	}
	if !slices.Contains(fileChannelTypes, channel.Type) {
		return common.NewMessage("This channel type does not support file uploads.")
	}
	groups := channel.GetGroups()
	if channel.Group == "" {
		groups = []string{"default"}
	}
	for _, group := range fixed {
		if strings.TrimSpace(group) == "" || !slices.Contains(groups, group) {
			return common.NewMessage("Fixed upload groups must belong to this channel.")
		}
	}
	return nil
}

// RelayFile holds only the upstream file descriptor and its routing information.
// An upstream project may be shared by many unrelated gateway tokens.
type RelayFile struct {
	ID             int
	TokenID        int `gorm:"uniqueIndex:idx_relay_file_owner;index:idx_relay_file_list"`
	UserID         int
	FileID         string `gorm:"type:varchar(128);uniqueIndex:idx_relay_file_owner"`
	GroupName      string `gorm:"type:varchar(64)"`
	ChannelID      int
	CredentialHash string `gorm:"type:varchar(64)"`
	CreatedAt      int64  `gorm:"autoCreateTime:false;index:idx_relay_file_list"`
	ExpiresAt      int64  `gorm:"index"`
	Purpose        string `gorm:"type:varchar(64)"`
	Metadata       string `gorm:"type:text"`
}

var fileIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func ValidRelayFileID(id string) bool {
	return id != "retrieve" && fileIDPattern.MatchString(id)
}

type RelayFileScope struct {
	UserID, TokenID, ChannelID int
	Groups                     []string
}

func (s RelayFileScope) active(ctx context.Context) *gorm.DB {
	q := DB.WithContext(ctx).Model(&RelayFile{}).
		Where("user_id = ? AND token_id = ? AND group_name IN ?", s.UserID, s.TokenID, s.Groups).
		Where("(expires_at = 0 OR expires_at > ?)", time.Now().Unix())
	if s.ChannelID != 0 {
		q = q.Where("channel_id = ?", s.ChannelID)
	}
	return q
}

// Find checks the exact IDs as well as the SQL results because database
// collations can be case insensitive. All IDs must belong to this token.
func (s RelayFileScope) Find(ctx context.Context, ids map[string]bool) ([]RelayFile, error) {
	names := make([]string, 0, len(ids))
	for id := range ids {
		if !ValidRelayFileID(id) {
			return nil, gorm.ErrRecordNotFound
		}
		names = append(names, id)
	}
	var rows []RelayFile
	if err := s.active(ctx).Omit("metadata").Where("file_id IN ?", names).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != len(names) {
		return nil, gorm.ErrRecordNotFound
	}
	for _, row := range rows {
		if !ids[row.FileID] || !slices.Contains(s.Groups, row.GroupName) {
			return nil, gorm.ErrRecordNotFound
		}
	}
	return rows, nil
}

func DeleteExpiredRelayFiles(now int64) error {
	return DB.Where("expires_at > 0 AND expires_at <= ?", now).Delete(&RelayFile{}).Error
}

func (s RelayFileScope) List(ctx context.Context, after, purpose string, ascending bool, limit int) ([]RelayFile, error) {
	q := s.active(ctx)
	if purpose != "" {
		q = q.Where("purpose = ?", purpose)
	}
	if after != "" {
		cursor, err := s.Find(ctx, map[string]bool{after: true})
		if err != nil {
			return nil, err
		}
		row := cursor[0]
		if ascending {
			q = q.Where("(created_at > ? OR (created_at = ? AND id > ?))", row.CreatedAt, row.CreatedAt, row.ID)
		} else {
			q = q.Where("(created_at < ? OR (created_at = ? AND id < ?))", row.CreatedAt, row.CreatedAt, row.ID)
		}
	}
	if ascending {
		q = q.Order("created_at ASC, id ASC")
	} else {
		q = q.Order("created_at DESC, id DESC")
	}
	var rows []RelayFile
	err := q.Limit(limit + 1).Find(&rows).Error
	return rows, err
}
