package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func upstreamRateTestKey(t *testing.T) string {
	t.Helper()
	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(key)
}

func setupUpstreamRateTest(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	require.NoError(t, model.DB.AutoMigrate(
		&model.UpstreamRateCredential{},
		&model.UpstreamGroupRateSnapshot{},
		&model.UpstreamGroupRateChange{},
		&model.Option{},
	))
	tables := []string{"upstream_rate_credentials", "options", "channels"}
	for _, table := range tables {
		require.NoError(t, model.DB.Exec("DELETE FROM "+table).Error)
	}
	t.Setenv(common.SecretBoxKeyEnv, upstreamRateTestKey(t))

	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	previousOption, optionExisted := common.OptionMap[upstreamRateSettingsOptionKey]
	delete(common.OptionMap, upstreamRateSettingsOptionKey)
	common.OptionMapRWMutex.Unlock()

	previousRDB, previousEnabled := common.RDB, common.RedisEnabled
	server := miniredis.RunT(t)
	common.RDB = redis.NewClient(&redis.Options{Addr: server.Addr()})
	common.RedisEnabled = true

	t.Cleanup(func() {
		common.RDB = previousRDB
		common.RedisEnabled = previousEnabled
		common.OptionMapRWMutex.Lock()
		if optionExisted {
			common.OptionMap[upstreamRateSettingsOptionKey] = previousOption
		} else {
			delete(common.OptionMap, upstreamRateSettingsOptionKey)
		}
		common.OptionMapRWMutex.Unlock()
		for _, table := range tables {
			model.DB.Exec("DELETE FROM " + table)
		}
	})
	return server
}

func setUpstreamRateOption(t *testing.T, raw string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	common.OptionMap[upstreamRateSettingsOptionKey] = raw
	common.OptionMapRWMutex.Unlock()
}

func seedUpstreamRateChannel(t *testing.T, channelId int, channelType int, baseURL string) {
	t.Helper()
	require.NoError(t, model.DB.Create(&model.Channel{
		Id:      channelId,
		Type:    channelType,
		Name:    "rate-monitor",
		Status:  common.ChannelStatusEnabled,
		Key:     "sk-rate",
		BaseURL: &baseURL,
		Group:   "default",
	}).Error)
	require.NoError(t, SaveUpstreamRateCredential(channelId, "acc", "pw"))
}

type upstreamRateRequest struct {
	path          string
	authorization string
	cookie        string
	userHeader    string
	origin        string
	body          string
}

type upstreamRateRecorder struct {
	mutex    sync.Mutex
	requests []upstreamRateRequest
}

func (r *upstreamRateRecorder) record(req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.requests = append(r.requests, upstreamRateRequest{
		path:          req.URL.Path,
		authorization: req.Header.Get("Authorization"),
		cookie:        req.Header.Get("Cookie"),
		userHeader:    req.Header.Get(upstreamRateUserHeader),
		origin:        req.Header.Get("Origin"),
		body:          string(body),
	})
}

func (r *upstreamRateRecorder) count(path string) int {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	total := 0
	for _, request := range r.requests {
		if request.path == path {
			total++
		}
	}
	return total
}

func (r *upstreamRateRecorder) last(path string) upstreamRateRequest {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	for i := len(r.requests) - 1; i >= 0; i-- {
		if r.requests[i].path == path {
			return r.requests[i]
		}
	}
	return upstreamRateRequest{}
}

func storeUpstreamRateSession(t *testing.T, channelId int, session *UpstreamRateSession) {
	t.Helper()
	stored, err := persistUpstreamRateSession(channelId, session, nil)
	require.NoError(t, err)
	require.NotNil(t, stored)
}

func storedUpstreamRateSessionValue(t *testing.T, channelId int) string {
	t.Helper()
	value, err := common.RDB.Get(context.Background(), upstreamRateSessionKey(channelId)).Result()
	require.NoError(t, err)
	return value
}

func upstreamRateExpiresIn(seconds int64) *int64 {
	at := time.Now().Unix() + seconds
	return &at
}

func TestSecretBoxSealsPerScopeAndReadsLegacyPlaintext(t *testing.T) {
	t.Setenv(common.SecretBoxKeyEnv, upstreamRateTestKey(t))

	sealed, err := common.EncryptSecretBox("upstream_rate_credential:1", "hunter2")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(sealed, common.SecretBoxPrefix))
	require.NotContains(t, sealed, "hunter2")

	// A fresh nonce makes every sealed value unique.
	again, err := common.EncryptSecretBox("upstream_rate_credential:1", "hunter2")
	require.NoError(t, err)
	require.NotEqual(t, sealed, again)

	opened, err := common.DecryptSecretBox("upstream_rate_credential:1", sealed)
	require.NoError(t, err)
	require.Equal(t, "hunter2", opened)

	// A value copied to another channel cannot be opened there.
	_, err = common.DecryptSecretBox("upstream_rate_credential:2", sealed)
	require.ErrorIs(t, err, common.ErrSecretBoxDecryptFailed)

	legacy, err := common.DecryptSecretBox("upstream_rate_credential:1", "hunter2")
	require.NoError(t, err)
	require.Equal(t, "hunter2", legacy)

	t.Setenv(common.SecretBoxKeyEnv, upstreamRateTestKey(t))
	_, err = common.DecryptSecretBox("upstream_rate_credential:1", sealed)
	require.ErrorIs(t, err, common.ErrSecretBoxDecryptFailed)
}

func TestSecretBoxRefusesToWorkWithoutAValidKey(t *testing.T) {
	sealed := common.SecretBoxPrefix + "AAAAAAAAAAAAAAAAAAAAAAAA"
	for _, raw := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("too short"))} {
		t.Setenv(common.SecretBoxKeyEnv, raw)
		require.False(t, common.SecretBoxKeyAvailable(), "raw %q", raw)

		_, err := common.EncryptSecretBox("scope", "hunter2")
		require.ErrorIs(t, err, common.ErrSecretBoxKeyUnavailable, "raw %q", raw)

		// A sealed value is never handed back as if it were plaintext.
		_, err = common.DecryptSecretBox("scope", sealed)
		require.ErrorIs(t, err, common.ErrSecretBoxKeyUnavailable, "raw %q", raw)
	}
}

