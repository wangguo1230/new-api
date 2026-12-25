package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/go-redis/redis/v8"
	"golang.org/x/sync/singleflight"
)

const (
	upstreamRateSessionKeyPrefix   = "urmon:session:"
	upstreamRateSessionLockPrefix  = "urmon:lock:session:"
	upstreamRateLoginBackoffPrefix = "urmon:login-backoff:"

	upstreamRateSessionTimeout = 15 * time.Second
	// upstreamRateRefreshMargin refreshes a session this long before it expires.
	upstreamRateRefreshMargin = 3 * time.Minute
	// upstreamRateFallbackTTL is the lifetime assumed when the upstream reports
	// no expiry of its own.
	upstreamRateFallbackTTL = 14 * time.Minute
	upstreamRateLockTTL     = 30 * time.Second
	upstreamRateLockPoll    = 50 * time.Millisecond

	upstreamRateLoginBackoffBase = time.Minute
	upstreamRateLoginBackoffMax  = 15 * time.Minute

	upstreamRateMaxBodyBytes = 4 << 20

	upstreamRateSub2APILoginPath   = "/api/v1/auth/login"
	upstreamRateSub2APIRefreshPath = "/api/v1/auth/refresh"
	upstreamRateSub2APIGroupsPath  = "/api/v1/admin/groups"
	upstreamRateNewAPILoginPath    = "/api/user/login"
	upstreamRateNewAPIRefreshPath  = "/api/user/auth/refresh"
	upstreamRateNewAPIGroupsPath   = "/api/user/groups"

	upstreamRateRefreshCookieName = "new_api_refresh"
	upstreamRateUserHeader        = "New-Api-User"

	// upstreamRateExpiryMillisThreshold tells a millisecond timestamp from a
	// second one.
	upstreamRateExpiryMillisThreshold int64 = 1_000_000_000_000

	upstreamRateUnlockScript = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) end return 0`
)

// upstreamRateLockWait bounds how long a node waits for the session another
// node is refreshing.
var upstreamRateLockWait = 2 * time.Second

var (
	// ErrUpstreamRateRedisUnavailable pauses monitoring: sessions are shared
	// through Redis, so without it no refresh may run unlocked.
	ErrUpstreamRateRedisUnavailable = errors.New("upstream rate monitoring requires Redis")
	ErrUpstreamRateUnauthorized     = errors.New("upstream rejected the session (401)")
	ErrUpstreamRateForbidden        = errors.New("upstream denied the request (403)")
	// ErrUpstreamRateRateLimited means the upstream answered 429. The caller
	// pauses the whole host instead of asking again.
	ErrUpstreamRateRateLimited = errors.New("upstream rate limited (429)")
	// ErrUpstreamRateLoginFailed is a definite rejection: wrong credentials, a
	// disabled account or an unexpected login response.
	ErrUpstreamRateLoginFailed = errors.New("upstream login failed")
	// ErrUpstreamRateVerificationRequired is a login the account cannot finish
	// without a second factor.
	ErrUpstreamRateVerificationRequired = errors.New("upstream login requires two-factor verification")
	ErrUpstreamRateLoginBackoff         = errors.New("upstream login is in backoff after repeated failures")
	ErrUpstreamRateRefreshInProgress    = errors.New("another node is refreshing the upstream session")
)

// UpstreamRateSession is one upstream login. It is stored sealed in Redis and
// shared by every node, so no node holds a session the others cannot use.
type UpstreamRateSession struct {
	Platform     string `json:"platform"`
	BaseURL      string `json:"base_url"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Cookie       string `json:"cookie"`
	UserID       string `json:"user_id"`
	ExpiresAt    *int64 `json:"expires_at"`
}

var (
	upstreamRateSessionFlights singleflight.Group
	upstreamRateSessionClient  = &http.Client{Timeout: upstreamRateSessionTimeout}
)

