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
	client := &http.Client{
		Timeout: channelProbeRequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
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
	for _, candidate := range models {
		found, err := model.FindProbeTokenForGroup(group, candidate)
		if err != nil {
			continue
		}
		token = found
		modelName = candidate
		break
	}
	if token == nil {
		entry.Model = models[0]
		entry.ErrorMessage = "no eligible root-owned channel-probe token for group"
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
		entry.ErrorMessage = "could not encode probe request"
		saveProbeLog(entry)
		return false
	}

	url := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		entry.ErrorMessage = "could not prepare probe request"
		saveProbeLog(entry)
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-"+token.GetFullKey())

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		entry.LatencyMs = time.Since(start).Milliseconds()
		entry.ErrorMessage = "probe request failed"
		saveProbeLog(entry)
		return false
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, channelProbeMaxBodyBytes))
	entry.LatencyMs = time.Since(start).Milliseconds()
	entry.StatusCode = resp.StatusCode
	if err != nil {
		entry.ErrorMessage = "could not read probe response"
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
		// Response bodies can contain echoed authorization data.
		entry.ErrorMessage = fmt.Sprintf("probe returned HTTP %d", resp.StatusCode)
		saveProbeLog(entry)
		return false
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		entry.ErrorMessage = "probe returned an API error"
		saveProbeLog(entry)
		return false
	}
	if parseErr != nil {
		entry.ErrorMessage = "invalid probe response"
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
