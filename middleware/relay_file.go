package middleware

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const fileTargetKey = "relay_file_target"

type FileTarget struct {
	Channel        *model.Channel
	Group          string
	Key            string
	KeyIndex       int
	CredentialHash string
	FileRowID      int
}

func FileScope(c *gin.Context) model.RelayFileScope {
	group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	groups := []string{group}
	if group == "auto" {
		groups = service.GetRequestAutoGroups(c, common.GetContextKeyString(c, constant.ContextKeyUserGroup))
	}
	scope := model.RelayFileScope{UserID: c.GetInt("id"), TokenID: c.GetInt("token_id"), Groups: groups}
	if pin, ok, _ := service.GetChannelConstraints(c).ResolvedPin(); ok {
		scope.ChannelID = pin.ChannelId
		if pin.ChannelId <= 0 {
			scope.Groups = nil
		}
	}
	return scope
}

func fileError(c *gin.Context, status int, message string) *types.NewAPIError {
	return types.NewErrorWithStatusCode(errors.New(i18n.T(c, message)), types.ErrorCode(message), status, types.ErrOptionWithSkipRetry())
}

// Files have no model. Select from the token's enabled abilities in group order,
// keeping ties stable so consecutive uploads can be used in one request.
func ResolveFileTarget(c *gin.Context, ids map[string]bool, modelName string) (*FileTarget, *types.NewAPIError) {
	scope := FileScope(c)
	if scope.UserID <= 0 || scope.TokenID <= 0 {
		return nil, fileError(c, http.StatusForbidden, i18n.MsgFileNotFound)
	}
	var origin model.RelayFile
	if len(ids) > 0 {
		files, err := scope.Find(c.Request.Context(), ids)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fileError(c, http.StatusNotFound, i18n.MsgFileNotFound)
		}
		if err != nil {
			return nil, fileError(c, http.StatusInternalServerError, i18n.MsgDatabaseError)
		}
		origin = files[0]
		for _, f := range files[1:] {
			if f.ChannelID != origin.ChannelID || f.CredentialHash != origin.CredentialHash || f.GroupName != origin.GroupName {
				return nil, fileError(c, http.StatusBadRequest, i18n.MsgFileConflict)
			}
		}
		scope.ChannelID = origin.ChannelID
		scope.Groups = []string{origin.GroupName}
	}

	limited := common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled)
	allowed, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
	if limited && modelName != "" && !TokenModelLimitAllows(allowed, modelName) {
		return nil, fileError(c, http.StatusForbidden, i18n.MsgDistributorTokenNoModelAccess)
	}
	channels, abilities, err := model.FileChannelsForGroups(c.Request.Context(), scope.Groups, scope.ChannelID)
	if err != nil {
		return nil, fileError(c, http.StatusInternalServerError, i18n.MsgDatabaseError)
	}
	slices.SortFunc(channels, func(a, b model.Channel) int {
		return cmp.Or(cmp.Compare(b.GetPriority(), a.GetPriority()), cmp.Compare(a.Id, b.Id))
	})
	// Existing files and explicit administrator pins already name a channel.
	// Only new, unpinned uploads use the group's configured destinations.
	fixed := make(map[string][]int)
	if scope.ChannelID == 0 {
		for i := range channels {
			candidate := &channels[i]
			if candidate.Setting == nil || *candidate.Setting == "" {
				continue
			}
			// Discovery must not clear malformed settings or silently bypass a restriction.
			var settings kitdto.ChannelSettings
			if err := common.UnmarshalJsonStr(*candidate.Setting, &settings); err != nil {
				return nil, fileError(c, http.StatusServiceUnavailable, i18n.MsgFileUnavailable)
			}
			for _, group := range settings.FileUploadGroups {
				if slices.Contains(scope.Groups, group) && slices.Contains(candidate.GetGroups(), group) {
					fixed[group] = append(fixed[group], candidate.Id)
				}
			}
		}
	}
	normalized := ratio_setting.RoutingMatchModelName(modelName)
	for _, group := range scope.Groups {
		for _, candidate := range channels {
			if candidate.Status != common.ChannelStatusEnabled || (len(fixed[group]) > 0 && !slices.Contains(fixed[group], candidate.Id)) {
				continue
			}
			available := slices.ContainsFunc(abilities[candidate.Id], func(a model.Ability) bool {
				if a.Group != group {
					return false
				}
				if modelName != "" {
					return a.Model == modelName || a.Model == normalized
				}
				return !limited || TokenModelLimitAllows(allowed, a.Model)
			})
			if !available {
				continue
			}
			channel, err := model.CacheGetChannel(candidate.Id)
			if err != nil || channel.Status != common.ChannelStatusEnabled || channel.Type != candidate.Type || !slices.Contains(channel.GetGroups(), group) {
				continue
			}
			target := &FileTarget{Channel: channel, Group: group, FileRowID: origin.ID}
			if target.selectKey(scope.TokenID, origin.CredentialHash) {
				return target, nil
			}
		}
		if len(fixed[group]) > 0 {
			break
		}
	}
	return nil, fileError(c, http.StatusServiceUnavailable, i18n.MsgFileUnavailable)
}

