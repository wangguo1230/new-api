package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

const (
	upstreamRateCredentialAADPrefix = "upstream_rate_credential"
	upstreamRateSessionAADPrefix    = "upstream_rate_session"

	upstreamRateErrorMaxLength = 300
)

// UpstreamRateCredentialStatus is what an admin may see about a stored
// credential. It never carries the password or the sealed value.
type UpstreamRateCredentialStatus struct {
	ChannelId     int
	HasCredential bool
	Account       string
	Status        string
	LastSuccessAt int64
	LastError     string
}

func upstreamRateCredentialAAD(channelId int) string {
	return fmt.Sprintf("%s:%d", upstreamRateCredentialAADPrefix, channelId)
}

func upstreamRateSessionAAD(channelId int) string {
	return fmt.Sprintf("%s:%d", upstreamRateSessionAADPrefix, channelId)
}

// SaveUpstreamRateCredential stores the upstream login of a channel. The
// password is sealed with the master key and bound to the channel id, so it can
// neither be read from the database nor be used for another channel. The stored
// credential stays unverified until VerifyUpstreamRateChannel succeeds.
func SaveUpstreamRateCredential(channelId int, account string, password string) error {
	account = strings.TrimSpace(account)
	if channelId <= 0 {
		return errors.New("channel id must be positive")
	}
	if account == "" {
		return errors.New("upstream account must not be empty")
	}
	if password == "" {
		return errors.New("upstream password must not be empty")
	}
	channel, err := model.GetChannelById(channelId, false)
	if err != nil {
		return fmt.Errorf("channel %d cannot be read: %w", channelId, err)
	}
	sealed, err := common.EncryptSecretBox(upstreamRateCredentialAAD(channelId), password)
	if err != nil {
		return err
	}
	platform, baseURL := upstreamRateChannelDefaults(channelId, channel)
	if err := model.UpsertUpstreamRateCredential(&model.UpstreamRateCredential{
		ChannelId:      channelId,
		Platform:       platform,
		BaseURL:        baseURL,
		Account:        account,
		PasswordCipher: sealed,
		Status:         model.UpstreamRateStatusNeedReauth,
	}); err != nil {
		return err
	}
	// A session opened with the previous password must not outlive it.
	dropUpstreamRateSession(channelId)
	return nil
}

// GetUpstreamRateCredentialStatus reports the stored credential of a channel
// without exposing any secret.
func GetUpstreamRateCredentialStatus(channelId int) UpstreamRateCredentialStatus {
	status := UpstreamRateCredentialStatus{ChannelId: channelId}
	credential, err := model.GetUpstreamRateCredential(channelId)
	if err != nil {
		common.SysError(common.LogText("failed to read upstream rate credential: channel_id=%d error=%s", channelId, err.Error()))
		return status
	}
	if credential == nil {
		return status
	}
	status.HasCredential = credential.PasswordCipher != ""
	status.Account = credential.Account
	status.Status = credential.Status
	status.LastSuccessAt = credential.LastSuccessAt
	status.LastError = credential.LastError
	return status
}

// SetUpstreamRateCredentialStatus records the outcome of a login or a read. A
// successful status also stamps the last success and clears the error.
func SetUpstreamRateCredentialStatus(channelId int, status string, lastError string) error {
	switch status {
	case model.UpstreamRateStatusOK,
		model.UpstreamRateStatusNeedReauth,
		model.UpstreamRateStatusNoPermission,
		model.UpstreamRateStatusDisabled:
	default:
		return fmt.Errorf("unknown upstream rate credential status %q", status)
	}
	credential, err := model.GetUpstreamRateCredential(channelId)
	if err != nil {
		return err
	}
	if credential == nil {
		return fmt.Errorf("channel %d has no upstream credential", channelId)
	}
	var succeededAt *int64
	if status == model.UpstreamRateStatusOK {
		now := common.GetTimestamp()
		succeededAt = &now
		lastError = ""
	}
	return model.UpdateUpstreamRateCredentialState(channelId, status, maskUpstreamRateError(lastError), succeededAt)
}