// EnsureUpstreamRateSession returns a usable session of a channel's upstream
// account: the stored one, a refreshed one, or a new login. A valid session is
// never replaced by a new login.
func EnsureUpstreamRateSession(channelId int) (*UpstreamRateSession, error) {
	if err := upstreamRateSessionPreconditions(); err != nil {
		return nil, err
	}
	stored, err := loadUpstreamRateSession(channelId)
	if err != nil {
		return nil, err
	}
	if stored != nil && !upstreamRateSessionNeedsRefresh(stored) {
		return stored, nil
	}

	value, err, _ := upstreamRateSessionFlights.Do(upstreamRateFlightKey(channelId, stored), func() (any, error) {
		return renewUpstreamRateSession(channelId, stored)
	})
	if err != nil {
		return nil, err
	}
	session, ok := value.(*UpstreamRateSession)
	if !ok || session == nil {
		return nil, errors.New("upstream session is unavailable")
	}
	return session, nil
}

// UpstreamRateGetJSON reads one upstream endpoint with the channel's session.
// Only GET is used: the monitor never writes to an upstream.
func UpstreamRateGetJSON(channelId int, path string) ([]byte, error) {
	session, err := EnsureUpstreamRateSession(channelId)
	if err != nil {
		return nil, err
	}
	header := http.Header{}
	if session.AccessToken != "" {
		header.Set("Authorization", firstNonEmpty(session.TokenType, "Bearer")+" "+session.AccessToken)
	}
	if session.Cookie != "" {
		header.Set("Cookie", session.Cookie)
	}
	if session.UserID != "" {
		header.Set(upstreamRateUserHeader, session.UserID)
	}
	response, err := upstreamRateSend(http.MethodGet, session.BaseURL+"/"+strings.TrimPrefix(path, "/"), header, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case response.statusCode == http.StatusUnauthorized:
		// The stored session is dead; the next call logs in again.
		dropUpstreamRateSession(channelId)
		return nil, ErrUpstreamRateUnauthorized
	case response.statusCode == http.StatusForbidden:
		return nil, ErrUpstreamRateForbidden
	case response.statusCode == http.StatusTooManyRequests:
		return nil, ErrUpstreamRateRateLimited
	case response.statusCode != http.StatusOK:
		return nil, fmt.Errorf("upstream returned status %d", response.statusCode)
	}
	return response.body, nil
}

// VerifyUpstreamRateChannel logs in when needed and reads the upstream group
// rates once, to tell a working account from one that lost its permission or
// its password. It returns the stored status of the credential.
func VerifyUpstreamRateChannel(channelId int) (string, string, error) {
	credential, err := model.GetUpstreamRateCredential(channelId)
	if err != nil {
		return "", "", err
	}
	if credential == nil {
		return "", "", fmt.Errorf("channel %d has no upstream credential", channelId)
	}
	platform, _, err := upstreamRateTarget(credential)
	if err != nil {
		return "", "", err
	}
	path := upstreamRateNewAPIGroupsPath
	if platform == ReconcileUpstreamSub2API {
		path = upstreamRateSub2APIGroupsPath
	}

	_, err = UpstreamRateGetJSON(channelId, path)
	if errors.Is(err, ErrUpstreamRateForbidden) && platform == ReconcileUpstreamSub2API {
		// A normal account cannot read the admin list; the groups it may use
		// carry the same multipliers.
		_, err = UpstreamRateGetJSON(channelId, upstreamRateSub2APIAvailableGroupsPath)
	}
	if err == nil {
		if statusErr := SetUpstreamRateCredentialStatus(channelId, model.UpstreamRateStatusOK, ""); statusErr != nil {
			return "", "", statusErr
		}
		return model.UpstreamRateStatusOK, "", nil
	}

	var status, message string
	switch {
	case errors.Is(err, ErrUpstreamRateUnauthorized), errors.Is(err, ErrUpstreamRateForbidden):
		status = model.UpstreamRateStatusNoPermission
		message = "no permission to read the upstream group rates"
	case errors.Is(err, ErrUpstreamRateLoginFailed),
		errors.Is(err, ErrUpstreamRateVerificationRequired),
		errors.Is(err, common.ErrSecretBoxDecryptFailed):
		status = model.UpstreamRateStatusNeedReauth
		message = maskUpstreamRateError(err.Error())
	default:
		return "", "", err
	}
	if statusErr := SetUpstreamRateCredentialStatus(channelId, status, message); statusErr != nil {
		return "", "", statusErr
	}
	return status, message, nil
}

