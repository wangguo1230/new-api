package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const pelicanPrompt = `Create a single HTML file containing an SVG animation of a pelican riding a bicycle.`

const pelicanMaxSVGBytes = 600 << 10

const pelicanModelTimeout = 3 * time.Minute

var pelicanUnsupportedChannelTypes = []int{
	constant.ChannelTypeMidjourney,
	constant.ChannelTypeMidjourneyPlus,
	constant.ChannelTypeSunoAPI,
	constant.ChannelTypeKling,
	constant.ChannelTypeJimeng,
	constant.ChannelTypeDoubaoVideo,
	constant.ChannelTypeVidu,
	constant.ChannelTypeTaskPlugin,
}

// pelicanNonTextModelMarkers select models that cannot answer the drawing
// prompt, so they are reported as unsupported without spending a call.
var pelicanNonTextModelMarkers = []string{
	"embedding",
	"embed-",
	"rerank",
	"tts",
	"whisper",
	"dall-e",
	"midjourney",
	"stable-diffusion",
	"sdxl",
	"sd3",
	"flux",
	"veo",
	"sora",
	"kling",
	"suno",
	"realtime",
	"moderation",
	"-image",
	"image-",
	"-audio",
}

var pelicanEventHandlerPattern = regexp.MustCompile(`(?i)(?:^|\s)on[a-z]+\s*=`)

var pelicanRunningChannels sync.Map

func acquirePelicanChannel(channelId int) bool {
	value, _ := pelicanRunningChannels.LoadOrStore(channelId, make(chan struct{}, 1))
	lock := value.(chan struct{})
	select {
	case lock <- struct{}{}:
		return true
	default:
		return false
	}
}

func releasePelicanChannel(channelId int) {
	value, ok := pelicanRunningChannels.Load(channelId)
	if !ok {
		return
	}
	<-value.(chan struct{})
}

func pelicanChannelTypeSupported(channelType int) bool {
	for _, unsupported := range pelicanUnsupportedChannelTypes {
		if channelType == unsupported {
			return false
		}
	}
	return true
}

func pelicanModelSupported(modelName string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelName))
	if lower == "" {
		return false
	}
	for _, marker := range pelicanNonTextModelMarkers {
		if strings.Contains(lower, marker) {
			return false
		}
	}
	return true
}

// extractPelicanSVG pulls the first complete SVG element out of a model answer
// and drops anything that could load or run external content.
func extractPelicanSVG(text string) (string, bool) {
	lower := strings.ToLower(text)
	start := strings.Index(lower, "<svg")
	if start < 0 {
		return "", false
	}
	end := strings.LastIndex(lower, "</svg>")
	if end < start {
		return "", false
	}
	svg := strings.TrimSpace(text[start : end+len("</svg>")])
	if svg == "" || len(svg) > pelicanMaxSVGBytes {
		return "", false
	}
	return svg, pelicanSVGIsSafe(svg)
}

func pelicanSVGIsSafe(svg string) bool {
	lower := strings.ToLower(svg)
	forbidden := []string{
		"<script",
		"<foreignobject",
		"<iframe",
		"<object",
		"<embed",
		"<image",
		"<audio",
		"<video",
		"<!doctype",
		"<!entity",
		"@import",
		"javascript:",
		"data:text/html",
		"url(http",
		`href="http`,
		`href='http`,
		`href="//`,
		`href='//`,
		`src="http`,
		`src='http`,
	}
	for _, marker := range forbidden {
		if strings.Contains(lower, marker) {
			return false
		}
	}
	return !pelicanEventHandlerPattern.MatchString(svg)
}

// pelicanResponseText reads the assistant text from a standard OpenAI-format
// chat completion body written by the relay adaptor.
func pelicanResponseText(body []byte) string {
	var payload struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := common.Unmarshal(body, &payload); err != nil || len(payload.Choices) == 0 {
		return ""
	}
	raw := payload.Choices[0].Message.Content
	var text string
	if err := common.Unmarshal(raw, &text); err == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if err := common.Unmarshal(raw, &parts); err == nil {
		var builder strings.Builder
		for _, part := range parts {
			builder.WriteString(part.Text)
		}
		return builder.String()
	}
	return ""
}

type pelicanCallResult struct {
	status     string
	svg        string
	durationMs int64
}