func TestUpstreamRateCredentialStoresSealedPassword(t *testing.T) {
	setupUpstreamRateTest(t)
	baseURL := "https://upstream.example"
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, baseURL)

	require.Error(t, SaveUpstreamRateCredential(70002, "acc", "pw"))
	require.Error(t, SaveUpstreamRateCredential(70001, "  ", "pw"))
	require.Error(t, SaveUpstreamRateCredential(70001, "acc", ""))

	stored, err := model.GetUpstreamRateCredential(70001)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.True(t, strings.HasPrefix(stored.PasswordCipher, common.SecretBoxPrefix))
	require.NotContains(t, stored.PasswordCipher, "pw")
	require.Equal(t, model.UpstreamRateStatusNeedReauth, stored.Status)

	// The sealed password of one channel cannot be opened for another one.
	_, err = common.DecryptSecretBox(upstreamRateCredentialAAD(70002), stored.PasswordCipher)
	require.ErrorIs(t, err, common.ErrSecretBoxDecryptFailed)

	status := GetUpstreamRateCredentialStatus(70001)
	require.True(t, status.HasCredential)
	require.Equal(t, "acc", status.Account)
	require.Equal(t, model.UpstreamRateStatusNeedReauth, status.Status)
	require.Empty(t, GetUpstreamRateCredentialStatus(70002).Account)

	require.NoError(t, SetUpstreamRateCredentialStatus(70001, model.UpstreamRateStatusNeedReauth,
		"login failed: Bearer abcdef, password=hunter2, new_api_refresh=zzz"))
	status = GetUpstreamRateCredentialStatus(70001)
	assert.NotContains(t, status.LastError, "abcdef")
	assert.NotContains(t, status.LastError, "hunter2")
	assert.NotContains(t, status.LastError, "zzz")

	require.NoError(t, SetUpstreamRateCredentialStatus(70001, model.UpstreamRateStatusOK, "ignored"))
	status = GetUpstreamRateCredentialStatus(70001)
	require.Equal(t, model.UpstreamRateStatusOK, status.Status)
	require.Empty(t, status.LastError)
	require.Greater(t, status.LastSuccessAt, int64(0))

	require.Error(t, SetUpstreamRateCredentialStatus(70001, "unknown", ""))
	require.Error(t, SetUpstreamRateCredentialStatus(70002, model.UpstreamRateStatusOK, ""))
}

func TestUpstreamRateSettingsReadWrite(t *testing.T) {
	setupUpstreamRateTest(t)

	defaults := GetUpstreamRateSettings()
	require.Equal(t, 10, defaults.IntervalMinutes)
	require.Equal(t, 7, defaults.WindowDays)
	require.Equal(t, 360, defaults.Alert.CooldownMinutes)

	require.NoError(t, SaveUpstreamRateSettings(UpstreamRateSettings{
		Enabled:         true,
		IntervalMinutes: 15,
		WindowDays:      3,
		Channels: []UpstreamRateChannelSetting{
			{ChannelId: 70001, Platform: ReconcileUpstreamSub2API, BaseURL: " https://up.example/ ", Account: " acc ", Enabled: true, MinChangePercent: 2.5},
		},
		Alert: UpstreamRateAlertSetting{Enabled: true, CooldownMinutes: 120},
	}))

	stored := GetUpstreamRateSettings()
	require.True(t, stored.Enabled)
	require.Equal(t, 15, stored.IntervalMinutes)
	require.Equal(t, 3, stored.WindowDays)
	require.Len(t, stored.Channels, 1)
	require.Equal(t, "https://up.example", stored.Channels[0].BaseURL)
	require.Equal(t, "acc", stored.Channels[0].Account)
	require.InDelta(t, 2.5, stored.Channels[0].MinChangePercent, 1e-9)
	require.Equal(t, 120, stored.Alert.CooldownMinutes)

	// Unset values fall back to the defaults instead of zero.
	require.NoError(t, SaveUpstreamRateSettings(UpstreamRateSettings{}))
	stored = GetUpstreamRateSettings()
	require.Equal(t, 10, stored.IntervalMinutes)
	require.Equal(t, 7, stored.WindowDays)
	require.Equal(t, 360, stored.Alert.CooldownMinutes)

	require.Error(t, SaveUpstreamRateSettings(UpstreamRateSettings{IntervalMinutes: -1}))
	require.Error(t, SaveUpstreamRateSettings(UpstreamRateSettings{Channels: []UpstreamRateChannelSetting{{ChannelId: 1}, {ChannelId: 1}}}))
	require.Error(t, SaveUpstreamRateSettings(UpstreamRateSettings{Channels: []UpstreamRateChannelSetting{{ChannelId: 1, Platform: "one-api"}}}))
	require.Error(t, SaveUpstreamRateSettings(UpstreamRateSettings{Channels: []UpstreamRateChannelSetting{{ChannelId: 1, MinChangePercent: -1}}}))

	// A broken stored value never stops the collector.
	setUpstreamRateOption(t, "not-json")
	require.Equal(t, 10, GetUpstreamRateSettings().IntervalMinutes)
}

// newAPIUpstream answers like a New API upstream with the newer
// authentication: a short lived access token plus a rotating refresh cookie.
func newAPIUpstream(t *testing.T, recorder *upstreamRateRecorder) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			http.SetCookie(w, &http.Cookie{Name: upstreamRateRefreshCookieName, Value: "rr-1", Path: "/api/user/auth", HttpOnly: true})
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d,"user":{"id":9}}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIRefreshPath:
			if r.Header.Get("Cookie") != upstreamRateRefreshCookieName+"=rr-1" || r.Header.Get("Origin") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: upstreamRateRefreshCookieName, Value: "rr-2", Path: "/api/user/auth", HttpOnly: true})
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-2","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			if r.Header.Get("Authorization") != "Bearer at-1" && r.Header.Get("Authorization") != "Bearer at-2" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"success":true,"data":{"default":{"ratio":1}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestUpstreamRateSessionNewAPIAuthentication(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := newAPIUpstream(t, recorder)
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)

	session, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, "at-1", session.AccessToken)
	require.Equal(t, upstreamRateRefreshCookieName+"=rr-1", session.Cookie)
	require.Equal(t, 1, recorder.count(upstreamRateNewAPILoginPath))
	require.Contains(t, recorder.last(upstreamRateNewAPILoginPath).body, `"password":"pw"`)
	assert.NotContains(t, storedUpstreamRateSessionValue(t, 70001), "at-1")

	// A valid session is reused instead of logging in again.
	again, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, "at-1", again.AccessToken)
	require.Equal(t, 1, recorder.count(upstreamRateNewAPILoginPath))

	body, err := UpstreamRateGetJSON(70001, upstreamRateNewAPIGroupsPath)
	require.NoError(t, err)
	require.Contains(t, string(body), "default")
	require.Equal(t, "Bearer at-1", recorder.last(upstreamRateNewAPIGroupsPath).authorization)

	// A session about to expire is refreshed, and the rotated cookie is stored.
	storeUpstreamRateSession(t, 70001, &UpstreamRateSession{
		Platform:    ReconcileUpstreamNewAPI,
		BaseURL:     upstream.URL,
		AccessToken: "at-1",
		TokenType:   "Bearer",
		Cookie:      upstreamRateRefreshCookieName + "=rr-1",
		ExpiresAt:   upstreamRateExpiresIn(60),
	})
	refreshed, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, "at-2", refreshed.AccessToken)
	require.Equal(t, upstreamRateRefreshCookieName+"=rr-2", refreshed.Cookie)
	require.Equal(t, 1, recorder.count(upstreamRateNewAPIRefreshPath))
	require.Equal(t, 1, recorder.count(upstreamRateNewAPILoginPath))
	require.Equal(t, upstream.URL, recorder.last(upstreamRateNewAPIRefreshPath).origin)

	stored, err := loadUpstreamRateSession(70001)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, "at-2", stored.AccessToken)
	require.Equal(t, upstreamRateRefreshCookieName+"=rr-2", stored.Cookie)
}

