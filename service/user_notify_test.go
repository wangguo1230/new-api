package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// A low-balance reminder goes out once, on the charge that takes a wallet or
// subscription balance below the threshold. A balance already below it earns
// nothing more until a top-up lifts it back above the line. The site switch
// and the user's switch both turn reminders off; a user who never chose gets
// them.
func TestQuotaReminderFiresOncePerDrop(t *testing.T) {
	previousEnabled, previousThreshold := common.QuotaRemindEnabled, common.QuotaRemindThreshold
	t.Cleanup(func() {
		common.QuotaRemindEnabled, common.QuotaRemindThreshold = previousEnabled, previousThreshold
	})
	common.QuotaRemindThreshold = 1000
	on, off := true, false
	// changes move the balance from start: negative ones are charges, which
	// may remind; positive ones are top-ups. want holds one entry per charge.
	for _, tc := range []struct {
		name        string
		siteEnabled bool
		setting     dto.UserSetting
		start       int64
		changes     []int64
		want        []bool
	}{
		{
			name:        "never chosen: one reminder per drop, again after a top-up",
			siteEnabled: true,
			start:       1500,
			changes:     []int64{-400, -200, -300, +1500, -1200},
			want:        []bool{false, true, false, true},
		},
		{
			name:        "switched on with its own threshold",
			siteEnabled: true,
			setting:     dto.UserSetting{QuotaWarningEnabled: &on, QuotaWarningThreshold: 5000},
			start:       6000,
			changes:     []int64{-500, -600, -2000},
			want:        []bool{false, true, false},
		},
		{
			name:        "a charge that lands exactly on the threshold does not remind",
			siteEnabled: true,
			start:       1200,
			changes:     []int64{-200, -1},
			want:        []bool{false, true},
		},
		{
			name:        "user switched off",
			siteEnabled: true,
			setting:     dto.UserSetting{QuotaWarningEnabled: &off},
			start:       1500,
			changes:     []int64{-600},
			want:        []bool{false},
		},
		{
			name:    "site switched off",
			setting: dto.UserSetting{QuotaWarningEnabled: &on},
			start:   1500,
			changes: []int64{-600},
			want:    []bool{false},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			common.QuotaRemindEnabled = tc.siteEnabled
			got := make([]bool, 0, len(tc.want))
			balance := tc.start
			for _, change := range tc.changes {
				if change < 0 {
					got = append(got, quotaReminderDue(tc.setting, balance, balance+change))
				}
				balance += change
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// Channel notices go to every enabled administrator whose channel switch is
// on, in that administrator's saved language. Until an administrator chooses,
// root receives them and other administrators do not; other users never do.
func TestChannelNoticesFollowEachAdministratorsSwitch(t *testing.T) {
	previousDB := model.DB
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousNotifyLimit := constant.NotifyLimitCount
	previousClient, previousWorker := httpClient, system_setting.WorkerUrl
	fetch := system_setting.GetFetchSetting()
	previousFetch := *fetch
	t.Cleanup(func() {
		model.DB = previousDB
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		constant.NotifyLimitCount = previousNotifyLimit
		httpClient, system_setting.WorkerUrl = previousClient, previousWorker
		*fetch = previousFetch
	})
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, database.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.User{}))
	model.DB = database
	common.MemoryCacheEnabled, common.RedisEnabled = false, false
	constant.NotifyLimitCount = 100

	var mutex sync.Mutex
	received := map[string][]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload WebhookPayload
		if err := common.DecodeJson(r.Body, &payload); err == nil {
			mutex.Lock()
			recipient := strings.TrimPrefix(r.URL.Path, "/")
			received[recipient] = append(received[recipient], payload.Type+" "+payload.Title)
			mutex.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	httpClient, system_setting.WorkerUrl = server.Client(), ""
	fetch.EnableSSRFProtection = false

	on, off := true, false
	for _, user := range []struct {
		name     string
		role     int
		status   int
		receives *bool
		language string
	}{
		{"root-never-chose", common.RoleRootUser, common.UserStatusEnabled, nil, ""},
		{"root-turned-off", common.RoleRootUser, common.UserStatusEnabled, &off, ""},
		{"admin-never-chose", common.RoleAdminUser, common.UserStatusEnabled, nil, ""},
		{"admin-turned-on", common.RoleAdminUser, common.UserStatusEnabled, &on, "zhCN"},
		{"disabled-admin-turned-on", common.RoleAdminUser, common.UserStatusDisabled, &on, ""},
		{"user-with-switch-stored-on", common.RoleCommonUser, common.UserStatusEnabled, &on, ""},
	} {
		setting, err := common.Marshal(dto.UserSetting{
			NotifyType:           dto.NotifyTypeWebhook,
			WebhookUrl:           server.URL + "/" + user.name,
			ChannelNotifyEnabled: user.receives,
			Language:             user.language,
		})
		require.NoError(t, err)
		require.NoError(t, database.Create(&model.User{Username: user.name, Role: user.role, Status: user.status, Setting: string(setting), AffCode: user.name}).Error)
	}
	channel := &model.Channel{Name: "notice-review", Key: "fixture-key", Type: 1, Status: common.ChannelStatusEnabled, Group: "default", Models: "test-model"}
	require.NoError(t, channel.Insert())

	DisableChannel(types.ChannelError{ChannelId: channel.Id, ChannelName: channel.Name, AutoBan: true}, "upstream failed")
	EnableChannel(channel.Id, "", channel.Name)
	NotifyChannelWatchers(dto.NotifyTypeChannelTest, func(lang string) (string, string) {
		return i18n.Translate(lang, i18n.MsgChannelTestCompletedSubject), i18n.Translate(lang, i18n.MsgChannelTestCompletedContent)
	})

	disabledType := formatNotifyType(channel.Id, common.ChannelStatusAutoDisabled)
	enabledType := formatNotifyType(channel.Id, common.ChannelStatusEnabled)
	assert.Equal(t, map[string][]string{
		"root-never-chose": {
			fmt.Sprintf(`%s Channel "notice-review" (#%d) has been disabled`, disabledType, channel.Id),
			fmt.Sprintf(`%s Channel "notice-review" (#%d) has been enabled`, enabledType, channel.Id),
			"channel_test Channel test completed",
		},
		"admin-turned-on": {
			fmt.Sprintf("%s 通道「notice-review」（#%d）已被禁用", disabledType, channel.Id),
			fmt.Sprintf("%s 通道「notice-review」（#%d）已被启用", enabledType, channel.Id),
			"channel_test 通道测试完成",
		},
	}, received)
}

// A Telegram notice goes through the user's bot to the configured chat, with
// the template value filled in, and a Telegram error response becomes an error.
func TestTelegramNotifySendsMessageToChat(t *testing.T) {
	previousClient, previousBase := httpClient, telegramAPIBase
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousNotifyLimit := constant.NotifyLimitCount
	fetch := system_setting.GetFetchSetting()
	previousFetch := *fetch
	t.Cleanup(func() {
		httpClient, telegramAPIBase = previousClient, previousBase
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		constant.NotifyLimitCount = previousNotifyLimit
		*fetch = previousFetch
	})
	common.MemoryCacheEnabled, common.RedisEnabled = false, false
	constant.NotifyLimitCount = 100

	var mutex sync.Mutex
	ok, description := true, ""
	var gotPath string
	var gotForm url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mutex.Lock()
		gotPath, gotForm = r.URL.Path, r.Form
		replyOK, replyDescription := ok, description
		mutex.Unlock()
		_, _ = fmt.Fprintf(w, `{"ok":%t,"description":%q}`, replyOK, replyDescription)
	}))
	t.Cleanup(server.Close)
	httpClient, telegramAPIBase = server.Client(), server.URL
	fetch.EnableSSRFProtection = false

	setting := dto.UserSetting{
		NotifyType:       dto.NotifyTypeTelegram,
		TelegramBotToken: "123456:ABC-DEF",
		TelegramChatId:   "-1001234567890",
	}
	notify := dto.NewNotify(dto.NotifyTypeQuotaExceed, "Low balance", "Balance is {{value}}", []any{"12"})
	require.NoError(t, NotifyUser(7001, "", setting, notify))

	mutex.Lock()
	path, form := gotPath, gotForm
	mutex.Unlock()
	assert.Equal(t, "/bot123456:ABC-DEF/sendMessage", path)
	assert.Equal(t, "-1001234567890", form.Get("chat_id"))
	assert.Equal(t, "Low balance\n\nBalance is 12", form.Get("text"))

	mutex.Lock()
	ok, description = false, "chat not found"
	mutex.Unlock()
	err := NotifyUser(7001, "", setting, notify)
	require.ErrorContains(t, err, "chat not found")

	previousNotifyBotToken := system_setting.TelegramNotifyBotToken
	t.Cleanup(func() { system_setting.TelegramNotifyBotToken = previousNotifyBotToken })
	system_setting.TelegramNotifyBotToken = "999999:NOTIFY-BOT"
	sharedBotSetting := dto.UserSetting{
		NotifyType:     dto.NotifyTypeTelegram,
		TelegramChatId: "-1001234567890",
	}
	mutex.Lock()
	ok = true
	mutex.Unlock()
	require.NoError(t, NotifyUser(7001, "", sharedBotSetting, notify))
	mutex.Lock()
	path, form = gotPath, gotForm
	mutex.Unlock()
	assert.Equal(t, "/bot999999:NOTIFY-BOT/sendMessage", path)
	assert.Equal(t, "-1001234567890", form.Get("chat_id"))
}