// callPelicanModel sends the prompt to one fixed channel and returns its
// answer. It never retries on another channel and never changes health state.
func callPelicanModel(ctx context.Context, channel *model.Channel, modelName string, testUserID int) pelicanCallResult {
	if !pelicanModelSupported(modelName) {
		return pelicanCallResult{status: model.PelicanStatusUnsupported}
	}

	tik := time.Now()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", nil)
	cache, err := model.GetUserCache(testUserID)
	if err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	cache.WriteContext(c)
	c.Set("id", testUserID)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("channel", channel.Type)
	c.Set("base_url", channel.GetBaseURL())
	group, _ := model.GetUserGroup(testUserID, false)
	c.Set("group", group)
	if newAPIError := middleware.SetupContextForSelectedChannel(c, channel, modelName); newAPIError != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}

	maxTokens := uint(8192)
	stream := false
	// Reasoning models spend the whole output budget on thinking before they
	// emit content, so ask the chat template to answer directly.
	request := &dto.GeneralOpenAIRequest{
		Model:               modelName,
		Stream:              &stream,
		MaxTokens:           &maxTokens,
		MaxCompletionTokens: &maxTokens,
		ChatTemplateKwargs:  json.RawMessage(`{"enable_thinking":false}`),
		Messages: []dto.Message{
			{Role: "user", Content: pelicanPrompt},
		},
	}

	info, err := relaycommon.GenRelayInfo(c, types.RelayFormatOpenAI, request, nil)
	if err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	info.IsChannelTest = true
	info.InitChannelMeta(c)
	if err := helper.ModelMappedHelper(c, info, request); err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	if err := helper.ApplyReasoningModelSuffix(c, info, request); err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	if info.UpstreamModelName != "" {
		request.SetModelName(info.UpstreamModelName)
	}

	adaptor := relay.GetAdaptor(info.ApiType)
	if adaptor == nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	adaptor.Init(info)
	converted, err := adaptor.ConvertOpenAIRequest(c, info, request)
	if err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	jsonData, err := common.Marshal(converted)
	if err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	if len(info.ParamOverride) > 0 {
		jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
		if err != nil {
			return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
		}
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(jsonData))

	resp, err := adaptor.DoRequest(c, info, bytes.NewBuffer(jsonData))
	if err != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	httpResp, ok := resp.(*http.Response)
	if !ok || httpResp == nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	if httpResp.StatusCode != http.StatusOK {
		_ = service.RelayErrorHandler(c.Request.Context(), httpResp, true)
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}
	if _, respErr := adaptor.DoResponse(c, httpResp, info); respErr != nil {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: time.Since(tik).Milliseconds()}
	}

	svg, ok := extractPelicanSVG(pelicanResponseText(w.Body.Bytes()))
	durationMs := time.Since(tik).Milliseconds()
	if !ok {
		return pelicanCallResult{status: model.PelicanStatusFailed, durationMs: durationMs}
	}
	return pelicanCallResult{status: model.PelicanStatusSuccess, svg: svg, durationMs: durationMs}
}

type pelicanRunSummary struct {
	Channels    int `json:"channels"`
	Succeeded   int `json:"succeeded"`
	Failed      int `json:"failed"`
	Unsupported int `json:"unsupported"`
}

// RunPelicanChannel tests every text model of one channel and stores each
// answer. It returns ErrPelicanChannelRunning when the channel is already being
// tested in this process.
func RunPelicanChannel(ctx context.Context, channelId int) (pelicanRunSummary, error) {
	summary := pelicanRunSummary{}
	if !acquirePelicanChannel(channelId) {
		return summary, model.ErrPelicanChannelRunning
	}
	defer releasePelicanChannel(channelId)

	channel, err := model.GetChannelById(channelId, true)
	if err != nil {
		return summary, err
	}
	if !channel.PelicanEnabled {
		return summary, nil
	}
	summary.Channels = 1

	testUserID, err := resolveChannelTestUserID(nil)
	if err != nil {
		return summary, err
	}

	models := channel.GetModels()
	for _, modelName := range models {
		modelName = strings.TrimSpace(modelName)
		if modelName == "" {
			continue
		}
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		// The switch may have been turned off while this run is in flight; stop
		// and do not publish anything for the remaining models.
		if !pelicanChannelEnabled(channelId) {
			return summary, nil
		}

		result := pelicanCallResult{status: model.PelicanStatusUnsupported}
		if pelicanChannelTypeSupported(channel.Type) {
			callCtx, cancel := context.WithTimeout(ctx, pelicanModelTimeout)
			result = callPelicanModel(callCtx, channel, modelName, testUserID)
			cancel()
		}
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		if !pelicanChannelEnabled(channelId) {
			return summary, nil
		}

		artwork := &model.PelicanArtwork{
			ChannelId:  channelId,
			ModelName:  modelName,
			Status:     result.status,
			Svg:        result.svg,
			DurationMs: result.durationMs,
			CreatedAt:  common.GetTimestamp(),
		}
		if err := model.SavePelicanArtwork(artwork); err != nil {
			common.SysLog(common.LogText("failed to save pelican artwork: channel_id=%d model=%s error=%v", channelId, modelName, err))
			continue
		}
		switch result.status {
		case model.PelicanStatusSuccess:
			summary.Succeeded++
		case model.PelicanStatusUnsupported:
			summary.Unsupported++
		default:
			summary.Failed++
		}
	}

	if ctx.Err() == nil {
		nextAt := time.Now().Unix() + int64(model.NormalizePelicanInterval(channel.PelicanIntervalMinutes))*60
		if err := model.SetPelicanNextRun(channelId, nextAt); err != nil {
			common.SysLog(common.LogText("failed to update pelican schedule: channel_id=%d error=%v", channelId, err))
		}
	}
	return summary, nil
}

