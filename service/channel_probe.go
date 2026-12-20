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
	channelProbeMaxBodyBytes    = 64 * 1024
	channelProbeMaxDetailLength = 8000
)

type channelProbeChatResponse struct {
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Choices []struct{} `json:"choices"`
	Error   *struct{}  `json:"error"`
}

// RunChannelProbe probes every configured group once: the model configured for
// the group is tried first, then the remaining eligible chat models in
// ascending price order, stopping at the first success.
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
		models := probeCandidateModels(group, setting.MonitoredModels[group])
		if probeChannelGroup(ctx, client, baseURL, group, trigger, models) {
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

func probeCandidateModels(group, configured string) []string {
	candidates := make([]string, 0)
	configured = strings.TrimSpace(configured)
	if configured != "" {
		candidates = append(candidates, configured)
	}
	for _, name := range model.ChatModelsForGroup(group) {
		if name != configured {
			candidates = append(candidates, name)
		}
	}
	return candidates
}

func probeChannelGroup(ctx context.Context, client *http.Client, baseURL, group, trigger string, models []string) bool {
	entry := &model.ChannelProbeLog{GroupName: group, Trigger: trigger}
	if len(models) == 0 {
		entry.ErrorMessage = "no available chat model for group"
		saveProbeLog(entry)
		return false
	}

	var failures strings.Builder
	for i, candidate := range models {
		if ctx.Err() != nil {
			entry.ErrorMessage = "probe cancelled"
			break
		}
		// A failed attempt must not carry its token or usage into the next model.
		entry = &model.ChannelProbeLog{
			GroupName: group, Trigger: trigger, Model: candidate,
			AttemptCount: i + 1, Fallback: i > 0,
		}
		token, err := model.FindProbeTokenForGroup(group, candidate)
		if err != nil {
			entry.ErrorMessage = "no eligible root-owned channel-probe token for group"
		} else {
			entry.TokenId = token.Id
			entry.TokenName = token.Name
			entry.ApiKey = "sk-" + token.GetMaskedKey()
			executeChannelProbeRequest(ctx, client, baseURL, token, entry)
		}
		if entry.Success {
			break
		}
		if failures.Len() < channelProbeMaxDetailLength {
			fmt.Fprintf(&failures, "#%d model=%q status=%d latency=%dms error=%s\n",
				entry.AttemptCount, candidate, entry.StatusCode, entry.LatencyMs, entry.ErrorMessage)
		}
	}
	entry.FailedAttempts = truncateProbeText(failures.String(), channelProbeMaxDetailLength)
	if !entry.Success && entry.Fallback && ctx.Err() == nil {
		entry.ErrorMessage = fmt.Sprintf("all %d candidate models failed; last model %s: %s",
			entry.AttemptCount, entry.Model, entry.ErrorMessage)
	}
	saveProbeLog(entry)
	return entry.Success
}

func executeChannelProbeRequest(ctx context.Context, client *http.Client, baseURL string, token *model.Token, entry *model.ChannelProbeLog) {
	reqBody, err := common.Marshal(map[string]any{
		"model":      entry.Model,
		"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		"max_tokens": 1,
		"stream":     false,
	})
	if err != nil {
		entry.ErrorMessage = "could not encode probe request"
		return
	}

	url := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		entry.ErrorMessage = "could not prepare probe request"
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-"+token.GetFullKey())

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		entry.LatencyMs = time.Since(start).Milliseconds()
		entry.ErrorMessage = "probe request failed"
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, channelProbeMaxBodyBytes))
	entry.LatencyMs = time.Since(start).Milliseconds()
	entry.StatusCode = resp.StatusCode
	if err != nil {
		entry.ErrorMessage = "could not read probe response"
		return
	}

	var parsed channelProbeChatResponse
	parseErr := common.Unmarshal(body, &parsed)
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
		return
	}
	if parsed.Error != nil {
		entry.ErrorMessage = "probe returned an API error"
		return
	}
	if parseErr != nil || len(parsed.Choices) == 0 {
		entry.ErrorMessage = "invalid probe response"
		return
	}
	entry.Success = true
}

func saveProbeLog(entry *model.ChannelProbeLog) {
	if err := model.SaveChannelProbeLog(entry); err != nil {
		common.SysError(common.LogText("failed to save channel probe log: %v", err))
	}
}

func truncateProbeText(message string, limit int) string {
	message = strings.TrimSpace(message)
	runes := []rune(message)
	if len(runes) <= limit {
		return message
	}
	return string(runes[:limit])
}
