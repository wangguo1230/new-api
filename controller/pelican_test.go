package controller

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestExtractPelicanSVG(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		wantOK bool
	}{
		{
			name:   "plain svg",
			input:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><circle cx="10" cy="10" r="4"/></svg>`,
			wantOK: true,
		},
		{
			name:   "wrapped in markdown fence and text",
			input:  "Here you go:\n```svg\n<svg viewBox=\"0 0 400 300\"><rect width=\"10\" height=\"10\"/></svg>\n```",
			wantOK: true,
		},
		{
			name:   "script rejected",
			input:  `<svg viewBox="0 0 400 300"><script>alert(1)</script><circle r="4"/></svg>`,
			wantOK: false,
		},
		{
			name:   "event handler rejected",
			input:  `<svg viewBox="0 0 400 300"><rect width="10" height="10" onload="alert(1)"/></svg>`,
			wantOK: false,
		},
		{
			name:   "external href rejected",
			input:  `<svg viewBox="0 0 400 300"><image href="https://example.com/a.png"/></svg>`,
			wantOK: false,
		},
		{
			name:   "javascript href rejected",
			input:  `<svg viewBox="0 0 400 300"><a href="javascript:alert(1)"><text>x</text></a></svg>`,
			wantOK: false,
		},
		{
			name:   "foreignObject rejected",
			input:  `<svg viewBox="0 0 400 300"><foreignObject><div>x</div></foreignObject></svg>`,
			wantOK: false,
		},
		{
			name:   "no svg",
			input:  "I cannot draw that.",
			wantOK: false,
		},
		{
			name:   "truncated svg repaired",
			input:  `<svg viewBox="0 0 400 300"><circle r="4"/>`,
			wantOK: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := extractPelicanSVG(tc.input)
			if ok != tc.wantOK {
				t.Fatalf("extractPelicanSVG() ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && !strings.HasPrefix(got, "<svg") {
				t.Fatalf("extracted value does not start with <svg: %q", got)
			}
		})
	}
}

func TestPelicanResponseText(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"role":"assistant","content":"<svg></svg>"}}]}`)
	if got := pelicanResponseText(body); got != "<svg></svg>" {
		t.Fatalf("string content = %q", got)
	}
	parts := []byte(`{"choices":[{"message":{"content":[{"type":"text","text":"<svg>"},{"type":"text","text":"</svg>"}]}}]}`)
	if got := pelicanResponseText(parts); got != "<svg></svg>" {
		t.Fatalf("array content = %q", got)
	}
	if got := pelicanResponseText([]byte(`not json`)); got != "" {
		t.Fatalf("invalid body = %q", got)
	}
}

func TestPelicanModelSupported(t *testing.T) {
	for _, name := range []string{"gpt-4o", "claude-sonnet-4", "gemini-2.5-pro", "deepseek-chat", "gpt-4o-mini"} {
		if !pelicanModelSupported(name) {
			t.Fatalf("%s should be supported", name)
		}
	}
	for _, name := range []string{"text-embedding-3-small", "gpt-image-1", "whisper-1", "dall-e-3", ""} {
		if pelicanModelSupported(name) {
			t.Fatalf("%s should not be supported", name)
		}
	}
}

// A drawing without the SVG namespace is shown as a broken image, and one with
// an undeclared xlink prefix loses its animations. The stored answer must be
// repaired before it is served.
func TestNormalizePelicanSVG(t *testing.T) {
	const svgNamespace = `xmlns="http://www.w3.org/2000/svg"`
	const xlinkNamespace = `xmlns:xlink="http://www.w3.org/1999/xlink"`

	// The model omitted the SVG namespace: browsers refuse the image.
	repaired := normalizePelicanSVG(`<svg viewBox="0 0 10 10"><animate attributeName="x" to="9"/></svg>`)
	assert.Equal(t, `<svg viewBox="0 0 10 10" `+svgNamespace+`><animate attributeName="x" to="9"/></svg>`, repaired)

	// The model used xlink:href without declaring the prefix: add both.
	withXlink := normalizePelicanSVG(`<svg viewBox="0 0 10 10"><use xlink:href="#p"/></svg>`)
	assert.Equal(t, `<svg viewBox="0 0 10 10" `+svgNamespace+` `+xlinkNamespace+`><use xlink:href="#p"/></svg>`, withXlink)

	declared := `<svg ` + svgNamespace + ` ` + xlinkNamespace + ` viewBox="0 0 10 10"><use xlink:href="#p"/></svg>`
	assert.Equal(t, declared, normalizePelicanSVG(declared), "an existing declaration must not be repeated")

	// A self-closing root keeps the slash as the last character.
	selfClosing := normalizePelicanSVG(`<svg viewBox="0 0 10 10"/>`)
	assert.Equal(t, `<svg viewBox="0 0 10 10" `+svgNamespace+`/>`, selfClosing)

	// A ">" inside an attribute value must not end the root tag early.
	quoted := normalizePelicanSVG(`<svg data-note="a>b" viewBox="0 0 10 10"><rect width="1" height="1"/></svg>`)
	assert.Equal(t, `<svg data-note="a>b" viewBox="0 0 10 10" `+svgNamespace+`><rect width="1" height="1"/></svg>`, quoted)

	extracted, ok := extractPelicanSVG(`<svg viewBox="0 0 10 10"><animate xlink:href="#p" attributeName="x" to="9"/></svg>`)
	require.True(t, ok)
	assert.Contains(t, extracted, svgNamespace)
	assert.Contains(t, extracted, xlinkNamespace)

	// A raw "&" is invalid XML; predefined and numeric references are kept.
	assert.Equal(t,
		`<svg viewBox="0 0 10 10" `+svgNamespace+`><text>R&amp;B Zeus &amp; Hera &#38;</text></svg>`,
		normalizePelicanSVG(`<svg viewBox="0 0 10 10"><text>R&B Zeus &amp; Hera &#38;</text></svg>`))
	assert.Equal(t,
		`<svg viewBox="0 0 10 10" `+svgNamespace+`><text>A&amp;nbsp;B</text></svg>`,
		normalizePelicanSVG(`<svg viewBox="0 0 10 10"><text>A&nbsp;B</text></svg>`),
		"an undefined entity name is escaped, not kept")
}

