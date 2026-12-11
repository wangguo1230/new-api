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
	"sort"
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
	"gorm.io/gorm"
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

var pelicanRunningGroups sync.Map

func acquirePelicanGroup(group string) bool {
	value, _ := pelicanRunningGroups.LoadOrStore(group, make(chan struct{}, 1))
	lock := value.(chan struct{})
	select {
	case lock <- struct{}{}:
		return true
	default:
		return false
	}
}

func releasePelicanGroup(group string) {
	value, ok := pelicanRunningGroups.Load(group)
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
	Group       string `json:"group"`
	Channels    int    `json:"channels"`
	Succeeded   int    `json:"succeeded"`
	Failed      int    `json:"failed"`
	Unsupported int    `json:"unsupported"`
}

// pelicanChannelModels returns the channel models selected for the pelican
// test, limited to models that are still configured on the channel.
func pelicanChannelModels(channel *model.Channel) []string {
	selected := channel.GetPelicanModels()
	if len(selected) == 0 {
		return nil
	}
	available := channel.GetModels()
	availableSet := make(map[string]struct{}, len(available))
	for _, name := range available {
		availableSet[strings.TrimSpace(name)] = struct{}{}
	}
	models := make([]string, 0, len(selected))
	for _, name := range selected {
		if _, ok := availableSet[name]; ok {
			models = append(models, name)
		}
	}
	return models
}