func upstreamRateSessionPreconditions() error {
	if !common.RedisEnabled || common.RDB == nil {
		return ErrUpstreamRateRedisUnavailable
	}
	if !common.SecretBoxKeyAvailable() {
		return common.ErrSecretBoxKeyUnavailable
	}
	return nil
}

func upstreamRateFlightKey(channelId int, session *UpstreamRateSession) string {
	digest := "login"
	if session != nil {
		sum := sha256.Sum256([]byte(session.AccessToken + "\x00" + session.RefreshToken + "\x00" + session.Cookie))
		digest = hex.EncodeToString(sum[:8])
	}
	return strconv.Itoa(channelId) + ":" + digest
}

// renewUpstreamRateSession refreshes or replaces a session that is about to
// expire. One node at a time may do so: the others wait for its result instead
// of redeeming the same refresh token twice.
func renewUpstreamRateSession(channelId int, stale *UpstreamRateSession) (*UpstreamRateSession, error) {
	owner := common.GetRandomString(16)
	acquired, err := acquireUpstreamRateSessionLock(channelId, owner)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return waitForUpstreamRateSession(channelId, stale)
	}
	defer releaseUpstreamRateSessionLock(channelId, owner)

	stored, err := loadUpstreamRateSession(channelId)
	if err != nil {
		return nil, err
	}
	if stored != nil && !upstreamRateSessionNeedsRefresh(stored) {
		// Another node renewed the session while this one waited for the lock.
		return stored, nil
	}

	credential, password, err := loadUpstreamRateCredential(channelId)
	if err != nil {
		if errors.Is(err, common.ErrSecretBoxDecryptFailed) {
			_ = SetUpstreamRateCredentialStatus(channelId, model.UpstreamRateStatusNeedReauth, err.Error())
		}
		return nil, err
	}

	if stored != nil && upstreamRateSessionCanRefresh(stored) {
		refreshed, refreshErr := refreshUpstreamRateSession(stored)
		if refreshErr == nil {
			// The refresh rotated the session: store it before anything else
			// can fail, so a later error cannot lose the rotated token.
			return persistUpstreamRateSession(channelId, refreshed, stored)
		}
		common.SysError(common.LogText("upstream rate session refresh failed: channel_id=%d error=%s", channelId, maskUpstreamRateError(refreshErr.Error())))
	}

	if err := upstreamRateLoginBackoffRemaining(channelId); err != nil {
		return nil, err
	}
	session, err := loginUpstreamRateSession(credential, password)
	if err != nil {
		markUpstreamRateLoginFailure(channelId)
		if errors.Is(err, ErrUpstreamRateLoginFailed) || errors.Is(err, ErrUpstreamRateVerificationRequired) {
			_ = SetUpstreamRateCredentialStatus(channelId, model.UpstreamRateStatusNeedReauth, err.Error())
		}
		return nil, err
	}
	clearUpstreamRateLoginBackoff(channelId)
	return persistUpstreamRateSession(channelId, session, stored)
}

func waitForUpstreamRateSession(channelId int, stale *UpstreamRateSession) (*UpstreamRateSession, error) {
	deadline := time.Now().Add(upstreamRateLockWait)
	for time.Now().Before(deadline) {
		time.Sleep(upstreamRateLockPoll)
		stored, err := loadUpstreamRateSession(channelId)
		if err != nil {
			return nil, err
		}
		if stored != nil && !upstreamRateSessionNeedsRefresh(stored) {
			return stored, nil
		}
	}
	if stale != nil && !upstreamRateSessionExpired(stale) {
		return stale, nil
	}
	return nil, ErrUpstreamRateRefreshInProgress
}

