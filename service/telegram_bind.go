package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

const telegramBindTTL = 10 * time.Minute

var (
	ErrTelegramBotNotConfigured = errors.New("Telegram bot is not configured by the administrator")
	ErrTelegramNotBound         = errors.New("Telegram account is not bound")
)

type telegramBindSession struct {
	userID    int
	expiresAt time.Time
}

var telegramBindStore = struct {
	sync.Mutex
	sessions map[string]telegramBindSession
}{sessions: make(map[string]telegramBindSession)}

// TelegramWebhookUpdate 是 Telegram 推送给 webhook 的最小更新结构。
type TelegramWebhookUpdate struct {
	Message *TelegramWebhookMessage `json:"message"`
}

type TelegramWebhookMessage struct {
	Chat TelegramWebhookChat `json:"chat"`
	From TelegramWebhookUser `json:"from"`
	Text string              `json:"text"`
}

type TelegramWebhookChat struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type TelegramWebhookUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

func telegramBotToken() string {
	return strings.TrimSpace(system_setting.TelegramNotifyBotToken)
}

func normalizeTelegramBotUsername(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "https://t.me/")
	name = strings.TrimPrefix(name, "http://t.me/")
	name = strings.TrimPrefix(name, "@")
	name = strings.TrimPrefix(name, "t.me/")
	return strings.TrimSpace(name)
}

// TelegramWebhookSecret 由机器人 Token 派生 webhook 校验密钥，避免额外配置项。
func TelegramWebhookSecret() string {
	token := telegramBotToken()
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:16])
}

func VerifyTelegramWebhookSecret(secret string) bool {
	expected := TelegramWebhookSecret()
	if expected == "" || secret == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(secret), []byte(expected)) == 1
}

func telegramAPICall(botToken string, method string, form url.Values) error {
	req, err := http.NewRequest(http.MethodPost, telegramAPIBase+"/bot"+botToken+"/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create telegram request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "NewAPI-Telegram-Notify/1.0")

	resp, err := GetHttpClient().Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s request failed: %v", method, err)
	}
	defer resp.Body.Close()

	body := struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}{}
	if err := common.DecodeJson(resp.Body, &body); err != nil {
		return fmt.Errorf("failed to decode telegram response: %v", err)
	}
	if !body.OK {
		if body.Description == "" {
			return fmt.Errorf("telegram %s failed with status code: %d", method, resp.StatusCode)
		}
		return fmt.Errorf("telegram %s failed: %s", method, body.Description)
	}
	return nil
}

func getTelegramBotUsername(botToken string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, telegramAPIBase+"/bot"+botToken+"/getMe", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "NewAPI-Telegram-Notify/1.0")
	resp, err := GetHttpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("telegram getMe request failed: %v", err)
	}
	defer resp.Body.Close()

	var body struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			Username string `json:"username"`
		} `json:"result"`
	}
	if err := common.DecodeJson(resp.Body, &body); err != nil {
		return "", err
	}
	if !body.OK {
		return "", fmt.Errorf("telegram getMe failed: %s", body.Description)
	}
	return strings.TrimSpace(body.Result.Username), nil
}

// ConfigureTelegramWebhook 让 Telegram 把机器人消息推送到本站 webhook。
func ConfigureTelegramWebhook() error {
	botToken := telegramBotToken()
	if botToken == "" {
		return nil
	}
	secret := TelegramWebhookSecret()
	if secret == "" {
		return nil
	}
	form := url.Values{}
	form.Set("url", PaymentReturnURL("/api/telegram/webhook"))
	form.Set("secret_token", secret)
	form.Set("allowed_updates", `["message"]`)
	return telegramAPICall(botToken, "setWebhook", form)
}

// CreateTelegramBindLink 生成一次性绑定链接，用户打开后在机器人中点击开始即可完成绑定。
func CreateTelegramBindLink(userID int) (string, int, error) {
	botToken := telegramBotToken()
	if botToken == "" {
		return "", 0, ErrTelegramBotNotConfigured
	}
	botUsername := normalizeTelegramBotUsername(system_setting.TelegramNotifyBotName)
	if botUsername == "" {
		username, err := getTelegramBotUsername(botToken)
		if err != nil || username == "" {
			return "", 0, ErrTelegramBotNotConfigured
		}
		botUsername = username
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", 0, err
	}
	token := hex.EncodeToString(raw)

	now := time.Now()
	telegramBindStore.Lock()
	for key, session := range telegramBindStore.sessions {
		if now.After(session.expiresAt) {
			delete(telegramBindStore.sessions, key)
		}
	}
	telegramBindStore.sessions[token] = telegramBindSession{
		userID:    userID,
		expiresAt: now.Add(telegramBindTTL),
	}
	telegramBindStore.Unlock()

	// 后台确保 webhook 指向本站，失败不影响返回绑定链接。
	go func() {
		if err := ConfigureTelegramWebhook(); err != nil {
			common.SysError(common.LogText("failed to configure telegram webhook: %s", err.Error()))
		}
	}()

	return fmt.Sprintf("https://t.me/%s?start=%s", botUsername, token), int(telegramBindTTL.Seconds()), nil
}