// A test notice only reaches the target the user already saved for the
// requested method, and a method without a saved target fails instead of
// quietly reporting success.
func TestSendUserTestNotifyUsesSavedTarget(t *testing.T) {
	previousDB := model.DB
	previousClient, previousBase := httpClient, telegramAPIBase
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousBotToken := system_setting.TelegramNotifyBotToken
	previousSMTPServer, previousSMTPAccount, previousSMTPFrom := common.SMTPServer, common.SMTPAccount, common.SMTPFrom
	fetch := system_setting.GetFetchSetting()
	previousFetch := *fetch
	common.OptionMapRWMutex.Lock()
	previousOptions := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		model.DB = previousDB
		httpClient, telegramAPIBase = previousClient, previousBase
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		system_setting.TelegramNotifyBotToken = previousBotToken
		common.SMTPServer, common.SMTPAccount, common.SMTPFrom = previousSMTPServer, previousSMTPAccount, previousSMTPFrom
		*fetch = previousFetch
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previousOptions
		common.OptionMapRWMutex.Unlock()
	})
	common.MemoryCacheEnabled, common.RedisEnabled = false, false
	system_setting.TelegramNotifyBotToken = "999999:NOTIFY-BOT"
	common.SMTPServer, common.SMTPAccount, common.SMTPFrom = "", "", ""
	fetch.EnableSSRFProtection = false

	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, database.AutoMigrate(&model.User{}))
	model.DB = database

	var mutex sync.Mutex
	var telegramPath, telegramChat, webhookTitle string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			_ = r.ParseForm()
			telegramPath, telegramChat = r.URL.Path, r.Form.Get("chat_id")
			_, _ = fmt.Fprint(w, `{"ok":true}`)
			return
		}
		var payload WebhookPayload
		if err := common.DecodeJson(r.Body, &payload); err == nil {
			webhookTitle = payload.Title
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	httpClient, telegramAPIBase = server.Client(), server.URL

	telegramSetting, err := common.Marshal(dto.UserSetting{NotifyType: dto.NotifyTypeTelegram, TelegramChatId: "-1001234567890"})
	require.NoError(t, err)
	webhookSetting, err := common.Marshal(dto.UserSetting{NotifyType: dto.NotifyTypeWebhook, WebhookUrl: server.URL + "/hook"})
	require.NoError(t, err)
	telegramUser := model.User{Username: "telegram-user", AffCode: "telegram-user", Status: common.UserStatusEnabled, Setting: string(telegramSetting)}
	require.NoError(t, database.Create(&telegramUser).Error)
	webhookUser := model.User{Username: "webhook-user", AffCode: "webhook-user", Status: common.UserStatusEnabled, Setting: string(webhookSetting)}
	require.NoError(t, database.Create(&webhookUser).Error)
	accountEmailUser := model.User{Username: "account-email-user", AffCode: "account-email-user", Status: common.UserStatusEnabled, Email: "me@example.com"}
	require.NoError(t, database.Create(&accountEmailUser).Error)
	emptyUser := model.User{Username: "empty-user", AffCode: "empty-user", Status: common.UserStatusEnabled}
	require.NoError(t, database.Create(&emptyUser).Error)

	require.NoError(t, SendUserTestNotify(telegramUser.Id, dto.NotifyTypeTelegram))
	mutex.Lock()
	path, chat := telegramPath, telegramChat
	mutex.Unlock()
	assert.Equal(t, "/bot999999:NOTIFY-BOT/sendMessage", path)
	assert.Equal(t, "-1001234567890", chat)

	require.NoError(t, SendUserTestNotify(webhookUser.Id, dto.NotifyTypeWebhook))
	mutex.Lock()
	title := webhookTitle
	mutex.Unlock()
	assert.Equal(t, "通知测试", title)

	// The account email is the target when no notification email is saved, so
	// the failure comes from sending, not from a missing target.
	err = SendUserTestNotify(accountEmailUser.Id, dto.NotifyTypeEmail)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNotifyTargetNotConfigured)

	require.ErrorIs(t, SendUserTestNotify(emptyUser.Id, dto.NotifyTypeEmail), ErrNotifyTargetNotConfigured)
	require.ErrorIs(t, SendUserTestNotify(telegramUser.Id, dto.NotifyTypeBark), ErrNotifyTargetNotConfigured)
	require.ErrorIs(t, SendUserTestNotify(emptyUser.Id, dto.NotifyTypeTelegram), ErrTelegramNotBound)
	require.ErrorIs(t, SendUserTestNotify(telegramUser.Id, "sms"), ErrNotifyTypeNotSupported)
}