// persistUpstreamRateSession stores a session, but never one that expires
// earlier than the stored one: a late reply must not replace a newer session.
func persistUpstreamRateSession(channelId int, next *UpstreamRateSession, current *UpstreamRateSession) (*UpstreamRateSession, error) {
	if !upstreamRateSessionIsNewer(next, current) {
		return current, nil
	}
	ttl := time.Until(time.Unix(upstreamRateSessionExpiresAt(next), 0))
	if ttl <= 0 {
		return nil, errors.New("upstream session is already expired")
	}
	encoded, err := common.Marshal(next)
	if err != nil {
		return nil, err
	}
	sealed, err := common.EncryptSecretBox(upstreamRateSessionAAD(channelId), string(encoded))
	if err != nil {
		return nil, err
	}
	if err := common.RDB.Set(context.Background(), upstreamRateSessionKey(channelId), sealed, ttl).Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstreamRateRedisUnavailable, err)
	}
	return next, nil
}

func loadUpstreamRateSession(channelId int) (*UpstreamRateSession, error) {
	ctx := context.Background()
	key := upstreamRateSessionKey(channelId)
	sealed, err := common.RDB.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstreamRateRedisUnavailable, err)
	}
	plaintext, err := common.DecryptSecretBox(upstreamRateSessionAAD(channelId), sealed)
	if err != nil {
		// A session sealed with another key is unusable and disposable: the
		// credential, not the session, decides whether the channel can log in.
		_ = common.RDB.Del(ctx, key).Err()
		return nil, nil
	}
	var session UpstreamRateSession
	if err := common.UnmarshalJsonStr(plaintext, &session); err != nil {
		_ = common.RDB.Del(ctx, key).Err()
		return nil, nil
	}
	return &session, nil
}

func dropUpstreamRateSession(channelId int) {
	if !common.RedisEnabled || common.RDB == nil {
		return
	}
	_ = common.RDB.Del(context.Background(), upstreamRateSessionKey(channelId)).Err()
}

func acquireUpstreamRateSessionLock(channelId int, owner string) (bool, error) {
	acquired, err := common.RDB.SetNX(context.Background(), upstreamRateSessionLockKey(channelId), owner, upstreamRateLockTTL).Result()
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrUpstreamRateRedisUnavailable, err)
	}
	return acquired, nil
}

func releaseUpstreamRateSessionLock(channelId int, owner string) {
	_ = common.RDB.Eval(context.Background(), upstreamRateUnlockScript, []string{upstreamRateSessionLockKey(channelId)}, owner).Err()
}

func upstreamRateLoginBackoffRemaining(channelId int) error {
	ttl, err := common.RDB.TTL(context.Background(), upstreamRateLoginBackoffKey(channelId)).Result()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUpstreamRateRedisUnavailable, err)
	}
	if ttl > 0 {
		return fmt.Errorf("%w: retry in %s", ErrUpstreamRateLoginBackoff, ttl)
	}
	return nil
}

// markUpstreamRateLoginFailure keeps a failing account from being logged into
// again and again: every failure doubles the wait, up to a quarter of an hour.
func markUpstreamRateLoginFailure(channelId int) {
	ctx := context.Background()
	key := upstreamRateLoginBackoffKey(channelId)
	attempts, err := common.RDB.Incr(ctx, key).Result()
	if err != nil {
		return
	}
	shift := min(max(attempts-1, 0), 8)
	_ = common.RDB.Expire(ctx, key, min(upstreamRateLoginBackoffBase<<shift, upstreamRateLoginBackoffMax)).Err()
}

func clearUpstreamRateLoginBackoff(channelId int) {
	_ = common.RDB.Del(context.Background(), upstreamRateLoginBackoffKey(channelId)).Err()
}

func upstreamRateSessionKey(channelId int) string {
	return upstreamRateSessionKeyPrefix + strconv.Itoa(channelId)
}

func upstreamRateSessionLockKey(channelId int) string {
	return upstreamRateSessionLockPrefix + strconv.Itoa(channelId)
}

func upstreamRateLoginBackoffKey(channelId int) string {
	return upstreamRateLoginBackoffPrefix + strconv.Itoa(channelId)
}

func upstreamRateSessionExpiresAt(session *UpstreamRateSession) int64 {
	if session == nil || session.ExpiresAt == nil {
		return 0
	}
	return *session.ExpiresAt
}