// RunPelicanGroup tests every selected model of every enabled channel in the
// user group and stores each answer. It returns ErrPelicanGroupRunning when a
// round for this group is already in progress in this process.
func RunPelicanGroup(ctx context.Context, group string) (pelicanRunSummary, error) {
	summary := pelicanRunSummary{Group: group}
	if !acquirePelicanGroup(group) {
		return summary, model.ErrPelicanGroupRunning
	}
	defer releasePelicanGroup(group)

	config, err := model.GetPelicanGroupConfig(group)
	if err != nil {
		return summary, err
	}
	if !config.Enabled {
		return summary, nil
	}
	channels, err := model.GetChannelsByGroupForPelican(group)
	if err != nil {
		return summary, err
	}
	testUserID, err := resolveChannelTestUserID(nil)
	if err != nil {
		return summary, err
	}

	for _, channel := range channels {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		if channel.Status != common.ChannelStatusEnabled {
			continue
		}
		models := pelicanChannelModels(channel)
		if len(models) == 0 {
			continue
		}
		summary.Channels++
		for _, modelName := range models {
			if ctx.Err() != nil {
				return summary, ctx.Err()
			}
			// The group switch may have been turned off while this run is in
			// flight; stop and do not publish anything for the rest.
			if !pelicanGroupEnabled(group) {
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
			if !pelicanGroupEnabled(group) {
				return summary, nil
			}

			artwork := &model.PelicanArtwork{
				ChannelId:  channel.Id,
				ModelName:  modelName,
				Status:     result.status,
				Svg:        result.svg,
				DurationMs: result.durationMs,
				CreatedAt:  common.GetTimestamp(),
			}
			if err := model.SavePelicanArtwork(artwork); err != nil {
				common.SysLog(common.LogText("failed to save pelican artwork: channel_id=%d model=%s error=%v", channel.Id, modelName, err))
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
	}

	if ctx.Err() == nil {
		nextAt := time.Now().Unix() + int64(model.NormalizePelicanInterval(config.IntervalMinutes))*60
		if err := model.SetPelicanGroupNextRun(group, nextAt); err != nil {
			common.SysLog(common.LogText("failed to update pelican schedule: group=%s error=%v", group, err))
		}
		if summary.Channels > 0 {
			notifyPelicanGroupCompleted(group, summary)
		}
	}
	return summary, nil
}

func pelicanGroupEnabled(group string) bool {
	config, err := model.GetPelicanGroupConfig(group)
	return err == nil && config.Enabled
}

// notifyPelicanGroupCompleted tells the chosen administrators that a round
// finished. Administrators receive one notice per selected channel type.
func notifyPelicanGroupCompleted(group string, summary pelicanRunSummary) {
	config, err := model.GetPelicanNotifyConfig()
	if err != nil {
		common.SysLog(common.LogText("failed to read pelican notify config: %v", err))
		return
	}
	adminIds := model.ParsePelicanAdminIds(config.AdminIds)
	notifyTypes := model.ParsePelicanNotifyTypes(config.NotifyTypes)
	if len(adminIds) == 0 || len(notifyTypes) == 0 {
		return
	}
	var users []model.User
	if err := model.DB.Select("id", "email", "status", "setting").
		Where("id IN ?", adminIds).
		Find(&users).Error; err != nil {
		common.SysLog(common.LogText("failed to query pelican notify admins: %v", err))
		return
	}
	when := time.Now().Format("2006-01-02 15:04")
	title := "鹈鹕测智完成"
	content := "时间{{value}}、{{value}}分组，鹈鹕测智完成，请复核"
	for _, user := range users {
		if user.Status != common.UserStatusEnabled {
			continue
		}
		setting := user.GetSetting()
		for _, notifyType := range notifyTypes {
			if err := service.NotifyUserWithType(user.Id, user.Email, setting, notifyType, dto.NewNotify(dto.NotifyTypePelicanTest, title, content, []any{when, group})); err != nil {
				common.SysLog(common.LogText("failed to send pelican notice: group=%s user=%d type=%s error=%v", group, user.Id, notifyType, err))
			}
		}
	}
	common.SysLog(common.LogText("pelican notifications sent: group=%s admins=%d types=%d", group, len(users), len(notifyTypes)))
	_ = summary
}

func runPelicanDueGroups(ctx context.Context, report func(processed, total int)) (pelicanRunSummary, error) {
	total := pelicanRunSummary{}
	configs, err := model.GetDuePelicanGroups(common.GetTimestamp())
	if err != nil {
		return total, err
	}
	if report != nil {
		report(0, len(configs))
	}
	for i, config := range configs {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		summary, err := RunPelicanGroup(ctx, config.Group)
		if err != nil && !errors.Is(err, model.ErrPelicanGroupRunning) {
			common.SysLog(common.LogText("pelican test failed: group=%s error=%v", config.Group, err))
		}
		if !errors.Is(err, model.ErrPelicanGroupRunning) {
			total.Channels += summary.Channels
			total.Succeeded += summary.Succeeded
			total.Failed += summary.Failed
			total.Unsupported += summary.Unsupported
		}
		if report != nil && ctx.Err() == nil {
			report(i+1, len(configs))
		}
	}
	return total, nil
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
	Id      int                `json:"id"`
	Name    string             `json:"name"`
	Status  int                `json:"status"`
	Removed bool               `json:"removed"`
	Models  []pelicanModelItem `json:"models"`
}

type pelicanGroupItem struct {
	Group           string               `json:"group"`
	Enabled         bool                 `json:"enabled"`
	IntervalMinutes int                  `json:"interval_minutes"`
	NextAt          int64                `json:"next_at"`
	Channels        []pelicanChannelItem `json:"channels"`
}

type pelicanConfigChannelItem struct {
	Id            int      `json:"id"`
	Name          string   `json:"name"`
	Status        int      `json:"status"`
	Models        []string `json:"models"`
	PelicanModels []string `json:"pelican_models"`
}

type pelicanConfigGroupItem struct {
	Group           string                     `json:"group"`
	Enabled         bool                       `json:"enabled"`
	IntervalMinutes int                        `json:"interval_minutes"`
	NextAt          int64                      `json:"next_at"`
	Channels        []pelicanConfigChannelItem `json:"channels"`
}

type pelicanAdminItem struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type pelicanNotifyItem struct {
	AdminIds    []int    `json:"admin_ids"`
	NotifyTypes []string `json:"notify_types"`
}

// pelicanResultsByChannel groups artworks by channel and model. The query is
// already newest first, so each list keeps the newest results.
func pelicanResultsByChannel(artworks []*model.PelicanArtwork) map[int]map[string][]pelicanResultItem {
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
	return resultsByChannel
}

// buildPelicanChannelItem shows the selected pelican models plus any model that
// only exists in older artwork, so history is never hidden.
func buildPelicanChannelItem(channel *model.Channel, resultsByChannel map[int]map[string][]pelicanResultItem) pelicanChannelItem {
	seen := make(map[string]struct{})
	names := make([]string, 0)
	for _, modelName := range channel.GetPelicanModels() {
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
	return pelicanChannelItem{
		Id:      channel.Id,
		Name:    channel.Name,
		Status:  channel.Status,
		Removed: channel.Status != common.ChannelStatusEnabled,
		Models:  models,
	}
}

// GetPelicanChannels lists the test results by user group. Every signed-in user
// may read it; it carries no key or upstream address. Disabled channels stay
// visible so the page can show them as removed with a gray mask.
func GetPelicanChannels(c *gin.Context) {
	configs, err := model.GetPelicanGroupConfigs()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channels, err := model.GetAllChannelsForPelican()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channelIds := make([]int, 0, len(channels))
	for _, channel := range channels {
		channelIds = append(channelIds, channel.Id)
	}
	artworks, err := model.PelicanArtworkList(channelIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	resultsByChannel := pelicanResultsByChannel(artworks)

	groups := make([]pelicanGroupItem, 0)
	for _, config := range configs {
		if !config.Enabled {
			continue
		}
		groupChannels := make([]pelicanChannelItem, 0)
		for _, channel := range channels {
			if len(channel.GetPelicanModels()) == 0 {
				continue
			}
			for _, name := range channel.GetGroups() {
				if name != config.Group {
					continue
				}
				groupChannels = append(groupChannels, buildPelicanChannelItem(channel, resultsByChannel))
				break
			}
		}
		if len(groupChannels) == 0 {
			continue
		}
		groups = append(groups, pelicanGroupItem{
			Group:           config.Group,
			Enabled:         config.Enabled,
			IntervalMinutes: config.IntervalMinutes,
			NextAt:          config.NextAt,
			Channels:        groupChannels,
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": groups})
}

// GetPelicanArtwork serves one stored SVG after checking that its channel still
// belongs to an enabled pelican group and the result succeeded. A disabled
// channel may still be viewed because the page draws a gray mask over it.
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
	if artwork.Status != model.PelicanStatusSuccess || artwork.Svg == "" {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Artwork not found"})
		return
	}
	channel, err := model.GetChannelById(artwork.ChannelId, false)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Artwork not found"})
		return
	}
	displayed := false
	for _, group := range channel.GetGroups() {
		if pelicanGroupEnabled(group) {
			displayed = true
			break
		}
	}
	if !displayed {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Artwork not found"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	c.Data(http.StatusOK, "image/svg+xml; charset=utf-8", []byte(artwork.Svg))
}

// GetPelicanConfig lists every user group with its schedule, the channels in
// it, the administrator choices for notices and the current notice settings.
func GetPelicanConfig(c *gin.Context) {
	configs, err := model.GetPelicanGroupConfigs()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channels, err := model.GetAllChannelsForPelican()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	groups := make(map[string]*pelicanConfigGroupItem)
	for _, config := range configs {
		groups[config.Group] = &pelicanConfigGroupItem{
			Group:           config.Group,
			Enabled:         config.Enabled,
			IntervalMinutes: config.IntervalMinutes,
			NextAt:          config.NextAt,
			Channels:        make([]pelicanConfigChannelItem, 0),
		}
	}
	for _, channel := range channels {
		for _, group := range channel.GetGroups() {
			if group == "" {
				continue
			}
			if _, ok := groups[group]; !ok {
				groups[group] = &pelicanConfigGroupItem{
					Group:           group,
					IntervalMinutes: model.PelicanDefaultIntervalMinutes,
					Channels:        make([]pelicanConfigChannelItem, 0),
				}
			}
		}
	}
	groupNames := make([]string, 0, len(groups))
	for name := range groups {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)
	items := make([]pelicanConfigGroupItem, 0, len(groupNames))
	for _, name := range groupNames {
		item := groups[name]
		for _, channel := range channels {
			belongs := false
			for _, channelGroup := range channel.GetGroups() {
				if channelGroup == name {
					belongs = true
					break
				}
			}
			if !belongs {
				continue
			}
			item.Channels = append(item.Channels, pelicanConfigChannelItem{
				Id:            channel.Id,
				Name:          channel.Name,
				Status:        channel.Status,
				Models:        channel.GetModels(),
				PelicanModels: channel.GetPelicanModels(),
			})
		}
		items = append(items, *item)
	}

	var admins []pelicanAdminItem
	err = model.DB.Model(&model.User{}).
		Select("id", "username", "display_name").
		Where("status = ? AND role >= ?", common.UserStatusEnabled, common.RoleAdminUser).
		Order("id asc").
		Find(&admins).Error
	if err != nil {
		common.ApiError(c, err)
		return
	}
	notifyConfig, err := model.GetPelicanNotifyConfig()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	notify := pelicanNotifyItem{
		AdminIds:    model.ParsePelicanAdminIds(notifyConfig.AdminIds),
		NotifyTypes: model.ParsePelicanNotifyTypes(notifyConfig.NotifyTypes),
	}
	if notify.AdminIds == nil {
		notify.AdminIds = []int{}
	}
	if notify.NotifyTypes == nil {
		notify.NotifyTypes = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"groups": items,
		"admins": admins,
		"notify": notify,
	}})
}

type pelicanGroupConfigRequest struct {
	Group           string `json:"group"`
	Enabled         *bool  `json:"enabled"`
	IntervalMinutes *int   `json:"interval_minutes"`
}

// UpdatePelicanGroupConfig turns the schedule of one user group on or off and
// changes its period.
func UpdatePelicanGroupConfig(c *gin.Context) {
	request := pelicanGroupConfigRequest{}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	group := strings.TrimSpace(request.Group)
	if group == "" {
		common.ApiErrorMsg(c, "group is required")
		return
	}
	if request.Enabled == nil {
		common.ApiErrorMsg(c, "enabled is required")
		return
	}
	interval := model.PelicanDefaultIntervalMinutes
	existing, existingErr := model.GetPelicanGroupConfig(group)
	if existingErr == nil {
		interval = existing.IntervalMinutes
	} else if !errors.Is(existingErr, gorm.ErrRecordNotFound) {
		common.ApiError(c, existingErr)
		return
	}
	if request.IntervalMinutes != nil {
		interval = *request.IntervalMinutes
	}
	if interval < model.PelicanMinIntervalMinutes || interval > model.PelicanMaxIntervalMinutes {
		common.ApiErrorMsg(c, fmt.Sprintf("interval_minutes must be between %d and %d", model.PelicanMinIntervalMinutes, model.PelicanMaxIntervalMinutes))
		return
	}
	if existing == nil {
		exists, err := model.PelicanGroupHasChannels(group)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if !exists {
			common.ApiErrorMsg(c, "group not found")
			return
		}
	}
	if err := model.SavePelicanGroupConfig(group, *request.Enabled, interval); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"group":            group,
		"enabled":          *request.Enabled,
		"interval_minutes": model.NormalizePelicanInterval(interval),
	}})
}

type pelicanRunRequest struct {
	Group string `json:"group"`
}

func pelicanGroupTestable(channels []*model.Channel) bool {
	for _, channel := range channels {
		if channel.Status != common.ChannelStatusEnabled {
			continue
		}
		if len(pelicanChannelModels(channel)) > 0 {
			return true
		}
	}
	return false
}

// RunPelicanGroupNow starts a manual round of one enabled group. The results
// are written asynchronously; the client reads the list endpoint to follow it.
func RunPelicanGroupNow(c *gin.Context) {
	request := pelicanRunRequest{}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	group := strings.TrimSpace(request.Group)
	if group == "" {
		common.ApiErrorMsg(c, "group is required")
		return
	}
	config, err := model.GetPelicanGroupConfig(group)
	if err != nil {
		common.ApiErrorMsg(c, "Enable pelican test for this group first")
		return
	}
	if !config.Enabled {
		common.ApiErrorMsg(c, "Enable pelican test for this group first")
		return
	}
	channels, err := model.GetChannelsByGroupForPelican(group)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !pelicanGroupTestable(channels) {
		common.ApiErrorMsg(c, "This group has no enabled channel with pelican models selected")
		return
	}
	if !acquirePelicanGroup(group) {
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": "A pelican test is already running for this group"})
		return
	}
	releasePelicanGroup(group)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := RunPelicanGroup(ctx, group); err != nil && !errors.Is(err, model.ErrPelicanGroupRunning) {
			common.SysLog(common.LogText("manual pelican test failed: group=%s error=%v", group, err))
		}
	}()
	c.JSON(http.StatusAccepted, gin.H{"success": true})
}

type pelicanNotifyRequest struct {
	AdminIds    []int    `json:"admin_ids"`
	NotifyTypes []string `json:"notify_types"`
}

// UpdatePelicanNotifyConfig saves who is notified and through which channels.
func UpdatePelicanNotifyConfig(c *gin.Context) {
	request := pelicanNotifyRequest{}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	allowedTypes := map[string]struct{}{
		dto.NotifyTypeEmail:    {},
		dto.NotifyTypeWebhook:  {},
		dto.NotifyTypeBark:     {},
		dto.NotifyTypeGotify:   {},
		dto.NotifyTypeTelegram: {},
	}
	types := make([]string, 0, len(request.NotifyTypes))
	seenTypes := make(map[string]struct{})
	for _, notifyType := range request.NotifyTypes {
		notifyType = strings.TrimSpace(notifyType)
		if notifyType == "" {
			continue
		}
		if _, ok := allowedTypes[notifyType]; !ok {
			common.ApiErrorMsg(c, fmt.Sprintf("unsupported notify type: %s", notifyType))
			return
		}
		if _, ok := seenTypes[notifyType]; ok {
			continue
		}
		seenTypes[notifyType] = struct{}{}
		types = append(types, notifyType)
	}
	adminIds := make([]int, 0, len(request.AdminIds))
	seenAdmins := make(map[int]struct{})
	for _, adminId := range request.AdminIds {
		if adminId <= 0 {
			continue
		}
		if _, ok := seenAdmins[adminId]; ok {
			continue
		}
		seenAdmins[adminId] = struct{}{}
		adminIds = append(adminIds, adminId)
	}
	if err := model.SavePelicanNotifyConfig(adminIds, types); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"admin_ids":    adminIds,
		"notify_types": types,
	}})
}
