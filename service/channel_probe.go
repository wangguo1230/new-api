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
	channelProbeRequestTimeout  = 30 * time.Second
	channelProbeMaxErrorLength  = 2000
	channelProbeMaxDetailLength = 8000
	channelProbeMaxBodyBytes    = 64 * 1024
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

type probeAttemptResult struct {
	success          bool
	statusCode       int
	latencyMs        int64
	promptTokens     int
	completionTokens int
	totalTokens      int
	errMsg           string
}

// probeChannelGroup tries the group's cheapest chat model first. When an
// attempt fails it falls back to the next cheaper model until one succeeds or
// every candidate has been tried, recording the failed attempts for diagnosis.
func probeChannelGroup(ctx context.Context, client *http.Client, baseURL, group, trigger string) bool {
	entry := &model.ChannelProbeLog{GroupName: group, Trigger: trigger}
	models := model.CheapestModelsForGroup(group)
	if len(models) == 0 {
		entry.ErrorMessage = "no available chat model for group"
		saveProbeLog(entry)
		return false
	}

	failedDetails := make([]string, 0, len(models))
	var lastResult probeAttemptResult
	var lastToken *model.Token
	var lastModel string
	attempts := 0

	for _, candidate := range models {
		attempts++
		if err := ctx.Err(); err != nil {
			lastResult = probeAttemptResult{errMsg: "probe cancelled: " + err.Error()}
			lastModel = candidate
			failedDetails = append(failedDetails, fmt.Sprintf("#%d model=%s status=0 latency=0ms error=%s", attempts, candidate, lastResult.errMsg))
			break
		}
		token, err := model.FindProbeTokenForGroup(group, candidate)
		if err != nil {
			message := "no api key available for model: " + err.Error()
			lastResult = probeAttemptResult{errMsg: message}
			lastToken = nil
			lastModel = candidate
			failedDetails = append(failedDetails, fmt.Sprintf("#%d model=%s status=0 latency=0ms error=%s", attempts, candidate, message))
			continue
		}
		result := executeChannelProbeRequest(ctx, client, baseURL, token, candidate)
		if result.success {
			entry.Success = true
			entry.Model = candidate
			entry.TokenId = token.Id
			entry.TokenName = token.Name
			entry.ApiKey = "sk-" + token.GetMaskedKey()
			entry.StatusCode = result.statusCode
			entry.LatencyMs = result.latencyMs
			entry.PromptTokens = result.promptTokens
			entry.CompletionTokens = result.completionTokens
			entry.TotalTokens = result.totalTokens
			entry.AttemptCount = attempts
			entry.Fallback = attempts > 1
			entry.FailedAttempts = joinProbeAttemptDetails(failedDetails)
			saveProbeLog(entry)
			return true
		}
		failedDetails = append(failedDetails, fmt.Sprintf("#%d model=%s status=%d latency=%dms error=%s", attempts, candidate, result.statusCode, result.latencyMs, result.errMsg))
		lastResult = result
		lastToken = token
		lastModel = candidate
	}

	entry.Model = lastModel
	entry.AttemptCount = attempts
	entry.Fallback = attempts > 1
	entry.FailedAttempts = joinProbeAttemptDetails(failedDetails)
	if lastToken != nil {
		entry.TokenId = lastToken.Id
		entry.TokenName = lastToken.Name
		entry.ApiKey = "sk-" + lastToken.GetMaskedKey()
	}
	entry.StatusCode = lastResult.statusCode
	entry.LatencyMs = lastResult.latencyMs
	entry.PromptTokens = lastResult.promptTokens
	entry.CompletionTokens = lastResult.completionTokens
	entry.TotalTokens = lastResult.totalTokens
	entry.ErrorMessage = lastResult.errMsg
	if attempts > 1 {
		entry.ErrorMessage = shortenProbeError(fmt.Sprintf("all %d candidate models failed; last model %s: %s", attempts, lastModel, lastResult.errMsg))
	}
	saveProbeLog(entry)
	return false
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

func joinProbeAttemptDetails(details []string) string {
	if len(details) == 0 {
		return ""
	}
	return truncateProbeText(strings.Join(details, "\n"), channelProbeMaxDetailLength)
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
