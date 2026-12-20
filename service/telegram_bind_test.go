package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTelegramBindFlowSavesChatAndReplies(t *testing.T) {
	previousDB := model.DB
	previousClient, previousBase := httpClient, telegramAPIBase
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousBotToken, previousBotName := system_setting.TelegramNotifyBotToken, system_setting.TelegramNotifyBotName
	t.Cleanup(func() {
		model.DB = previousDB
		httpClient, telegramAPIBase = previousClient, previousBase
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		system_setting.TelegramNotifyBotToken, system_setting.TelegramNotifyBotName = previousBotToken, previousBotName
	})
	common.MemoryCacheEnabled, common.RedisEnabled = false, false
	system_setting.TelegramNotifyBotToken = "999999:NOTIFY-BOT"
	system_setting.TelegramNotifyBotName = "@songsong_wallet_bot"

	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, database.AutoMigrate(&model.User{}))
	model.DB = database

	setting, err := common.Marshal(dto.UserSetting{NotifyType: dto.NotifyTypeTelegram})
	require.NoError(t, err)
	user := model.User{Username: "bind-owner", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "bind-owner-aff", Setting: string(setting)}
	require.NoError(t, database.Create(&user).Error)

	var mutex sync.Mutex
	var gotPath, gotText, gotChat string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			_ = r.ParseForm()
			mutex.Lock()
			gotPath = r.URL.Path
			gotChat = r.Form.Get("chat_id")
			gotText = r.Form.Get("text")
			mutex.Unlock()
		}
		_, _ = fmt.Fprint(w, `{"ok":true,"result":true}`)
	}))
	t.Cleanup(server.Close)
	httpClient, telegramAPIBase = server.Client(), server.URL

	link, expiresIn, err := CreateTelegramBindLink(user.Id)
	require.NoError(t, err)
	assert.Equal(t, 600, expiresIn)
	assert.Contains(t, link, "https://t.me/songsong_wallet_bot?start=")
	token := strings.TrimPrefix(link, "https://t.me/songsong_wallet_bot?start=")

	update := TelegramWebhookUpdate{Message: &TelegramWebhookMessage{
		Chat: TelegramWebhookChat{ID: 1325969447},
		From: TelegramWebhookUser{ID: 1325969447, Username: "alice_tg"},
		Text: "/start " + token,
	}}
	require.NoError(t, ProcessTelegramWebhookUpdate(update))

	require.NoError(t, database.First(&user, user.Id).Error)
	got := user.GetSetting()
	assert.Equal(t, "1325969447", got.TelegramChatId)
	assert.Equal(t, "alice_tg", got.TelegramUsername)
	assert.Equal(t, "", got.TelegramBotToken)

	mutex.Lock()
	path, chat, text := gotPath, gotChat, gotText
	mutex.Unlock()
	assert.Equal(t, "/bot999999:NOTIFY-BOT/sendMessage", path)
	assert.Equal(t, "1325969447", chat)
	assert.Contains(t, text, "绑定成功")

	// 绑定链接只能使用一次
	require.NoError(t, ProcessTelegramWebhookUpdate(update))
	mutex.Lock()
	text = gotText
	mutex.Unlock()
	assert.Contains(t, text, "已失效")

	bound, username, err := GetTelegramBindState(user.Id)
	require.NoError(t, err)
	assert.True(t, bound)
	assert.Equal(t, "alice_tg", username)

	require.NoError(t, UnbindTelegramForUser(user.Id))
	bound, username, err = GetTelegramBindState(user.Id)
	require.NoError(t, err)
	assert.False(t, bound)
	assert.Equal(t, "", username)

	assert.True(t, VerifyTelegramWebhookSecret(TelegramWebhookSecret()))
	assert.False(t, VerifyTelegramWebhookSecret("wrong"))
}
