package controller

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

func CreateTelegramBindLink(c *gin.Context) {
	link, expiresIn, err := service.CreateTelegramBindLink(c.GetInt("id"))
	if err != nil {
		if errors.Is(err, service.ErrTelegramBotNotConfigured) {
			common.ApiErrorT(c, "Telegram bot is not configured by the administrator")
			return
		}
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"bind_url":   link,
		"expires_in": expiresIn,
	})
}

func GetTelegramBindStatus(c *gin.Context) {
	bound, username, err := service.GetTelegramBindState(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"bound":    bound,
		"username": username,
	})
}

func UnbindTelegram(c *gin.Context) {
	if err := service.UnbindTelegramForUser(c.GetInt("id")); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func SendTelegramTestNotify(c *gin.Context) {
	if err := service.SendTelegramTestNotify(c.GetInt("id")); err != nil {
		if errors.Is(err, service.ErrTelegramNotBound) {
			common.ApiErrorT(c, "Please bind your Telegram account first")
			return
		}
		common.SysError(common.LogText("failed to send telegram test notification: %s", err.Error()))
		common.ApiErrorT(c, "Failed to send test notification")
		return
	}
	common.ApiSuccess(c, nil)
}

func TelegramNotifyWebhook(c *gin.Context) {
	if !service.VerifyTelegramWebhookSecret(c.GetHeader("X-Telegram-Bot-Api-Secret-Token")) {
		c.JSON(http.StatusUnauthorized, gin.H{"ok": false})
		return
	}
	var update service.TelegramWebhookUpdate
	if err := common.DecodeJson(c.Request.Body, &update); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false})
		return
	}
	if err := service.ProcessTelegramWebhookUpdate(update); err != nil {
		common.SysError(common.LogText("failed to process telegram webhook update: %s", err.Error()))
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