func TestUpstreamRateSessionOldAPIAuthentication(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "gin-session", Path: "/"})
			fmt.Fprint(w, `{"success":true,"data":{"id":42,"username":"acc"}}`)
		case upstreamRateNewAPIGroupsPath:
			if r.Header.Get("Cookie") != "session=gin-session" || r.Header.Get(upstreamRateUserHeader) != "42" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"success":true,"data":{"default":{"ratio":1}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)

	session, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Empty(t, session.AccessToken)
	require.Equal(t, "session=gin-session", session.Cookie)
	require.Equal(t, "42", session.UserID)
	require.NotNil(t, session.ExpiresAt)

	body, err := UpstreamRateGetJSON(70001, upstreamRateNewAPIGroupsPath)
	require.NoError(t, err)
	require.Contains(t, string(body), "default")

	// The older authentication has nothing to refresh, so it logs in again.
	storeUpstreamRateSession(t, 70001, &UpstreamRateSession{
		Platform:  ReconcileUpstreamNewAPI,
		BaseURL:   upstream.URL,
		Cookie:    "session=gin-session",
		UserID:    "42",
		ExpiresAt: upstreamRateExpiresIn(60),
	})
	_, err = EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, 2, recorder.count(upstreamRateNewAPILoginPath))
	require.Equal(t, 0, recorder.count(upstreamRateNewAPIRefreshPath))
}

func TestUpstreamRateSessionSub2API(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateSub2APILoginPath:
			fmt.Fprint(w, `{"access_token":"s-at-1","refresh_token":"s-rt-1","token_type":"Bearer","expires_in":900}`)
		case upstreamRateSub2APIRefreshPath:
			fmt.Fprint(w, `{"access_token":"s-at-2","refresh_token":"s-rt-2","token_type":"Bearer","expires_in":900}`)
		case upstreamRateSub2APIGroupsPath:
			if r.Header.Get("Authorization") != "Bearer s-at-2" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"code":0,"data":[{"id":1,"name":"default","multiplier":1.2}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeSub2API, upstream.URL)

	session, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, "s-at-1", session.AccessToken)
	require.Equal(t, "s-rt-1", session.RefreshToken)

	storeUpstreamRateSession(t, 70001, &UpstreamRateSession{
		Platform:     ReconcileUpstreamSub2API,
		BaseURL:      upstream.URL,
		AccessToken:  "s-at-1",
		RefreshToken: "s-rt-1",
		TokenType:    "Bearer",
		ExpiresAt:    upstreamRateExpiresIn(60),
	})
	refreshed, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, "s-at-2", refreshed.AccessToken)
	require.Equal(t, "s-rt-2", refreshed.RefreshToken)
	require.Contains(t, recorder.last(upstreamRateSub2APIRefreshPath).body, "s-rt-1")

	status, message, err := VerifyUpstreamRateChannel(70001)
	require.NoError(t, err)
	require.Equal(t, model.UpstreamRateStatusOK, status)
	require.Empty(t, message)
	require.Equal(t, model.UpstreamRateStatusOK, GetUpstreamRateCredentialStatus(70001).Status)
}

func TestUpstreamRateVerifyMarksMissingPermission(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)

	status, message, err := VerifyUpstreamRateChannel(70001)
	require.NoError(t, err)
	require.Equal(t, model.UpstreamRateStatusNoPermission, status)
	require.NotEmpty(t, message)
	require.Equal(t, model.UpstreamRateStatusNoPermission, GetUpstreamRateCredentialStatus(70001).Status)
	require.Equal(t, 1, recorder.count(upstreamRateNewAPILoginPath))
}

func TestUpstreamRateLoginRejectsTwoFactorAccount(t *testing.T) {
	setupUpstreamRateTest(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":true,"data":{"require_verification":true,"flow_token":"ft-1","methods":[]}}`)
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)

	_, err := EnsureUpstreamRateSession(70001)
	require.ErrorIs(t, err, ErrUpstreamRateVerificationRequired)
	require.Equal(t, model.UpstreamRateStatusNeedReauth, GetUpstreamRateCredentialStatus(70001).Status)
	require.False(t, common.RDB.Exists(context.Background(), upstreamRateSessionKey(70001)).Val() > 0)
}

func TestUpstreamRateSessionFailedRefreshIsNotStored(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPIRefreshPath:
			w.WriteHeader(http.StatusInternalServerError)
		case upstreamRateNewAPILoginPath:
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)
	storeUpstreamRateSession(t, 70001, &UpstreamRateSession{
		Platform:    ReconcileUpstreamNewAPI,
		BaseURL:     upstream.URL,
		AccessToken: "at-1",
		TokenType:   "Bearer",
		Cookie:      upstreamRateRefreshCookieName + "=rr-1",
		ExpiresAt:   upstreamRateExpiresIn(60),
	})
	stored := storedUpstreamRateSessionValue(t, 70001)

	_, err := EnsureUpstreamRateSession(70001)
	require.ErrorIs(t, err, ErrUpstreamRateLoginFailed)
	require.Equal(t, stored, storedUpstreamRateSessionValue(t, 70001))
	require.Equal(t, model.UpstreamRateStatusNeedReauth, GetUpstreamRateCredentialStatus(70001).Status)

	// The failed login keeps the account from being logged into again at once.
	_, err = EnsureUpstreamRateSession(70001)
	require.ErrorIs(t, err, ErrUpstreamRateLoginBackoff)
	require.Equal(t, 1, recorder.count(upstreamRateNewAPILoginPath))
}