func consumeTelegramBindSession(token string) (int, bool) {
	telegramBindStore.Lock()
	defer telegramBindStore.Unlock()
	session, ok := telegramBindStore.sessions[token]
	if !ok {
		return 0, false
	}
	delete(telegramBindStore.sessions, token)
	if time.Now().After(session.expiresAt) {
		return 0, false
	}
	return session.userID, true
}

// ProcessTelegramWebhookUpdate 处理机器人收到的 /start <token> 消息并完成绑定。
func ProcessTelegramWebhookUpdate(update TelegramWebhookUpdate) error {
	if update.Message == nil {
		return nil
	}
	botToken := telegramBotToken()
	if botToken == "" {
		return ErrTelegramBotNotConfigured
	}
	chatID := update.Message.Chat.ID
	if chatID == 0 {
		return nil
	}

	fields := strings.Fields(strings.TrimSpace(update.Message.Text))
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/start") {
		return nil
	}

	reply := func(text string) {
		if err := sendTelegramNotify(botToken, strconv.FormatInt(chatID, 10), dto.Notify{Content: text}); err != nil {
			common.SysError(common.LogText("failed to reply telegram bind message: %s", err.Error()))
		}
	}

	if len(fields) < 2 {
		reply("请回到网站点击“一键绑定 Telegram”，再通过按钮打开机器人完成绑定。")
		return nil
	}

	userID, ok := consumeTelegramBindSession(fields[1])
	if !ok {
		reply("绑定链接已失效，请回到网站重新点击“一键绑定 Telegram”。")
		return nil
	}

	user, err := model.GetUserById(userID, true)
	if err != nil {
		common.SysError(common.LogText("failed to load user %d for telegram bind: %s", userID, err.Error()))
		reply("绑定失败，请稍后重试。")
		return err
	}

	settings := user.GetSetting()
	username := strings.TrimSpace(update.Message.From.Username)
	if username == "" {
		username = strings.TrimSpace(update.Message.Chat.Username)
	}
	settings.TelegramChatId = strconv.FormatInt(chatID, 10)
	settings.TelegramUsername = username
	// 绑定的是站点机器人，清掉用户自定义机器人令牌避免发错机器人。
	settings.TelegramBotToken = ""
	if err := model.UpdateUserSetting(user.Id, settings); err != nil {
		common.SysError(common.LogText("failed to save telegram bind for user %d: %s", user.Id, err.Error()))
		reply("绑定失败，请稍后重试。")
		return err
	}

	if username != "" {
		reply(fmt.Sprintf("绑定成功！已绑定 Telegram 账号 @%s，请返回网站查看。", username))
	} else {
		reply("绑定成功！请返回网站查看。")
	}
	return nil
}

func GetTelegramBindState(userID int) (bool, string, error) {
	user, err := model.GetUserById(userID, true)
	if err != nil {
		return false, "", err
	}
	settings := user.GetSetting()
	return strings.TrimSpace(settings.TelegramChatId) != "", settings.TelegramUsername, nil
}

func UnbindTelegramForUser(userID int) error {
	user, err := model.GetUserById(userID, true)
	if err != nil {
		return err
	}
	settings := user.GetSetting()
	settings.TelegramChatId = ""
	settings.TelegramUsername = ""
	settings.TelegramBotToken = ""
	return model.UpdateUserSetting(user.Id, settings)
}

func SendTelegramTestNotify(userID int) error {
	user, err := model.GetUserById(userID, true)
	if err != nil {
		return err
	}
	settings := user.GetSetting()
	botToken := strings.TrimSpace(settings.TelegramBotToken)
	if botToken == "" {
		botToken = telegramBotToken()
	}
	chatID := strings.TrimSpace(settings.TelegramChatId)
	if botToken == "" || chatID == "" {
		return ErrTelegramNotBound
	}
	return sendTelegramNotify(botToken, chatID, dto.Notify{
		Type:    dto.NotifyTypeTelegram,
		Title:   "Telegram 通知测试",
		Content: "这是一条测试消息，钱包预警通知可以正常送达。",
	})
}