// assertPelicanSVGWellFormed checks the repaired answer with a real XML parser,
// which is what a browser uses for an SVG loaded through an <img> tag.
func assertPelicanSVGWellFormed(t *testing.T, svg string) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(svg))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			return
		}
		require.NoError(t, err, "repaired SVG must be valid XML: %s", svg)
	}
}

// GPT answers often arrive as a fenced full page with an XML prolog and a
// DOCTYPE. Claude answers often use an uppercase tag or skip the namespace.
// Both must survive extraction and come out as a single valid SVG.
func TestExtractPelicanSVGAnswerShapes(t *testing.T) {
	const svgNamespace = `xmlns="http://www.w3.org/2000/svg"`

	gpt := "Here is the drawing:\n```html\n" +
		`<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">` + "\n" +
		`<svg ` + svgNamespace + ` viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>` + "\n```\n"
	extracted, ok := extractPelicanSVG(gpt)
	require.True(t, ok)
	assert.Equal(t, `<svg `+svgNamespace+` viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>`, extracted)
	assertPelicanSVGWellFormed(t, extracted)

	// Two drawings in one answer: only the first root element is taken.
	two := `<svg ` + svgNamespace + ` viewBox="0 0 10 10"><g id="first"/></svg>` +
		`<svg ` + svgNamespace + ` viewBox="0 0 10 10"><g id="second"/></svg>`
	extracted, ok = extractPelicanSVG(two)
	require.True(t, ok)
	assert.Contains(t, extracted, `id="first"`)
	assert.NotContains(t, extracted, `id="second"`)
	assertPelicanSVGWellFormed(t, extracted)

	// A long answer cut off mid-element keeps what was drawn.
	truncated := `<svg ` + svgNamespace + ` viewBox="0 0 10 10"><g id="rig"><circle cx="5" cy="5" r="4"`
	extracted, ok = extractPelicanSVG(truncated)
	require.True(t, ok)
	assert.Contains(t, extracted, `id="rig"`)
	assert.True(t, strings.HasSuffix(extracted, "</g></svg>"), extracted)
	assertPelicanSVGWellFormed(t, extracted)

	// A look-alike tag must not be mistaken for the drawing.
	_, ok = extractPelicanSVG(`<svgfoo/><svgbar/>`)
	assert.False(t, ok)
}