func TestUpstreamRateSessionKeepsTheNewerStoredSession(t *testing.T) {
	setupUpstreamRateTest(t)
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, "https://upstream.example")
	current := &UpstreamRateSession{
		Platform:    ReconcileUpstreamNewAPI,
		BaseURL:     "https://upstream.example",
		AccessToken: "at-new",
		ExpiresAt:   upstreamRateExpiresIn(600),
	}
	storeUpstreamRateSession(t, 70001, current)
	stored := storedUpstreamRateSessionValue(t, 70001)

	kept, err := persistUpstreamRateSession(70001, &UpstreamRateSession{
		Platform:    ReconcileUpstreamNewAPI,
		BaseURL:     "https://upstream.example",
		AccessToken: "at-old",
		ExpiresAt:   upstreamRateExpiresIn(60),
	}, current)
	require.NoError(t, err)
	require.Equal(t, "at-new", kept.AccessToken)
	require.Equal(t, stored, storedUpstreamRateSessionValue(t, 70001))
}

func TestUpstreamRateSessionRefreshesOncePerNode(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := newAPIUpstream(t, recorder)
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)
	storeUpstreamRateSession(t, 70001, &UpstreamRateSession{
		Platform:    ReconcileUpstreamNewAPI,
		BaseURL:     upstream.URL,
		AccessToken: "at-1",
		TokenType:   "Bearer",
		Cookie:      upstreamRateRefreshCookieName + "=rr-1",
		ExpiresAt:   upstreamRateExpiresIn(60),
	})

	var wait sync.WaitGroup
	sessions := make([]*UpstreamRateSession, 8)
	failures := make([]error, 8)
	for i := range sessions {
		wait.Go(func() {
			sessions[i], failures[i] = EnsureUpstreamRateSession(70001)
		})
	}
	wait.Wait()

	for i := range sessions {
		require.NoError(t, failures[i])
		require.Equal(t, "at-2", sessions[i].AccessToken)
	}
	require.Equal(t, 1, recorder.count(upstreamRateNewAPIRefreshPath))
	require.Equal(t, 0, recorder.count(upstreamRateNewAPILoginPath))
}

func TestUpstreamRateSessionWaitsForTheNodeHoldingTheLock(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := newAPIUpstream(t, recorder)
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)
	storeUpstreamRateSession(t, 70001, &UpstreamRateSession{
		Platform:    ReconcileUpstreamNewAPI,
		BaseURL:     upstream.URL,
		AccessToken: "at-1",
		TokenType:   "Bearer",
		Cookie:      upstreamRateRefreshCookieName + "=rr-1",
		ExpiresAt:   upstreamRateExpiresIn(60),
	})
	require.NoError(t, common.RDB.Set(context.Background(), upstreamRateSessionLockKey(70001), "other-node", time.Minute).Err())

	previousWait := upstreamRateLockWait
	upstreamRateLockWait = 100 * time.Millisecond
	t.Cleanup(func() { upstreamRateLockWait = previousWait })

	session, err := EnsureUpstreamRateSession(70001)
	require.NoError(t, err)
	require.Equal(t, "at-1", session.AccessToken)
	require.Equal(t, 0, recorder.count(upstreamRateNewAPIRefreshPath))
	require.Equal(t, 0, recorder.count(upstreamRateNewAPILoginPath))
}

func TestUpstreamRateSessionRequiresRedisAndKey(t *testing.T) {
	setupUpstreamRateTest(t)
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, "https://upstream.example")

	common.RedisEnabled = false
	_, err := EnsureUpstreamRateSession(70001)
	require.ErrorIs(t, err, ErrUpstreamRateRedisUnavailable)

	common.RedisEnabled = true
	t.Setenv(common.SecretBoxKeyEnv, "")
	require.False(t, UpstreamRateKeyAvailable())
	_, err = EnsureUpstreamRateSession(70001)
	require.ErrorIs(t, err, common.ErrSecretBoxKeyUnavailable)
}

// ---------------------------------------------------------------------------
// Group rate collection, snapshots, changes and alerts
// ---------------------------------------------------------------------------

// cleanUpstreamRateRoundTables empties the tables a collection round writes,
// plus the consumption and administrator rows a round reads.
func cleanUpstreamRateRoundTables(t *testing.T) {
	t.Helper()
	tables := []string{"upstream_group_rate_snapshots", "upstream_group_rate_changes", "logs", "users"}
	clear := func() {
		for _, table := range tables {
			require.NoError(t, model.DB.Exec("DELETE FROM "+table).Error)
		}
	}
	clear()
	t.Cleanup(clear)
}

func resetUpstreamRateHostCooldown(t *testing.T) {
	t.Helper()
	reset := func() {
		upstreamRateLimitCooldown.Lock()
		upstreamRateLimitCooldown.until = make(map[string]int64)
		upstreamRateLimitCooldown.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

func setUpstreamRateSettings(t *testing.T, settings UpstreamRateSettings) {
	t.Helper()
	encoded, err := common.Marshal(settings)
	require.NoError(t, err)
	setUpstreamRateOption(t, string(encoded))
}

// seedUpstreamRateAdmin stores an administrator whose own notification method is
// Telegram and whose upstream rate change switch is receives.
func seedUpstreamRateAdmin(t *testing.T, username string, receives bool) {
	t.Helper()
	setting, err := common.Marshal(dto.UserSetting{
		NotifyType:                      dto.NotifyTypeTelegram,
		TelegramBotToken:                "123456:ABC-DEF",
		TelegramChatId:                  "-1001234567890",
		UpstreamRateChangeNotifyEnabled: receives,
		Language:                        "zh-CN",
	})
	require.NoError(t, err)
	require.NoError(t, model.DB.Create(&model.User{
		Username: username,
		Role:     common.RoleAdminUser,
		Status:   common.UserStatusEnabled,
		Setting:  string(setting),
		AffCode:  username,
	}).Error)
}

// upstreamRateTelegramStub answers like the Telegram Bot API and keeps every
// message it received.
func upstreamRateTelegramStub(t *testing.T) (func() []string, func()) {
	t.Helper()
	var mutex sync.Mutex
	var texts []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mutex.Lock()
		texts = append(texts, r.Form.Get("text"))
		mutex.Unlock()
		fmt.Fprint(w, `{"ok":true}`)
	}))
	previousClient, previousBase := httpClient, telegramAPIBase
	previousLimit := constant.NotifyLimitCount
	httpClient, telegramAPIBase = server.Client(), server.URL
	constant.NotifyLimitCount = 100
	stop := func() {
		server.Close()
		httpClient, telegramAPIBase = previousClient, previousBase
		constant.NotifyLimitCount = previousLimit
	}
	t.Cleanup(stop)
	return func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]string(nil), texts...)
	}, stop
}

func countUpstreamRateSnapshots(t *testing.T, channelId int) int {
	t.Helper()
	rows, err := model.ListUpstreamGroupRateSnapshots(channelId)
	require.NoError(t, err)
	return len(rows)
}

func countUpstreamRateChanges(t *testing.T, channelId int) int {
	t.Helper()
	rows, _, err := model.ListUpstreamGroupRateChanges(channelId, 0, 0, 0, 100)
	require.NoError(t, err)
	return len(rows)
}