func pelicanChannelEnabled(channelId int) bool {
	channel, err := model.GetChannelById(channelId, false)
	return err == nil && channel.PelicanEnabled
}

func runPelicanDueChannels(ctx context.Context, report func(processed, total int)) (pelicanRunSummary, error) {
	summary := pelicanRunSummary{}
	channels, err := model.GetDuePelicanChannels(common.GetTimestamp())
	if err != nil {
		return summary, err
	}
	if report != nil {
		report(0, len(channels))
	}
	for i, channel := range channels {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		runSummary, err := RunPelicanChannel(ctx, channel.Id)
		if err != nil && !errors.Is(err, model.ErrPelicanChannelRunning) {
			common.SysLog(common.LogText("pelican test failed: channel_id=%d error=%v", channel.Id, err))
		}
		// A channel that was just tested by a manual trigger keeps its own
		// schedule; only add what this run actually produced.
		if !errors.Is(err, model.ErrPelicanChannelRunning) {
			summary.Channels += runSummary.Channels
			summary.Succeeded += runSummary.Succeeded
			summary.Failed += runSummary.Failed
			summary.Unsupported += runSummary.Unsupported
		}
		if report != nil && ctx.Err() == nil {
			report(i+1, len(channels))
		}
	}
	return summary, nil
}

type pelicanResultItem struct {
	Id         int64  `json:"id"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"created_at"`
	DurationMs int64  `json:"duration_ms"`
}

type pelicanModelItem struct {
	Name    string              `json:"name"`
	Results []pelicanResultItem `json:"results"`
}

type pelicanChannelItem struct {
	Id                     int                `json:"id"`
	Name                   string             `json:"name"`
	PelicanEnabled         bool               `json:"pelican_enabled"`
	PelicanIntervalMinutes int                `json:"pelican_interval_minutes"`
	PelicanNextAt          int64              `json:"pelican_next_at"`
	Models                 []pelicanModelItem `json:"models"`
}