// Pin the key itself, not its mutable position in the channel's key pool.
func (t *FileTarget) selectKey(tokenID int, expected string) bool {
	ch := t.Channel
	lock := model.GetChannelPollingLock(ch.Id)
	lock.Lock()
	defer lock.Unlock()
	keys := []string{ch.Key}
	if ch.ChannelInfo.IsMultiKey {
		keys = ch.GetKeys()
	}
	org := ""
	if ch.OpenAIOrganization != nil {
		org = *ch.OpenAIOrganization
	}
	for i := range keys {
		index := (tokenID + i) % len(keys)
		key := keys[index]
		if strings.TrimSpace(key) == "" {
			continue
		}
		if status, ok := ch.ChannelInfo.MultiKeyStatusList[index]; ch.ChannelInfo.IsMultiKey && ok && status != common.ChannelStatusEnabled {
			continue
		}
		digest := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s\x00%s", ch.Type, ch.GetBaseURL(), org, key)))
		hash := fmt.Sprintf("%x", digest)
		if expected == "" || hash == expected {
			t.Key, t.KeyIndex, t.CredentialHash = key, index, hash
			return true
		}
	}
	return false
}

// Inspect only the protocol's attachment containers. Tool schemas, examples,
// metadata and JSON strings are user data. Visit duplicate JSON members too.
func collectFileIDs(node ojson.Result, ids map[string]bool, depth int) bool {
	if !node.IsObject() && !node.IsArray() {
		return true
	}
	if depth > 32 {
		return false
	}
	valid := true
	array := node.IsArray()
	node.ForEach(func(k, v ojson.Result) bool {
		if array {
			valid = collectFileIDs(v, ids, depth+1)
			return valid
		}
		switch strings.ToLower(k.String()) {
		case "input", "messages", "content", "file", "tools", "container", "output", "image", "video", "attachments", "image_url", "video_url", "prompt", "variables":
			valid = collectFileIDs(v, ids, depth+1)
		case "file_id":
			if v.Type != ojson.Null {
				valid = v.Type == ojson.String && model.ValidRelayFileID(v.String())
				if valid {
					ids[v.String()] = true
				}
			}
		case "file_ids":
			if v.Type == ojson.Null {
				break
			}
			valid = v.IsArray()
			if valid {
				v.ForEach(func(_, id ojson.Result) bool {
					valid = id.Type == ojson.String && model.ValidRelayFileID(id.String())
					if valid {
						ids[id.String()] = true
					}
					valid = valid && len(ids) <= 100
					return valid
				})
			}
		}
		valid = valid && len(ids) <= 100
		return valid
	})
	return valid
}

func PinFileReferences(c *gin.Context, body []byte, modelName string) (*FileTarget, *types.NewAPIError) {
	ids := make(map[string]bool)
	if !collectFileIDs(ojson.GetBytesNoCopy(body, "@this"), ids, 0) {
		return nil, fileError(c, http.StatusBadRequest, i18n.MsgFileInvalid)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if modelName == "" {
		return nil, fileError(c, http.StatusBadRequest, i18n.MsgDistributorModelNameRequired)
	}
	target, err := ResolveFileTarget(c, ids, modelName)
	if err != nil {
		return nil, err
	}
	service.GetChannelConstraints(c).AddPin(dto.ChannelPin{ChannelId: target.Channel.Id, Source: dto.PinSourceFile, Rank: dto.PinRankFile, RetryMode: dto.PinRetrySingleAttempt})
	if common.GetContextKeyString(c, constant.ContextKeyUsingGroup) == "auto" {
		common.SetContextKey(c, constant.ContextKeyAutoGroup, target.Group)
	}
	c.Set(fileTargetKey, target)
	return target, nil
}

func relayChannelKey(c *gin.Context, ch *model.Channel) (string, int, *types.NewAPIError) {
	target, _ := c.Get(fileTargetKey)
	if t, ok := target.(*FileTarget); ok {
		current := FileTarget{Channel: ch}
		if t.Channel.Id != ch.Id || !current.selectKey(c.GetInt("token_id"), t.CredentialHash) {
			return "", 0, fileError(c, http.StatusServiceUnavailable, i18n.MsgFileUnavailable)
		}
		return current.Key, current.KeyIndex, nil
	}
	return ch.GetNextEnabledKey()
}