// The upstream group list comes in several shapes and a group without a
// numeric multiplier is skipped. An answer that reports more groups than it
// returned is incomplete, so a group missing from it is not read as removed.
func TestUpstreamRateSub2APIGroupParsing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		body     string
		want     []UpstreamGroupRate
		complete bool
	}{
		{
			name:     "list under data",
			body:     `{"code":0,"data":[{"id":1,"name":"default","multiplier":1.2},{"group_id":"vip","group_name":"VIP","rate":"0.8"},{"id":3,"name":"no-rate"}]}`,
			want:     []UpstreamGroupRate{{GroupId: "1", GroupName: "default", Multiplier: 1.2}, {GroupId: "vip", GroupName: "VIP", Multiplier: 0.8}},
			complete: true,
		},
		{
			name:     "paginated items",
			body:     `{"items":[{"id":7,"name":"pro","group_ratio":2}],"total":9}`,
			want:     []UpstreamGroupRate{{GroupId: "7", GroupName: "pro", Multiplier: 2}},
			complete: false,
		},
		{
			name:     "list at the top level",
			body:     `[{"id":"a","name":"A","ratio":0.5}]`,
			want:     []UpstreamGroupRate{{GroupId: "a", GroupName: "A", Multiplier: 0.5}},
			complete: true,
		},
		{
			name:     "list inside data",
			body:     `{"data":{"items":[{"id":"b","name":"B","multiplier":1.75}]}}`,
			want:     []UpstreamGroupRate{{GroupId: "b", GroupName: "B", Multiplier: 1.75}},
			complete: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups, complete, _, err := parseSub2APIGroupRates([]byte(tc.body))
			require.NoError(t, err)
			require.Equal(t, tc.want, groups)
			require.Equal(t, tc.complete, complete)
		})
	}

	// An answer without a single multiplier never becomes an empty round, which
	// would mark every stored group as removed.
	_, _, _, err := parseSub2APIGroupRates([]byte(`{"data":[{"id":1,"name":"no-rate"}]}`))
	require.Error(t, err)
}