// Every channel gets all known spellings of the "answer without thinking"
// switch, and the plain variant used for the fallback retry must not carry any
// of them.
func TestPelicanChatRequestThinkingHints(t *testing.T) {
	withHints := newPelicanChatRequest("deepseek-v4.1-flash", true, model.PelicanDefaultPrompt)
	assert.Equal(t, "none", withHints.ReasoningEffort)
	assert.NotNil(t, withHints.THINKING)
	assert.NotNil(t, withHints.ChatTemplateKwargs)
	assert.NotNil(t, withHints.EnableThinking)
	assert.JSONEq(t, `{"type":"disabled"}`, string(withHints.THINKING))
	assert.JSONEq(t, `{"enable_thinking":false}`, string(withHints.ChatTemplateKwargs))
	assert.Equal(t, "false", string(withHints.EnableThinking))

	plain := newPelicanChatRequest("deepseek-v4.1-flash", false, model.PelicanDefaultPrompt)
	assert.Empty(t, plain.ReasoningEffort)
	assert.Nil(t, plain.THINKING)
	assert.Nil(t, plain.ChatTemplateKwargs)
	assert.Nil(t, plain.EnableThinking)
	encoded, err := common.Marshal(plain)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "thinking")
	assert.NotContains(t, string(encoded), "reasoning_effort")
	assert.NotContains(t, string(encoded), "chat_template_kwargs")
}

// A strict upstream rejects one unknown argument at a time and names it in the
// error body. Only that switch may be dropped, and enable_thinking must not be
// mistaken for the plain thinking switch.
func TestClearPelicanThinkingHint(t *testing.T) {
	request := newPelicanChatRequest("deepseek-v4.1-flash", true, model.PelicanDefaultPrompt)

	hint := clearPelicanThinkingHint(request, `{"error":{"message":"Unknown parameter: chat_template_kwargs"}}`)
	assert.Equal(t, "chat_template_kwargs", hint)
	assert.Nil(t, request.ChatTemplateKwargs)
	assert.NotNil(t, request.EnableThinking)
	assert.Equal(t, "none", request.ReasoningEffort)

	hint = clearPelicanThinkingHint(request, `unsupported field "enable_thinking"`)
	assert.Equal(t, "enable_thinking", hint)
	assert.Nil(t, request.EnableThinking)
	assert.NotNil(t, request.THINKING, "enable_thinking must not clear the plain thinking switch")

	hint = clearPelicanThinkingHint(request, `unsupported parameter: thinking`)
	assert.Equal(t, "thinking", hint)
	assert.Nil(t, request.THINKING)

	hint = clearPelicanThinkingHint(request, `{"error":{"message":"model not found"}}`)
	assert.Empty(t, hint, "an unrelated rejection leaves every switch untouched")
	plain := newPelicanChatRequest("deepseek-v4.1-flash", false, model.PelicanDefaultPrompt)
	assert.Empty(t, clearPelicanThinkingHint(plain, `unknown field "thinking"`))
}

func TestNewPelicanChatRequestUsesConfiguredPrompt(t *testing.T) {
	request := newPelicanChatRequest("gpt-6.3-astra", true, "draw a cat")
	require.Len(t, request.Messages, 1)
	assert.Equal(t, "draw a cat", request.Messages[0].Content)
}

func TestUpdatePelicanPromptSavesAndReadsPrompt(t *testing.T) {
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.PelicanPromptConfig{}))
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })

	prompt, err := model.GetPelicanPrompt()
	require.NoError(t, err)
	assert.Equal(t, model.PelicanDefaultPrompt, prompt)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/channel/pelican/prompt", strings.NewReader(`{"prompt":"  draw a pelican with a hat  "}`))
	c.Request.Header.Set("Content-Type", "application/json")
	UpdatePelicanPrompt(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	prompt, err = model.GetPelicanPrompt()
	require.NoError(t, err)
	assert.Equal(t, "draw a pelican with a hat", prompt)
}

// The artwork wall reads the running mark from the same lock the scheduler and
// the manual trigger use, so a held group must be visible until it is released.
func TestPelicanGroupRunningFlag(t *testing.T) {
	const group = "pelican-test-group"

	assert.False(t, pelicanGroupRunning(group))
	require.True(t, acquirePelicanGroup(group))
	assert.True(t, pelicanGroupRunning(group))
	assert.False(t, acquirePelicanGroup(group), "a second run must not start while the group is held")

	releasePelicanGroup(group)
	assert.False(t, pelicanGroupRunning(group))
	assert.True(t, acquirePelicanGroup(group), "the group is free again after release")
	releasePelicanGroup(group)
}

