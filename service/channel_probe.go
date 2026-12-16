package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

const (
	channelProbeRequestTimeout = 30 * time.Second
	channelProbeMaxErrorLength = 500
	channelProbeMaxBodyBytes   = 64 * 1024
)

type channelProbeChatResponse struct {
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// RunChannelProbe probes every configured group once: find an API key for the
// group, pick the group's cheapest chat model and send one minimal chat request
// through the local gateway so the round-trip latency and token usage can be
// recorded.
func RunChannelProbe(ctx context.Context, trigger string) (map[string]any, error) {
	setting := operation_setting.GetChannelStatusSetting()
	summary := map[string]any{
		"trigger":   trigger,
		"groups":    len(setting.MonitoredGroups),
		"succeeded": 0,
		"failed":    0,
	}
	if len(setting.MonitoredGroups) == 0 {
		return summary, nil
	}
	baseURL := channelProbeBaseURL()
	client := &http.Client{Timeout: channelProbeRequestTimeout}
	for _, group := range setting.MonitoredGroups {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		if probeChannelGroup(ctx, client, baseURL, group, trigger) {
			summary["succeeded"] = summary["succeeded"].(int) + 1
		} else {
			summary["failed"] = summary["failed"].(int) + 1
		}
	}
	return summary, nil
}

func channelProbeBaseURL() string {
	port := os.Getenv("PORT")
	if port == "" {
		port = strconv.Itoa(*common.Port)
	}
	return "http://127.0.0.1:" + port
}

func probeChannelGroup(ctx context.Context, client *http.Client, baseURL, group, trigger string) bool {
	entry := &model.ChannelProbeLog{GroupName: group, Trigger: trigger}
	models := model.CheapestModelsForGroup(group)
	if len(models) == 0 {
		entry.ErrorMessage = "no available chat model for group"
		saveProbeLog(entry)
		return false
	}

	var token *model.Token
	var modelName string
	var tokenErr error
	for _, candidate := range models {
		found, err := model.FindProbeTokenForGroup(group, candidate)
		if err != nil {
			tokenErr = err
			continue
		}
		token = found
		modelName = candidate
		break
	}
	if token == nil {
		entry.Model = models[0]
		if tokenErr != nil {
			entry.ErrorMessage = shortenProbeError(tokenErr.Error())
		} else {
			entry.ErrorMessage = "no api key available for group"
		}
		saveProbeLog(entry)
		return false
	}

	entry.Model = modelName
	entry.TokenId = token.Id
	entry.TokenName = token.Name
	entry.ApiKey = "sk-" + token.GetMaskedKey()

	reqBody, err := common.Marshal(map[string]any{
		"model":      modelName,
		"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		"max_tokens": 1,
		"stream":     false,
	})
	if err != nil {
		entry.ErrorMessage = shortenProbeError(err.Error())
		saveProbeLog(entry)
		return false
	}

	url := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		entry.ErrorMessage = shortenProbeError(err.Error())
		saveProbeLog(entry)
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-"+token.GetFullKey())

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		entry.LatencyMs = time.Since(start).Milliseconds()
		entry.ErrorMessage = shortenProbeError(err.Error())
		saveProbeLog(entry)
		return false
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, channelProbeMaxBodyBytes))
	entry.LatencyMs = time.Since(start).Milliseconds()
	entry.StatusCode = resp.StatusCode
	if err != nil {
		entry.ErrorMessage = shortenProbeError("read response failed: " + err.Error())
		saveProbeLog(entry)
		return false
	}

	var parsed channelProbeChatResponse
	parseErr := common.DecodeJson(bytes.NewReader(body), &parsed)
	if parsed.Usage != nil {
		entry.PromptTokens = parsed.Usage.PromptTokens
		entry.CompletionTokens = parsed.Usage.CompletionTokens
		entry.TotalTokens = parsed.Usage.TotalTokens
		if entry.TotalTokens == 0 {
			entry.TotalTokens = entry.PromptTokens + entry.CompletionTokens
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		message := ""
		if parsed.Error != nil {
			message = parsed.Error.Message
		}
		if message == "" {
			message = strings.TrimSpace(string(body))
		}
		if message == "" {
			message = fmt.Sprintf("request failed with status %d", resp.StatusCode)
		}
		entry.ErrorMessage = shortenProbeError(message)
		saveProbeLog(entry)
		return false
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		entry.ErrorMessage = shortenProbeError(parsed.Error.Message)
		saveProbeLog(entry)
		return false
	}
	if parseErr != nil {
		entry.ErrorMessage = shortenProbeError("invalid response body: " + parseErr.Error())
		saveProbeLog(entry)
		return false
	}
	entry.Success = true
	saveProbeLog(entry)
	return true
}

func saveProbeLog(entry *model.ChannelProbeLog) {
	if err := model.SaveChannelProbeLog(entry); err != nil {
		common.SysError(common.LogText("failed to save channel probe log: %v", err))
	}
}

func shortenProbeError(message string) string {
	message = strings.TrimSpace(message)
	if len(message) <= channelProbeMaxErrorLength {
		return message
	}
	runes := []rune(message)
	if len(runes) <= channelProbeMaxErrorLength {
		return message
	}
	return string(runes[:channelProbeMaxErrorLength])
}