// A New API upstream names its groups in the group list and prices them in the
// pricing data, which wins over the ratio the list carries.
func TestUpstreamRateNewAPIGroupCollection(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	recorder := &upstreamRateRecorder{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			fmt.Fprint(w, `{"success":true,"data":{"default":{"ratio":1,"desc":"default"},"vip":{"ratio":"auto"},"beta":{"desc":"no ratio"}}}`)
		case upstreamRateNewAPIPricingPath:
			fmt.Fprint(w, `{"success":true,"data":[],"group_ratio":{"default":1.5,"vip":0.8,"gamma":2}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)

	groups, complete, source, err := collectUpstreamGroupRates(70001, ReconcileUpstreamNewAPI, upstream.URL)
	require.NoError(t, err)
	require.True(t, complete)
	require.Contains(t, source, "group_ratio")
	// beta carries no multiplier anywhere and gamma is not in the group list.
	require.Equal(t, []UpstreamGroupRate{
		{GroupId: "default", GroupName: "default", Multiplier: 1.5},
		{GroupId: "vip", GroupName: "vip", Multiplier: 0.8},
	}, groups)
	// Only read-only endpoints are used.
	require.Equal(t, 1, recorder.count(upstreamRateNewAPIGroupsPath))
	require.Equal(t, 1, recorder.count(upstreamRateNewAPIPricingPath))
}

// A group list without a usable ratio leaves the ratio map of the pricing data
// as the only source, so its keys name the groups.
func TestUpstreamRateNewAPIFallsBackToTheRatioMap(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			fmt.Fprint(w, `{"success":true,"data":{}}`)
		case upstreamRateNewAPIPricingPath:
			fmt.Fprint(w, `{"success":true,"data":{"group_ratio":{"only":3}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70002, constant.ChannelTypeNewAPI, upstream.URL)

	groups, _, source, err := collectUpstreamGroupRates(70002, ReconcileUpstreamNewAPI, upstream.URL)
	require.NoError(t, err)
	require.Equal(t, []UpstreamGroupRate{{GroupId: "only", GroupName: "only", Multiplier: 3}}, groups)
	require.Equal(t, "data.group_ratio", source)
}

// Only enabled channels are read, a failing channel never stops the others and
// a host that answered 429 is paused for the remaining channels of that host.
func TestUpstreamRateCollectionIsolatesFailuresAndPausesARateLimitedHost(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	resetUpstreamRateHostCooldown(t)

	limited := &upstreamRateRecorder{}
	limitedUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limited.record(r)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer limitedUpstream.Close()

	healthy := &upstreamRateRecorder{}
	healthyUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		healthy.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			fmt.Fprint(w, `{"success":true,"data":{"default":{"ratio":1}}}`)
		case upstreamRateNewAPIPricingPath:
			fmt.Fprint(w, `{"success":true,"data":[],"group_ratio":{"default":1.25}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer healthyUpstream.Close()

	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, limitedUpstream.URL)
	seedUpstreamRateChannel(t, 70002, constant.ChannelTypeNewAPI, limitedUpstream.URL)
	seedUpstreamRateChannel(t, 70003, constant.ChannelTypeNewAPI, healthyUpstream.URL)
	seedUpstreamRateChannel(t, 70004, constant.ChannelTypeNewAPI, healthyUpstream.URL)
	setUpstreamRateSettings(t, UpstreamRateSettings{
		Enabled: true,
		Channels: []UpstreamRateChannelSetting{
			{ChannelId: 70001, Platform: ReconcileUpstreamNewAPI, BaseURL: limitedUpstream.URL, Enabled: true},
			{ChannelId: 70002, Platform: ReconcileUpstreamNewAPI, BaseURL: limitedUpstream.URL, Enabled: true},
			{ChannelId: 70003, Platform: ReconcileUpstreamNewAPI, BaseURL: healthyUpstream.URL, Enabled: true},
			{ChannelId: 70004, Platform: ReconcileUpstreamNewAPI, BaseURL: healthyUpstream.URL, Enabled: false},
		},
	})

	result, err := RefreshUpstreamRateMonitor(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, result.Succeeded)
	require.Equal(t, 2, result.Failed)
	require.Len(t, result.Channels, 4)

	// The rate limited host answered once and is then paused for its second
	// channel, and the disabled channel is never read.
	require.Equal(t, 1, limited.count(upstreamRateNewAPILoginPath))
	require.Equal(t, 1, healthy.count(upstreamRateNewAPILoginPath))

	require.Equal(t, 1, countUpstreamRateSnapshots(t, 70003))
	require.Equal(t, 0, countUpstreamRateSnapshots(t, 70001))
	require.Equal(t, 0, countUpstreamRateSnapshots(t, 70002))

	collected := GetUpstreamRateCredentialStatus(70003)
	require.Equal(t, model.UpstreamRateStatusOK, collected.Status)
	require.Greater(t, collected.LastSuccessAt, int64(0))
	require.Empty(t, collected.LastError)

	// A paused host is a transient failure: the state stays, the reason is kept.
	paused := GetUpstreamRateCredentialStatus(70001)
	require.Equal(t, model.UpstreamRateStatusNeedReauth, paused.Status)
	require.Contains(t, paused.LastError, "rate limited")

	// Nothing an administrator may read carries the password or the sealed value.
	encoded, err := common.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "pw")
	require.NotContains(t, string(encoded), common.SecretBoxPrefix)
}

// A snapshot is written only when a multiplier appears or moves: an unchanged
// multiplier refreshes the moment it was last seen, a group that appeared or
// vanished is not a price change, and repeating a round writes nothing new.
func TestUpstreamRateSnapshotsOnlyGrowWhenAMultiplierMoves(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)

	first := []UpstreamGroupRate{
		{GroupId: "default", GroupName: "Default", Multiplier: 1},
		{GroupId: "vip", GroupName: "VIP", Multiplier: 2},
	}
	changes, err := storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI, first, true, 7)
	require.NoError(t, err)
	require.Empty(t, changes)
	require.Equal(t, 2, countUpstreamRateSnapshots(t, 70001))

	changes, err = storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI, first, true, 7)
	require.NoError(t, err)
	require.Empty(t, changes)
	require.Equal(t, 2, countUpstreamRateSnapshots(t, 70001))
	require.Equal(t, 0, countUpstreamRateChanges(t, 70001))

	second := []UpstreamGroupRate{
		{GroupId: "default", GroupName: "Default", Multiplier: 1.5},
		{GroupId: "pro", GroupName: "Pro", Multiplier: 3},
	}
	changes, err = storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI, second, true, 7)
	require.NoError(t, err)
	require.Len(t, changes, 1)
	require.Equal(t, "default", changes[0].GroupId)
	require.Equal(t, "Default", changes[0].GroupName)
	require.Equal(t, 1.0, changes[0].OldMultiplier)
	require.Equal(t, 1.5, changes[0].NewMultiplier)
	require.InDelta(t, 50, changes[0].DeltaPercent, 1e-9)
	// default 1, default 1.5, vip 2, vip removed and pro 3.
	require.Equal(t, 5, countUpstreamRateSnapshots(t, 70001))

	rows, err := model.ListUpstreamGroupRateSnapshots(70001)
	require.NoError(t, err)
	removed := 0
	for _, row := range rows {
		if row.GroupId == "vip" && row.Deleted {
			removed++
		}
	}
	require.Equal(t, 1, removed)

	// Repeating the round writes neither a snapshot nor a change.
	changes, err = storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI, second, true, 7)
	require.NoError(t, err)
	require.Empty(t, changes)
	require.Equal(t, 5, countUpstreamRateSnapshots(t, 70001))
	require.Equal(t, 1, countUpstreamRateChanges(t, 70001))
}

// A multiplier that returns to an earlier value keeps its single row and is
// still recorded as a new price change.
func TestUpstreamRateMultiplierReturningIsANewChange(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)

	for _, multiplier := range []float64{1, 2, 1} {
		_, err := storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI,
			[]UpstreamGroupRate{{GroupId: "default", GroupName: "Default", Multiplier: multiplier}}, true, 7)
		require.NoError(t, err)
	}
	require.Equal(t, 2, countUpstreamRateSnapshots(t, 70001))
	require.Equal(t, 2, countUpstreamRateChanges(t, 70001))

	history, err := GetUpstreamRateHistory(70001, "default")
	require.NoError(t, err)
	require.Len(t, history.Items, 2)
	require.Equal(t, 2.0, history.Items[0].Multiplier)
	require.Equal(t, 1.0, history.Items[1].Multiplier)
	require.False(t, history.Items[0].Deleted)
	require.False(t, history.Items[1].Deleted)
}

// The estimate is per channel: the local consumption of the window in USD,
// spread over the window days. Without consumption the change is still
// recorded, with both amounts left out.
func TestUpstreamRateChangeEstimatesTheDailyImpact(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		Type:      model.LogTypeConsume,
		ChannelId: 70001,
		Quota:     7 * int(common.QuotaPerUnit),
		CreatedAt: time.Now().Unix(),
	}).Error)

	_, err := storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI,
		[]UpstreamGroupRate{{GroupId: "default", GroupName: "Default", Multiplier: 1}}, true, 7)
	require.NoError(t, err)
	changes, err := storeUpstreamRateRound(70001, ReconcileUpstreamNewAPI,
		[]UpstreamGroupRate{{GroupId: "default", GroupName: "Default", Multiplier: 1.5}}, true, 7)
	require.NoError(t, err)
	require.Len(t, changes, 1)
	require.NotNil(t, changes[0].AvgDailyCost)
	require.InDelta(t, 1, *changes[0].AvgDailyCost, 1e-9)
	require.NotNil(t, changes[0].DailyImpact)
	require.InDelta(t, 0.5, *changes[0].DailyImpact, 1e-9)

	_, err = storeUpstreamRateRound(70002, ReconcileUpstreamNewAPI,
		[]UpstreamGroupRate{{GroupId: "default", GroupName: "Default", Multiplier: 1}}, true, 7)
	require.NoError(t, err)
	changes, err = storeUpstreamRateRound(70002, ReconcileUpstreamNewAPI,
		[]UpstreamGroupRate{{GroupId: "default", GroupName: "Default", Multiplier: 2}}, true, 7)
	require.NoError(t, err)
	require.Len(t, changes, 1)
	require.Nil(t, changes[0].AvgDailyCost)
	require.Nil(t, changes[0].DailyImpact)
}

// An alert goes to the administrators who enabled it, once per channel and
// group within the cooldown, and never when the change is below the threshold,
// when alerts are off or when Redis cannot hold the cooldown.
func TestUpstreamRateAlertFollowsCooldownSwitchAndThreshold(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	texts, _ := upstreamRateTelegramStub(t)
	seedUpstreamRateAdmin(t, "watcher", true)
	seedUpstreamRateAdmin(t, "quiet", false)

	alert := UpstreamRateAlertSetting{Enabled: true, CooldownMinutes: 60}
	impact := 0.5
	unestimated := &model.UpstreamGroupRateChange{
		ChannelId: 70001, GroupId: "default", GroupName: "Default",
		OldMultiplier: 1, NewMultiplier: 1.5, DeltaPercent: 50, DetectedAt: common.GetTimestamp(),
	}
	require.True(t, notifyUpstreamRateChange(unestimated, "rate-monitor", "https://upstream.example", alert, 0))
	sent := texts()
	require.Len(t, sent, 1)
	require.Contains(t, sent[0], "https://upstream.example")
	require.Contains(t, sent[0], "Default")
	require.Contains(t, sent[0], "1 → 1.5")
	require.Contains(t, sent[0], "+50.00%")
	require.Contains(t, sent[0], "无法估算")

	// The same group inside the cooldown is not alerted again.
	require.False(t, notifyUpstreamRateChange(unestimated, "rate-monitor", "https://upstream.example", alert, 0))
	require.Len(t, texts(), 1)

	// Another group is alerted, and an estimate replaces "cannot estimate".
	estimated := &model.UpstreamGroupRateChange{
		ChannelId: 70001, GroupId: "vip", GroupName: "VIP",
		OldMultiplier: 2, NewMultiplier: 1, DeltaPercent: -50, DetectedAt: common.GetTimestamp(),
		DailyImpact: &impact,
	}
	require.True(t, notifyUpstreamRateChange(estimated, "rate-monitor", "https://upstream.example", alert, 0))
	sent = texts()
	require.Len(t, sent, 2)
	require.Contains(t, sent[1], "+0.50 USD")

	// A change below the channel's minimum change is not alerted, while one that
	// meets it is.
	small := &model.UpstreamGroupRateChange{
		ChannelId: 70001, GroupId: "pro", GroupName: "Pro",
		OldMultiplier: 1, NewMultiplier: 1.05, DeltaPercent: 5, DetectedAt: common.GetTimestamp(),
	}
	require.False(t, notifyUpstreamRateChange(small, "rate-monitor", "https://upstream.example", alert, 10))
	require.Len(t, texts(), 2)
	require.True(t, notifyUpstreamRateChange(small, "rate-monitor", "https://upstream.example", alert, 2.5))
	require.Len(t, texts(), 3)

	// Alerts switched off.
	require.False(t, notifyUpstreamRateChange(&model.UpstreamGroupRateChange{
		ChannelId: 70001, GroupId: "beta", GroupName: "Beta",
		OldMultiplier: 1, NewMultiplier: 2, DeltaPercent: 100, DetectedAt: common.GetTimestamp(),
	}, "rate-monitor", "https://upstream.example", UpstreamRateAlertSetting{CooldownMinutes: 60}, 0))
	require.Len(t, texts(), 3)

	// Without Redis two nodes could both alert, so nothing is sent.
	common.RedisEnabled = false
	require.False(t, notifyUpstreamRateChange(&model.UpstreamGroupRateChange{
		ChannelId: 70001, GroupId: "gamma", GroupName: "Gamma",
		OldMultiplier: 1, NewMultiplier: 2, DeltaPercent: 100, DetectedAt: common.GetTimestamp(),
	}, "rate-monitor", "https://upstream.example", alert, 0))
	common.RedisEnabled = true
	require.Len(t, texts(), 3)
}

// Every change is stored, and only the one outside the cooldown is notified.
func TestUpstreamRateRoundRecordsEveryChangeAndNotifiesOnce(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	texts, _ := upstreamRateTelegramStub(t)
	seedUpstreamRateAdmin(t, "watcher", true)

	var mutex sync.Mutex
	multiplier := 1.0
	readMultiplier := func() float64 {
		mutex.Lock()
		defer mutex.Unlock()
		return multiplier
	}
	setMultiplier := func(value float64) {
		mutex.Lock()
		defer mutex.Unlock()
		multiplier = value
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			fmt.Fprint(w, `{"success":true,"data":{"default":{"ratio":1}}}`)
		case upstreamRateNewAPIPricingPath:
			fmt.Fprintf(w, `{"success":true,"data":[],"group_ratio":{"default":%g}}`, readMultiplier())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)
	setUpstreamRateSettings(t, UpstreamRateSettings{
		Enabled:  true,
		Channels: []UpstreamRateChannelSetting{{ChannelId: 70001, Platform: ReconcileUpstreamNewAPI, BaseURL: upstream.URL, Enabled: true}},
		Alert:    UpstreamRateAlertSetting{Enabled: true, CooldownMinutes: 60},
	})

	result, err := RefreshUpstreamRateMonitor(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, result.Succeeded)
	require.Equal(t, 0, result.Changes)
	require.Empty(t, texts())

	setMultiplier(1.5)
	result, err = RefreshUpstreamRateMonitor(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, result.Changes)
	require.Equal(t, 1, result.Notified)
	require.Len(t, texts(), 1)

	// A second change of the same group inside the cooldown is stored without
	// a second alert.
	setMultiplier(2)
	result, err = RefreshUpstreamRateMonitor(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, result.Changes)
	require.Equal(t, 0, result.Notified)
	require.Len(t, texts(), 1)

	view, err := ListUpstreamRateChanges(70001, "", "", 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), view.Total)
	require.Len(t, view.Items, 2)
	require.Equal(t, "rate-monitor", view.Items[0].ChannelName)
	notified := 0
	for _, item := range view.Items {
		if item.Notified {
			notified++
		}
	}
	require.Equal(t, 1, notified)
}

// Each channel applies its own minimum change: the same upstream move is
// recorded for both channels but only alerts the channel whose threshold it
// reaches.
func TestUpstreamRateChannelMinChangeIsPerChannel(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	texts, _ := upstreamRateTelegramStub(t)
	seedUpstreamRateAdmin(t, "watcher", true)

	var mutex sync.Mutex
	multiplier := 1.0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		current := multiplier
		mutex.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateNewAPILoginPath:
			fmt.Fprintf(w, `{"success":true,"data":{"access_token":"at-1","token_type":"Bearer","access_expires_at":%d}}`, time.Now().Unix()+900)
		case upstreamRateNewAPIGroupsPath:
			fmt.Fprint(w, `{"success":true,"data":{"default":{"ratio":1}}}`)
		case upstreamRateNewAPIPricingPath:
			fmt.Fprintf(w, `{"success":true,"data":[],"group_ratio":{"default":%g}}`, current)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, upstream.URL)
	seedUpstreamRateChannel(t, 70002, constant.ChannelTypeNewAPI, upstream.URL)
	setUpstreamRateSettings(t, UpstreamRateSettings{
		Enabled: true,
		Channels: []UpstreamRateChannelSetting{
			{ChannelId: 70001, Platform: ReconcileUpstreamNewAPI, BaseURL: upstream.URL, Enabled: true, MinChangePercent: 2},
			{ChannelId: 70002, Platform: ReconcileUpstreamNewAPI, BaseURL: upstream.URL, Enabled: true, MinChangePercent: 10},
		},
		Alert: UpstreamRateAlertSetting{Enabled: true, CooldownMinutes: 60},
	})

	_, err := RefreshUpstreamRateMonitor(context.Background())
	require.NoError(t, err)
	require.Empty(t, texts())

	mutex.Lock()
	multiplier = 1.05
	mutex.Unlock()
	result, err := RefreshUpstreamRateMonitor(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, result.Changes)
	require.Equal(t, 1, result.Notified)
	require.Len(t, texts(), 1)

	for _, channelId := range []int{70001, 70002} {
		view, err := ListUpstreamRateChanges(channelId, "", "", 1, 20)
		require.NoError(t, err)
		require.Len(t, view.Items, 1)
		require.Equal(t, channelId == 70001, view.Items[0].Notified)
	}
}

// The console reads the stored configuration, the state of every channel and
// the changes of a period. Nothing it receives carries a secret.
func TestUpstreamRateViewsHideSecretsAndFilterChanges(t *testing.T) {
	setupUpstreamRateTest(t)
	cleanUpstreamRateRoundTables(t)
	seedUpstreamRateChannel(t, 70001, constant.ChannelTypeNewAPI, "https://upstream.example")
	seedUpstreamRateChannel(t, 70002, constant.ChannelTypeNewAPI, "https://other.example")
	setUpstreamRateSettings(t, UpstreamRateSettings{
		Enabled:         true,
		IntervalMinutes: 15,
		WindowDays:      3,
		Channels: []UpstreamRateChannelSetting{
			{ChannelId: 70001, Platform: ReconcileUpstreamNewAPI, BaseURL: "https://upstream.example", Account: "acc", Enabled: true, MinChangePercent: 2.5},
			{ChannelId: 70002, Platform: ReconcileUpstreamNewAPI, BaseURL: "https://other.example", Account: "acc", Enabled: false, MinChangePercent: 8},
		},
		Alert: UpstreamRateAlertSetting{Enabled: true, CooldownMinutes: 120},
	})

	settings := GetUpstreamRateMonitorSettings()
	require.True(t, settings.Enabled)
	require.Equal(t, 15, settings.IntervalMinutes)
	require.Equal(t, 3, settings.WindowDays)
	require.Equal(t, 120, settings.Alert.CooldownMinutes)
	require.Len(t, settings.Channels, 2)
	require.Equal(t, "rate-monitor", settings.Channels[0].ChannelName)
	require.InDelta(t, 2.5, settings.Channels[0].MinChangePercent, 1e-9)
	require.InDelta(t, 8, settings.Channels[1].MinChangePercent, 1e-9)
	require.True(t, settings.Channels[0].HasCredential)
	require.Equal(t, model.UpstreamRateStatusNeedReauth, settings.Channels[0].Status)
	require.Nil(t, settings.Channels[0].LastSuccessAt)
	require.Equal(t, model.UpstreamRateStatusDisabled, settings.Channels[1].Status)

	encoded, err := common.Marshal(settings)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), common.SecretBoxPrefix)
	require.NotContains(t, string(encoded), `"password"`)

	now := common.GetTimestamp()
	require.NoError(t, model.CreateUpstreamGroupRateChange(model.DB, &model.UpstreamGroupRateChange{
		ChannelId: 70001, GroupId: "default", GroupName: "Default",
		OldMultiplier: 1, NewMultiplier: 1.2, DeltaPercent: 20, DetectedAt: now - 30*24*3600,
	}))
	require.NoError(t, model.CreateUpstreamGroupRateChange(model.DB, &model.UpstreamGroupRateChange{
		ChannelId: 70002, GroupId: "vip", GroupName: "VIP",
		OldMultiplier: 2, NewMultiplier: 1, DeltaPercent: -50, DetectedAt: now,
	}))

	all, err := ListUpstreamRateChanges(0, "", "", 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), all.Total)
	require.Len(t, all.Items, 2)
	// Newest first, and the removed group change belongs to its own channel.
	require.Equal(t, 70002, all.Items[0].ChannelId)
	require.Equal(t, "rate-monitor", all.Items[0].ChannelName)

	byChannel, err := ListUpstreamRateChanges(70001, "", "", 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), byChannel.Total)
	require.Equal(t, "default", byChannel.Items[0].GroupId)

	// A date range in the reconciliation timezone bounds the list.
	today := time.Now().In(GetReconcileLocation()).Format(reconcileTimeFormat)
	todayOnly, err := ListUpstreamRateChanges(0, today, today, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), todayOnly.Total)
	require.Equal(t, 70002, todayOnly.Items[0].ChannelId)

	_, err = ListUpstreamRateChanges(0, "not-a-date", "", 1, 20)
	require.ErrorIs(t, err, ErrUpstreamRateParameter)
	_, err = ListUpstreamRateChanges(0, today, "2000-01-01", 1, 20)
	require.ErrorIs(t, err, ErrUpstreamRateParameter)

	// The history of a group that was never observed is empty, not an error.
	history, err := GetUpstreamRateHistory(70001, "unknown")
	require.NoError(t, err)
	require.Empty(t, history.Items)
}

// A Sub2API account without admin access reads the groups it may use, which
// carry the same multipliers as the admin list.
func TestUpstreamRateSub2APIFallsBackToAvailableGroups(t *testing.T) {
	setupUpstreamRateTest(t)
	recorder := &upstreamRateRecorder{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(r)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case upstreamRateSub2APILoginPath:
			fmt.Fprint(w, `{"success":true,"data":{"access_token":"at-1","refresh_token":"rt-1","token_type":"Bearer","expires_in":3600}}`)
		case upstreamRateSub2APIGroupsPath:
			w.WriteHeader(http.StatusForbidden)
		case upstreamRateSub2APIAvailableGroupsPath:
			fmt.Fprint(w, `{"code":0,"message":"success","data":[{"id":2,"name":"tenant","rate_multiplier":1.25},{"id":1,"name":"default","rate_multiplier":1}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	seedUpstreamRateChannel(t, 70010, constant.ChannelTypeSub2API, upstream.URL)

	groups, complete, _, err := collectUpstreamGroupRates(70010, ReconcileUpstreamSub2API, upstream.URL)
	require.NoError(t, err)
	require.True(t, complete)
	require.Equal(t, []UpstreamGroupRate{
		{GroupId: "1", GroupName: "default", Multiplier: 1},
		{GroupId: "2", GroupName: "tenant", Multiplier: 1.25},
	}, groups)
	require.Equal(t, 1, recorder.count(upstreamRateSub2APIGroupsPath))
	require.Equal(t, 1, recorder.count(upstreamRateSub2APIAvailableGroupsPath))

	status, message, err := VerifyUpstreamRateChannel(70010)
	require.NoError(t, err)
	require.Equal(t, model.UpstreamRateStatusOK, status)
	require.Empty(t, message)
}