// Historical artwork stays visible when a model is no longer selected for the
// pelican test, but a model removed from the channel itself is dropped.
func TestBuildPelicanChannelItemKeepsHistoryForAvailableModels(t *testing.T) {
	channel := &model.Channel{
		Id:            26,
		Name:          "GPT Pro",
		Status:        common.ChannelStatusEnabled,
		Models:        "gpt-6.3-astra,history-model,other-model",
		PelicanModels: "gpt-6.3-astra,other-model,offline-selected",
	}
	resultsByChannel := map[int]map[string][]pelicanResultItem{
		26: {
			"gpt-6.3-astra": {{Id: 1}},
			"history-model": {{Id: 2}},
			"offline-model": {{Id: 3}},
		},
	}

	item := buildPelicanChannelItem(channel, resultsByChannel)

	require.Len(t, item.Models, 3)
	assert.Equal(t, "gpt-6.3-astra", item.Models[0].Name)
	require.Len(t, item.Models[0].Results, 1)
	assert.Equal(t, "other-model", item.Models[1].Name)
	assert.Empty(t, item.Models[1].Results)
	assert.Equal(t, "history-model", item.Models[2].Name)
	require.Len(t, item.Models[2].Results, 1)
}

// A channel whose pelican models were all unchecked still shows its history
// while those models remain available on the channel.
func TestBuildPelicanChannelItemKeepsHistoryWithoutSelection(t *testing.T) {
	channel := &model.Channel{
		Id:     26,
		Name:   "GPT Pro",
		Status: common.ChannelStatusEnabled,
		Models: "gpt-6.3-astra",
	}
	resultsByChannel := map[int]map[string][]pelicanResultItem{
		26: {"gpt-6.3-astra": {{Id: 1}}},
	}

	item := buildPelicanChannelItem(channel, resultsByChannel)

	require.Len(t, item.Models, 1)
	assert.Equal(t, "gpt-6.3-astra", item.Models[0].Name)
	require.Len(t, item.Models[0].Results, 1)
}

func findOverviewModel(t *testing.T, item pelicanOverviewChannel, name string) pelicanOverviewModel {
	t.Helper()
	for _, candidate := range item.Models {
		if candidate.Name == name {
			return candidate
		}
	}
	require.FailNowf(t, "model not found", "model %s is missing from overview", name)
	return pelicanOverviewModel{}
}

// The overview must explain why each model is shown or hidden on the artwork
// page, using the same rules as the public list endpoint.
func TestBuildPelicanOverviewChannelReasons(t *testing.T) {
	channel := &model.Channel{
		Id:            7,
		Name:          "GPT Pro",
		Status:        common.ChannelStatusEnabled,
		Models:        "selected,history,offline-history",
		PelicanModels: "selected,stale-selected",
	}
	byModel := map[string][]pelicanResultItem{
		"selected":        {{Id: 1, Status: model.PelicanStatusSuccess}},
		"history":         {{Id: 2, Status: model.PelicanStatusFailed}},
		"offline-history": {{Id: 3, Status: model.PelicanStatusSuccess}},
	}

	item := buildPelicanOverviewChannel(true, channel, byModel)

	selected := findOverviewModel(t, item, "selected")
	assert.True(t, selected.Selected)
	assert.True(t, selected.Available)
	assert.True(t, selected.Visible)
	assert.Equal(t, "visible", selected.Reason)
	assert.Equal(t, 1, selected.ResultCount)
	require.NotNil(t, selected.Latest)
	assert.Equal(t, int64(1), selected.Latest.Id)

	history := findOverviewModel(t, item, "history")
	assert.False(t, history.Selected)
	assert.True(t, history.Visible)
	assert.Equal(t, "history_only", history.Reason)

	stale := findOverviewModel(t, item, "stale-selected")
	assert.True(t, stale.Selected)
	assert.False(t, stale.Available)
	assert.False(t, stale.Visible)
	assert.Equal(t, "model_unavailable", stale.Reason)

	offlineHistory := findOverviewModel(t, item, "offline-history")
	assert.False(t, offlineHistory.Selected)
	assert.True(t, offlineHistory.Available)
	assert.True(t, offlineHistory.Visible)
	assert.Equal(t, "history_only", offlineHistory.Reason)
	assert.Equal(t, 3, item.ResultCount)

	disabledGroup := findOverviewModel(t, buildPelicanOverviewChannel(false, channel, byModel), "selected")
	assert.False(t, disabledGroup.Visible)
	assert.Equal(t, "group_disabled", disabledGroup.Reason)

	disabledChannel := *channel
	disabledChannel.Status = common.ChannelStatusManuallyDisabled
	channelDisabled := findOverviewModel(t, buildPelicanOverviewChannel(true, &disabledChannel, byModel), "selected")
	assert.True(t, channelDisabled.Visible)
	assert.Equal(t, "channel_disabled", channelDisabled.Reason)
}