func upstreamRateSessionNeedsRefresh(session *UpstreamRateSession) bool {
	return upstreamRateSessionExpiresAt(session)-time.Now().Unix() <= int64(upstreamRateRefreshMargin.Seconds())
}

func upstreamRateSessionExpired(session *UpstreamRateSession) bool {
	return upstreamRateSessionExpiresAt(session) <= time.Now().Unix()
}

func upstreamRateSessionIsNewer(next *UpstreamRateSession, current *UpstreamRateSession) bool {
	if current == nil {
		return true
	}
	return upstreamRateSessionExpiresAt(next) > upstreamRateSessionExpiresAt(current)
}

func upstreamRateSessionCanRefresh(session *UpstreamRateSession) bool {
	if session.Platform == ReconcileUpstreamSub2API {
		return session.RefreshToken != ""
	}
	// A New API access token is only renewable through the refresh cookie.
	return session.AccessToken != "" && session.Cookie != ""
}

// loginUpstreamRateSession signs in with the stored account. A New API upstream
// is recognized by its own answer: an access token means the newer
// authentication, no access token means the session cookie of the older one.
func loginUpstreamRateSession(credential *model.UpstreamRateCredential, password string) (*UpstreamRateSession, error) {
	platform, baseURL, err := upstreamRateTarget(credential)
	if err != nil {
		return nil, err
	}
	// Sub2API validates an `email` field, while New API expects `username`.
	accountField := "username"
	path := upstreamRateNewAPILoginPath
	if platform == ReconcileUpstreamSub2API {
		accountField = "email"
		path = upstreamRateSub2APILoginPath
	}
	body, err := common.Marshal(map[string]string{accountField: credential.Account, "password": password})
	if err != nil {
		return nil, err
	}
	response, err := upstreamRateSend(http.MethodPost, baseURL+path, nil, body)
	if err != nil {
		return nil, err
	}
	switch {
	case response.statusCode == http.StatusUnauthorized, response.statusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%w: upstream returned status %d", ErrUpstreamRateLoginFailed, response.statusCode)
	case response.statusCode == http.StatusTooManyRequests:
		return nil, ErrUpstreamRateRateLimited
	case response.statusCode < 200 || response.statusCode >= 300:
		return nil, fmt.Errorf("%w: upstream returned status %d%s", ErrUpstreamRateLoginFailed, response.statusCode, upstreamRateResponseHint(response.body))
	}

	fields, success, message, err := parseUpstreamRateAuth(response.body)
	if err != nil {
		return nil, fmt.Errorf("upstream login response is not valid JSON: %w", err)
	}
	if fields.RequireVerification || fields.FlowToken != "" {
		return nil, fmt.Errorf("%w: the account cannot finish the login without a second factor", ErrUpstreamRateVerificationRequired)
	}
	if !success && fields.AccessToken == "" && upstreamRateCookieHeader(response.cookies) == "" {
		return nil, fmt.Errorf("%w: %s", ErrUpstreamRateLoginFailed, maskUpstreamRateError(firstNonEmpty(message, "upstream rejected the login")))
	}

	now := time.Now()
	session := &UpstreamRateSession{Platform: platform, BaseURL: baseURL}
	if platform == ReconcileUpstreamSub2API {
		if fields.AccessToken == "" {
			return nil, fmt.Errorf("%w: the response carries no access token", ErrUpstreamRateLoginFailed)
		}
		session.AccessToken = fields.AccessToken
		session.RefreshToken = fields.RefreshToken
		session.TokenType = firstNonEmpty(fields.TokenType, "Bearer")
		session.ExpiresAt = upstreamRateSessionExpiry(fields, now)
		return session, nil
	}

	if fields.AccessToken != "" {
		session.AccessToken = fields.AccessToken
		session.TokenType = firstNonEmpty(fields.TokenType, "Bearer")
		session.Cookie = upstreamRateRefreshCookie(response.cookies)
		session.ExpiresAt = upstreamRateSessionExpiry(fields, now)
		return session, nil
	}

	session.Cookie = upstreamRateCookieHeader(response.cookies)
	if session.Cookie == "" {
		return nil, fmt.Errorf("%w: the response carries no session", ErrUpstreamRateLoginFailed)
	}
	if fields.Id > 0 {
		session.UserID = strconv.FormatInt(fields.Id, 10)
	}
	expiresAt := now.Add(upstreamRateFallbackTTL).Unix()
	session.ExpiresAt = &expiresAt
	return session, nil
}