func buildPelicanChannelItems(channels []*model.Channel) ([]pelicanChannelItem, error) {
	items := make([]pelicanChannelItem, 0, len(channels))
	channelIds := make([]int, 0, len(channels))
	for _, channel := range channels {
		channelIds = append(channelIds, channel.Id)
	}
	artworks, err := model.PelicanArtworkList(channelIds)
	if err != nil {
		return nil, err
	}
	// channel id -> model -> newest results (the query is already newest first)
	resultsByChannel := make(map[int]map[string][]pelicanResultItem)
	for _, artwork := range artworks {
		byModel := resultsByChannel[artwork.ChannelId]
		if byModel == nil {
			byModel = make(map[string][]pelicanResultItem)
			resultsByChannel[artwork.ChannelId] = byModel
		}
		if len(byModel[artwork.ModelName]) >= model.PelicanHistoryLimit {
			continue
		}
		byModel[artwork.ModelName] = append(byModel[artwork.ModelName], pelicanResultItem{
			Id:         artwork.Id,
			Status:     artwork.Status,
			CreatedAt:  artwork.CreatedAt,
			DurationMs: artwork.DurationMs,
		})
	}

	for _, channel := range channels {
		seen := make(map[string]struct{})
		names := make([]string, 0)
		for _, modelName := range channel.GetModels() {
			modelName = strings.TrimSpace(modelName)
			if modelName == "" {
				continue
			}
			if _, ok := seen[modelName]; ok {
				continue
			}
			seen[modelName] = struct{}{}
			names = append(names, modelName)
		}
		byModel := resultsByChannel[channel.Id]
		for modelName := range byModel {
			if _, ok := seen[modelName]; ok {
				continue
			}
			seen[modelName] = struct{}{}
			names = append(names, modelName)
		}
		models := make([]pelicanModelItem, 0, len(names))
		for _, modelName := range names {
			results := byModel[modelName]
			if results == nil {
				results = make([]pelicanResultItem, 0)
			}
			models = append(models, pelicanModelItem{Name: modelName, Results: results})
		}
		items = append(items, pelicanChannelItem{
			Id:                     channel.Id,
			Name:                   channel.Name,
			PelicanEnabled:         channel.PelicanEnabled,
			PelicanIntervalMinutes: channel.PelicanIntervalMinutes,
			PelicanNextAt:          channel.PelicanNextAt,
			Models:                 models,
		})
	}
	return items, nil
}

// GetPelicanChannels lists the channels an administrator enabled for display.
// Every signed-in user may read it; it carries no key or upstream address.
func GetPelicanChannels(c *gin.Context) {
	channels, err := model.GetPelicanEnabledChannels()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items, err := buildPelicanChannelItems(channels)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// GetPelicanArtwork serves one stored SVG after checking that its channel is
// still displayed and the result succeeded.
func GetPelicanArtwork(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	artwork, err := model.GetPelicanArtworkById(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Artwork not found"})
		return
	}
	if artwork.Status != model.PelicanStatusSuccess || artwork.Svg == "" || !pelicanChannelEnabled(artwork.ChannelId) {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Artwork not found"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	c.Data(http.StatusOK, "image/svg+xml; charset=utf-8", []byte(artwork.Svg))
}

// GetPelicanConfig lists every channel with its current pelican settings.
func GetPelicanConfig(c *gin.Context) {
	channels, err := model.GetAllChannelsForPelican()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items, err := buildPelicanChannelItems(channels)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

type pelicanConfigRequest struct {
	PelicanEnabled         *bool `json:"pelican_enabled"`
	PelicanIntervalMinutes *int  `json:"pelican_interval_minutes"`
}

func UpdatePelicanConfig(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	request := pelicanConfigRequest{}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	if request.PelicanEnabled == nil {
		common.ApiErrorMsg(c, "pelican_enabled is required")
		return
	}
	channel, err := model.GetChannelById(channelId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	interval := channel.PelicanIntervalMinutes
	if request.PelicanIntervalMinutes != nil {
		interval = *request.PelicanIntervalMinutes
	}
	if interval < model.PelicanMinIntervalMinutes || interval > model.PelicanMaxIntervalMinutes {
		common.ApiErrorMsg(c, fmt.Sprintf("pelican_interval_minutes must be between %d and %d", model.PelicanMinIntervalMinutes, model.PelicanMaxIntervalMinutes))
		return
	}
	if err := model.UpdatePelicanConfig(channelId, *request.PelicanEnabled, interval); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"id":                       channelId,
		"pelican_enabled":          *request.PelicanEnabled,
		"pelican_interval_minutes": model.NormalizePelicanInterval(interval),
	}})
}

// RunPelicanChannelNow starts a manual test of one enabled channel. The result
// is written asynchronously; the client reads the list endpoint to follow it.
func RunPelicanChannelNow(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channel, err := model.GetChannelById(channelId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !channel.PelicanEnabled {
		common.ApiErrorMsg(c, "Enable pelican test for this channel first")
		return
	}
	if len(channel.GetModels()) == 0 {
		common.ApiErrorMsg(c, "This channel has no models to test")
		return
	}
	if !acquirePelicanChannel(channelId) {
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": "A pelican test is already running for this channel"})
		return
	}
	releasePelicanChannel(channelId)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := RunPelicanChannel(ctx, channelId); err != nil && !errors.Is(err, model.ErrPelicanChannelRunning) {
			common.SysLog(common.LogText("manual pelican test failed: channel_id=%d error=%v", channelId, err))
		}
	}()
	c.JSON(http.StatusAccepted, gin.H{"success": true})
}