func TestPelicanFailureDetail(t *testing.T) {
	assert.Equal(t, "timed out after 10m0s at stage do_request", pelicanFailureDetail("do_request", context.DeadlineExceeded, true))
	assert.Contains(t, pelicanFailureDetail("extract_svg", errors.New("no usable SVG"), false), "stage=extract_svg")
	assert.Equal(t, "failed at stage do_request", pelicanFailureDetail("do_request", nil, false))
}

// The audit log endpoint must return the newest rows with channel, model and
// failure detail so operators can see why a run failed.
func TestGetPelicanTestLogsReturnsNewestFirstWithDetail(t *testing.T) {
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.PelicanTestLog{}))
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })

	require.NoError(t, db.Create(&model.PelicanTestLog{
		GroupName:   "GPT Pro",
		ChannelId:   127,
		ChannelName: "熊哥",
		ModelName:   "gpt-6.3-astra",
		Status:      model.PelicanStatusSuccess,
		DurationMs:  17000,
		CreatedAt:   100,
	}).Error)
	require.NoError(t, db.Create(&model.PelicanTestLog{
		GroupName:   "GPT Pro",
		ChannelId:   127,
		ChannelName: "熊哥",
		ModelName:   "gpt-6.3-astra",
		Status:      model.PelicanStatusFailed,
		DurationMs:  300000,
		Detail:      "timed out after 10m0s at stage do_request",
		CreatedAt:   200,
	}).Error)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/channel/pelican/logs?limit=10", nil)
	GetPelicanTestLogs(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool                 `json:"success"`
		Data    []pelicanTestLogItem `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.Len(t, response.Data, 2)
	assert.Equal(t, "failed", response.Data[0].Status)
	assert.Equal(t, "timed out after 10m0s at stage do_request", response.Data[0].Detail)
	assert.Equal(t, "熊哥", response.Data[0].ChannelName)
	assert.Equal(t, "gpt-6.3-astra", response.Data[0].ModelName)
	assert.Equal(t, "success", response.Data[1].Status)
}

// Clearing history must remove records of disabled channels only, leaving an
// enabled channel's artwork untouched.
func TestClearPelicanHistoryDeletesOnlyDisabledChannels(t *testing.T) {
	previousDB := model.DB
	previousRedis := common.RedisEnabled
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.PelicanArtwork{}, &model.AuditLog{}, &model.User{}))
	model.DB = db
	common.RedisEnabled = false
	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
	})

	enabled := &model.Channel{Name: "enabled", Status: common.ChannelStatusEnabled, Models: "m", PelicanModels: "m", Group: "default"}
	disabled := &model.Channel{Name: "disabled", Status: common.ChannelStatusManuallyDisabled, Models: "m", PelicanModels: "m", Group: "default"}
	require.NoError(t, db.Create(enabled).Error)
	require.NoError(t, db.Create(disabled).Error)
	require.NoError(t, db.Create(&model.PelicanArtwork{ChannelId: enabled.Id, ModelName: "m", Status: model.PelicanStatusSuccess}).Error)
	require.NoError(t, db.Create(&model.PelicanArtwork{ChannelId: disabled.Id, ModelName: "m", Status: model.PelicanStatusSuccess}).Error)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/pelican/history/clear", strings.NewReader(`{}`))
	c.Request.Header.Set("Content-Type", "application/json")
	ClearPelicanHistory(c)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"deleted":1`)
	var enabledCount, disabledCount int64
	require.NoError(t, db.Model(&model.PelicanArtwork{}).Where("channel_id = ?", enabled.Id).Count(&enabledCount).Error)
	require.NoError(t, db.Model(&model.PelicanArtwork{}).Where("channel_id = ?", disabled.Id).Count(&disabledCount).Error)
	assert.Equal(t, int64(1), enabledCount)
	assert.Equal(t, int64(0), disabledCount)
}