// refreshUpstreamRateSession redeems the refresh credential of a session. A
// New API upstream rotates its refresh cookie on every call, so the answer must
// be stored even when the caller goes on to fail.
func refreshUpstreamRateSession(session *UpstreamRateSession) (*UpstreamRateSession, error) {
	header := http.Header{}
	var path string
	var body []byte
	switch {
	case session.Platform == ReconcileUpstreamSub2API:
		path = upstreamRateSub2APIRefreshPath
		encoded, err := common.Marshal(map[string]string{"refresh_token": session.RefreshToken})
		if err != nil {
			return nil, err
		}
		body = encoded
	case session.AccessToken != "" && session.Cookie != "":
		path = upstreamRateNewAPIRefreshPath
		header.Set("Cookie", session.Cookie)
		// The refresh endpoint only answers a request from its own origin.
		header.Set("Origin", session.BaseURL)
	default:
		return nil, errors.New("upstream session cannot be refreshed")
	}

	response, err := upstreamRateSend(http.MethodPost, session.BaseURL+path, header, body)
	if err != nil {
		return nil, err
	}
	if response.statusCode == http.StatusTooManyRequests {
		return nil, ErrUpstreamRateRateLimited
	}
	if response.statusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream refresh returned status %d", response.statusCode)
	}
	fields, success, message, err := parseUpstreamRateAuth(response.body)
	if err != nil {
		return nil, fmt.Errorf("upstream refresh response is not valid JSON: %w", err)
	}
	if fields.RequireVerification || fields.FlowToken != "" {
		return nil, fmt.Errorf("%w: the account cannot finish the login without a second factor", ErrUpstreamRateVerificationRequired)
	}
	if !success && fields.AccessToken == "" {
		return nil, fmt.Errorf("%w: %s", ErrUpstreamRateLoginFailed, maskUpstreamRateError(firstNonEmpty(message, "upstream rejected the refresh")))
	}
	if fields.AccessToken == "" {
		return nil, fmt.Errorf("%w: the refresh response carries no access token", ErrUpstreamRateLoginFailed)
	}

	next := *session
	next.AccessToken = fields.AccessToken
	next.TokenType = firstNonEmpty(fields.TokenType, session.TokenType, "Bearer")
	next.ExpiresAt = upstreamRateSessionExpiry(fields, time.Now())
	if fields.RefreshToken != "" {
		next.RefreshToken = fields.RefreshToken
	}
	if rotated := upstreamRateRefreshCookie(response.cookies); rotated != "" {
		next.Cookie = rotated
	}
	return &next, nil
}

type upstreamRateAuthUser struct {
	Id int64 `json:"id"`
}

// upstreamRateAuthFields covers the login and refresh answers of both
// upstreams, wrapped in a data object or not.
type upstreamRateAuthFields struct {
	AccessToken         string                `json:"access_token"`
	AccessTokenCamel    string                `json:"accessToken"`
	RefreshToken        string                `json:"refresh_token"`
	RefreshTokenCamel   string                `json:"refreshToken"`
	TokenType           string                `json:"token_type"`
	AccessExpiresAt     int64                 `json:"access_expires_at"`
	ExpiresAt           int64                 `json:"expires_at"`
	ExpiresIn           int64                 `json:"expires_in"`
	ExpiresInCamel      int64                 `json:"expiresIn"`
	RequireVerification bool                  `json:"require_verification"`
	FlowToken           string                `json:"flow_token"`
	Id                  int64                 `json:"id"`
	User                *upstreamRateAuthUser `json:"user"`
}

type upstreamRateAuthEnvelope struct {
	Success bool                   `json:"success"`
	Message string                 `json:"message"`
	Data    upstreamRateAuthFields `json:"data"`
}

