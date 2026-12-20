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
	channelProbeMaxErrorLength = 2000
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
// group, use the probe model configured for that group and send one minimal
// chat request through the local gateway so the round-trip latency and token
// usage can be recorded.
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

type probeAttemptResult struct {
	success          bool
	statusCode       int
	latencyMs        int64
	promptTokens     int
	completionTokens int
	totalTokens      int
	errMsg           string
}

// probeChannelGroup probes the group with the single model configured for it.
func probeChannelGroup(ctx context.Context, client *http.Client, baseURL, group, trigger string) bool {
	modelName := strings.TrimSpace(operation_setting.GetChannelStatusSetting().MonitoredModels[group])
	entry := &model.ChannelProbeLog{
		GroupName:    group,
		Trigger:      trigger,
		Model:        modelName,
		AttemptCount: 1,
	}
	if modelName == "" {
		entry.ErrorMessage = "no probe model configured for group"
		saveProbeLog(entry)
		return false
	}
	token, err := model.FindProbeTokenForGroup(group, modelName)
	if err != nil {
		entry.ErrorMessage = "no api key available for model: " + err.Error()
		saveProbeLog(entry)
		return false
	}
	result := executeChannelProbeRequest(ctx, client, baseURL, token, modelName)
	entry.Success = result.success
	entry.TokenId = token.Id
	entry.TokenName = token.Name
	entry.ApiKey = "sk-" + token.GetMaskedKey()
	entry.StatusCode = result.statusCode
	entry.LatencyMs = result.latencyMs
	entry.PromptTokens = result.promptTokens
	entry.CompletionTokens = result.completionTokens
	entry.TotalTokens = result.totalTokens
	if !result.success {
		entry.ErrorMessage = result.errMsg
	}
	saveProbeLog(entry)
	return result.success
}

func executeChannelProbeRequest(ctx context.Context, client *http.Client, baseURL string, token *model.Token, modelName string) probeAttemptResult {
	var result probeAttemptResult
	reqBody, err := common.Marshal(map[string]any{
		"model":      modelName,
		"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		"max_tokens": 1,
		"stream":     false,
	})
	if err != nil {
		result.errMsg = shortenProbeError("build request failed: " + err.Error())
		return result
	}
	url := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		result.errMsg = shortenProbeError("build request failed: " + err.Error())
		return result
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-"+token.GetFullKey())

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		result.latencyMs = time.Since(start).Milliseconds()
		result.errMsg = shortenProbeError("request failed: " + err.Error())
		return result
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, channelProbeMaxBodyBytes))
	result.latencyMs = time.Since(start).Milliseconds()
	result.statusCode = resp.StatusCode
	if readErr != nil {
		result.errMsg = shortenProbeError("read response failed: " + readErr.Error())
		return result
	}

	var parsed channelProbeChatResponse
	parseErr := common.DecodeJson(bytes.NewReader(body), &parsed)
	if parsed.Usage != nil {
		result.promptTokens = parsed.Usage.PromptTokens
		result.completionTokens = parsed.Usage.CompletionTokens
		result.totalTokens = parsed.Usage.TotalTokens
		if result.totalTokens == 0 {
			result.totalTokens = result.promptTokens + result.completionTokens
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		result.errMsg = formatProbeHTTPError(resp.StatusCode, &parsed, body)
		return result
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		result.errMsg = formatProbeResponseError("api error: ", parsed.Error.Message, body)
		return result
	}
	if parseErr != nil {
		result.errMsg = formatProbeResponseError("invalid response body: ", parseErr.Error(), body)
		return result
	}
	result.success = true
	return result
}

func formatProbeHTTPError(statusCode int, parsed *channelProbeChatResponse, body []byte) string {
	parts := []string{fmt.Sprintf("HTTP %d", statusCode)}
	if parsed != nil && parsed.Error != nil && parsed.Error.Message != "" {
		parts = append(parts, parsed.Error.Message)
	}
	if text := strings.TrimSpace(string(body)); text != "" {
		parts = append(parts, "body: "+text)
	}
	return shortenProbeError(strings.Join(parts, " | "))
}

func formatProbeResponseError(prefix, message string, body []byte) string {
	out := prefix + message
	if text := strings.TrimSpace(string(body)); text != "" && text != message {
		out += " | body: " + text
	}
	return shortenProbeError(out)
}

func saveProbeLog(entry *model.ChannelProbeLog) {
	if err := model.SaveChannelProbeLog(entry); err != nil {
		common.SysError(common.LogText("failed to save channel probe log: %v", err))
	}
}

func shortenProbeError(message string) string {
	return truncateProbeText(message, channelProbeMaxErrorLength)
}

func truncateProbeText(message string, limit int) string {
	message = strings.TrimSpace(message)
	runes := []rune(message)
	if len(runes) <= limit {
		return message
	}
	return string(runes[:limit])
}