// loadUpstreamRateCredential returns the stored credential with its password
// opened for this channel.
func loadUpstreamRateCredential(channelId int) (*model.UpstreamRateCredential, string, error) {
	credential, err := model.GetUpstreamRateCredential(channelId)
	if err != nil {
		return nil, "", err
	}
	if credential == nil || credential.PasswordCipher == "" {
		return nil, "", fmt.Errorf("channel %d has no upstream credential", channelId)
	}
	password, err := common.DecryptSecretBox(upstreamRateCredentialAAD(channelId), credential.PasswordCipher)
	if err != nil {
		return nil, "", err
	}
	return credential, password, nil
}

// upstreamRateChannelDefaults resolves the upstream platform and address of a
// channel from its type and from the monitor configuration.
func upstreamRateChannelDefaults(channelId int, channel *model.Channel) (string, string) {
	platform, baseURL := "", ""
	if channel != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(channel.GetBaseURL()), "/")
		switch channel.Type {
		case constant.ChannelTypeSub2API:
			platform = ReconcileUpstreamSub2API
		case constant.ChannelTypeNewAPI:
			platform = ReconcileUpstreamNewAPI
		}
	}
	for _, setting := range GetUpstreamRateSettings().Channels {
		if setting.ChannelId != channelId {
			continue
		}
		if setting.Platform != "" {
			platform = setting.Platform
		}
		if setting.BaseURL != "" {
			baseURL = setting.BaseURL
		}
	}
	return platform, baseURL
}

// upstreamRateTarget resolves where a channel's upstream login is sent. The
// stored credential wins, the channel and the configuration fill the gaps.
func upstreamRateTarget(credential *model.UpstreamRateCredential) (string, string, error) {
	platform := strings.TrimSpace(credential.Platform)
	baseURL := strings.TrimRight(strings.TrimSpace(credential.BaseURL), "/")
	if platform == "" || baseURL == "" {
		channel, err := model.GetChannelById(credential.ChannelId, false)
		if err != nil {
			return "", "", fmt.Errorf("channel %d cannot be read: %w", credential.ChannelId, err)
		}
		defaultPlatform, defaultBaseURL := upstreamRateChannelDefaults(credential.ChannelId, channel)
		if platform == "" {
			platform = defaultPlatform
		}
		if baseURL == "" {
			baseURL = defaultBaseURL
		}
	}
	if platform == "" {
		return "", "", fmt.Errorf("upstream platform of channel %d is not configured", credential.ChannelId)
	}
	if baseURL == "" {
		return "", "", fmt.Errorf("upstream base url of channel %d is not configured", credential.ChannelId)
	}
	return platform, baseURL, nil
}

var upstreamRateSecretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(bearer\s+)[\w\-.~+/=]+`),
	regexp.MustCompile(`(?i)((?:access|refresh|id)_token"?\s*[:=]\s*"?)[^"\s,;]+`),
	regexp.MustCompile(`(?i)((?:password|passwd|secret)"?\s*[:=]\s*"?)[^"\s,;]+`),
	regexp.MustCompile(`(?i)((?:new_api_refresh|session|token)=)[^;\s,]+`),
}

// maskUpstreamRateError keeps a stored error readable while removing anything
// that could be a token, a cookie or a password echoed by the upstream.
func maskUpstreamRateError(message string) string {
	masked := strings.TrimSpace(message)
	for _, pattern := range upstreamRateSecretPatterns {
		masked = pattern.ReplaceAllString(masked, "${1}***")
	}
	masked = strings.Join(strings.Fields(masked), " ")
	if len(masked) > upstreamRateErrorMaxLength {
		masked = masked[:upstreamRateErrorMaxLength]
	}
	return masked
}