func parseUpstreamRateAuth(body []byte) (upstreamRateAuthFields, bool, string, error) {
	var envelope upstreamRateAuthEnvelope
	if err := common.Unmarshal(body, &envelope); err != nil {
		return upstreamRateAuthFields{}, false, "", err
	}
	var flat upstreamRateAuthFields
	if err := common.Unmarshal(body, &flat); err != nil {
		return upstreamRateAuthFields{}, false, "", err
	}
	data := envelope.Data
	merged := upstreamRateAuthFields{
		AccessToken:         firstNonEmpty(data.AccessToken, data.AccessTokenCamel, flat.AccessToken, flat.AccessTokenCamel),
		RefreshToken:        firstNonEmpty(data.RefreshToken, data.RefreshTokenCamel, flat.RefreshToken, flat.RefreshTokenCamel),
		TokenType:           firstNonEmpty(data.TokenType, flat.TokenType),
		AccessExpiresAt:     firstNonZero(data.AccessExpiresAt, data.ExpiresAt, flat.AccessExpiresAt, flat.ExpiresAt),
		ExpiresIn:           firstNonZero(data.ExpiresIn, data.ExpiresInCamel, flat.ExpiresIn, flat.ExpiresInCamel),
		RequireVerification: data.RequireVerification || flat.RequireVerification,
		FlowToken:           firstNonEmpty(data.FlowToken, flat.FlowToken),
		Id:                  firstNonZero(data.Id, flat.Id),
	}
	if data.User != nil {
		merged.User = data.User
	} else {
		merged.User = flat.User
	}
	if merged.Id == 0 && merged.User != nil {
		merged.Id = merged.User.Id
	}
	return merged, envelope.Success, envelope.Message, nil
}

// upstreamRateResponseHint returns the upstream's own short message, masked, so
// a rejected request can be diagnosed without leaking anything it echoed back.
func upstreamRateResponseHint(body []byte) string {
	var payload struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := common.Unmarshal(body, &payload); err != nil {
		return ""
	}
	message := strings.TrimSpace(payload.Message)
	if message == "" {
		message = strings.TrimSpace(payload.Error)
	}
	if message == "" {
		return ""
	}
	return ": " + maskUpstreamRateError(message)
}

// UpstreamRateSafeError renders an error for an API response with every secret
// masked and the text shortened.
func UpstreamRateSafeError(err error) string {
	if err == nil {
		return ""
	}
	return maskUpstreamRateError(err.Error())
}

func upstreamRateSessionExpiry(fields upstreamRateAuthFields, now time.Time) *int64 {
	if at := fields.AccessExpiresAt; at > 0 {
		if at > upstreamRateExpiryMillisThreshold {
			at /= 1000
		}
		return &at
	}
	if seconds := fields.ExpiresIn; seconds > 0 {
		at := now.Add(time.Duration(seconds) * time.Second).Unix()
		return &at
	}
	at := now.Add(upstreamRateFallbackTTL).Unix()
	return &at
}

func upstreamRateRefreshCookie(cookies []*http.Cookie) string {
	for _, cookie := range cookies {
		if cookie.Name == upstreamRateRefreshCookieName && cookie.Value != "" {
			return cookie.Name + "=" + cookie.Value
		}
	}
	return ""
}

func upstreamRateCookieHeader(cookies []*http.Cookie) string {
	pairs := make([]string, 0, len(cookies))
	for _, cookie := range cookies {
		if cookie.Value == "" {
			continue
		}
		pairs = append(pairs, cookie.Name+"="+cookie.Value)
	}
	return strings.Join(pairs, "; ")
}

type upstreamRateResponse struct {
	statusCode int
	body       []byte
	cookies    []*http.Cookie
}

func upstreamRateSend(method string, target string, header http.Header, body []byte) (*upstreamRateResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), upstreamRateSessionTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	for key, values := range header {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := upstreamRateSessionClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, upstreamRateMaxBodyBytes))
	if err != nil {
		return nil, err
	}
	return &upstreamRateResponse{statusCode: response.StatusCode, body: payload, cookies: response.Cookies()}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func firstNonZero(values ...int64) int64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}
