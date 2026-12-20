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
	"unicode/utf8"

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

const pelicanMaxSVGBytes = 600 << 10

const pelicanModelTimeout = 10 * time.Minute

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

// pelicanGroupRunning reports whether a scheduled or manual run currently
// holds the group, so the artwork wall can show a "Testing" mark instead of
// looking idle while results are still being produced.
func pelicanGroupRunning(group string) bool {
	value, ok := pelicanRunningGroups.Load(group)
	if !ok {
		return false
	}
	lock := value.(chan struct{})
	return len(lock) > 0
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
// and drops anything that could load or run external content. Answers come in
// many shapes: markdown fences, a full HTML page, an XML prolog, or two
// drawings in a row. Only the first root element is kept, and an answer cut off
// before the closing tag is closed so a long drawing is not lost.
func extractPelicanSVG(text string) (string, bool) {
	start := pelicanSVGStart(text)
	if start < 0 {
		return "", false
	}
	end, truncated := pelicanSVGRootEnd(text, start)
	var svg string
	if truncated {
		svg = closePelicanSVGTags(strings.TrimSpace(text[start:]))
	} else {
		svg = strings.TrimSpace(text[start:end])
	}
	if svg == "" || len(svg) > pelicanMaxSVGBytes {
		return "", false
	}
	if !pelicanSVGIsSafe(svg) {
		return "", false
	}
	return normalizePelicanSVG(svg), true
}

// pelicanSVGStart finds the first "<svg" tag, ignoring look-alikes such as
// "<svgfoo".
func pelicanSVGStart(text string) int {
	lower := strings.ToLower(text)
	offset := 0
	for {
		found := strings.Index(lower[offset:], "<svg")
		if found < 0 {
			return -1
		}
		start := offset + found
		next := start + len("<svg")
		if next >= len(lower) || lower[next] == '>' || lower[next] == '/' || lower[next] == ' ' ||
			lower[next] == '\t' || lower[next] == '\n' || lower[next] == '\r' {
			return start
		}
		offset = next
	}
}

// pelicanSVGRootEnd returns the index just past the closing </svg> of the first
// root element. truncated is true when the answer stops before that tag, which
// happens when the model hits its output limit.
func pelicanSVGRootEnd(svg string, start int) (end int, truncated bool) {
	depth := 0
	pos := start
	for pos < len(svg) {
		next, tag, ok := pelicanScanTag(svg, pos)
		if !ok {
			return len(svg), true
		}
		if tag.name == "svg" {
			switch {
			case tag.closing:
				depth--
				if depth <= 0 {
					return tag.end, false
				}
			case tag.selfClosing:
				if depth == 0 {
					return tag.end, false
				}
			default:
				depth++
			}
		}
		if next >= len(svg) {
			return len(svg), true
		}
		pos = next
	}
	return len(svg), true
}

type pelicanTag struct {
	name        string
	closing     bool
	selfClosing bool
	end         int
}

// pelicanScanTag reads the next tag or markup block starting at the first "<"
// at or after from. It reports ok=false together with the index of the "<" when
// the input ends in the middle of markup.
func pelicanScanTag(svg string, from int) (next int, tag pelicanTag, ok bool) {
	lt := strings.IndexByte(svg[from:], '<')
	if lt < 0 {
		return len(svg), pelicanTag{}, true
	}
	i := from + lt
	rest := svg[i:]
	switch {
	case strings.HasPrefix(rest, "<!--"):
		if e := strings.Index(rest[4:], "-->"); e >= 0 {
			return i + 4 + e + 3, pelicanTag{}, true
		}
		return i, pelicanTag{}, false
	case strings.HasPrefix(rest, "<![CDATA["):
		if e := strings.Index(rest[9:], "]]>"); e >= 0 {
			return i + 9 + e + 3, pelicanTag{}, true
		}
		return i, pelicanTag{}, false
	case strings.HasPrefix(rest, "<?"):
		if e := strings.Index(rest, "?>"); e >= 0 {
			return i + e + 2, pelicanTag{}, true
		}
		return i, pelicanTag{}, false
	case strings.HasPrefix(rest, "<!"):
		if e := strings.IndexByte(rest, '>'); e >= 0 {
			return i + e + 1, pelicanTag{}, true
		}
		return i, pelicanTag{}, false
	}
	gt := pelicanSVGTagEnd(svg, i)
	if gt < 0 {
		return i, pelicanTag{}, false
	}
	closing := strings.HasPrefix(rest, "</")
	nameStart := i + 1
	if closing {
		nameStart = i + 2
	}
	nameEnd := nameStart
	for nameEnd < len(svg) && pelicanIsTagNameChar(svg[nameEnd]) {
		nameEnd++
	}
	return gt + 1, pelicanTag{
		name:        strings.ToLower(svg[nameStart:nameEnd]),
		closing:     closing,
		selfClosing: gt > i && svg[gt-1] == '/',
		end:         gt + 1,
	}, true
}

func pelicanIsTagNameChar(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' ||
		ch == ':' || ch == '_' || ch == '-' || ch == '.'
}

// closePelicanSVGTags closes the elements a truncated answer left open and
// drops a half-written tag at the end, so the partial drawing still renders.
func closePelicanSVGTags(svg string) string {
	var stack []string
	pos := 0
	for pos < len(svg) {
		next, tag, ok := pelicanScanTag(svg, pos)
		if !ok {
			svg = strings.TrimSpace(svg[:next])
			pos = len(svg)
			break
		}
		if tag.name != "" {
			switch {
			case tag.closing:
				if n := len(stack); n > 0 && stack[n-1] == tag.name {
					stack = stack[:n-1]
				}
			case !tag.selfClosing:
				stack = append(stack, tag.name)
			}
		}
		if next >= len(svg) {
			break
		}
		pos = next
	}
	var builder strings.Builder
	builder.WriteString(svg)
	for i := len(stack) - 1; i >= 0; i-- {
		builder.WriteString("</")
		builder.WriteString(stack[i])
		builder.WriteString(">")
	}
	return builder.String()
}

// pelicanNamespacePrefixes lists namespace prefixes that drawing tools and
// models often use without declaring them. An undeclared prefix makes the
// document invalid XML, so a browser refuses to show the image at all.
var pelicanNamespacePrefixes = []struct{ prefix, uri string }{
	{"xlink", "http://www.w3.org/1999/xlink"},
	{"sodipodi", "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"},
	{"inkscape", "http://www.inkscape.org/namespaces/inkscape"},
	{"sketch", "http://www.bohemiancoding.com/sketch/ns"},
}

var (
	pelicanDefaultXmlnsPattern   = regexp.MustCompile(`(?i)\bxmlns\s*=`)
	pelicanDeclaredPrefixPattern = regexp.MustCompile(`(?i)\bxmlns:([a-z0-9_-]+)\s*=`)
)

// normalizePelicanSVG repairs the namespace declarations a model forgot. A
// drawing without the SVG namespace or with an undeclared xlink prefix is not
// valid XML, so browsers either drop its animations or show a broken image.
// Bare ampersands in text are escaped for the same reason.
func normalizePelicanSVG(svg string) string {
	svg = escapePelicanBareAmpersands(svg)
	lower := strings.ToLower(svg)
	start := strings.Index(lower, "<svg")
	if start < 0 {
		return svg
	}
	tagEnd := pelicanSVGTagEnd(svg, start)
	if tagEnd < 0 {
		return svg
	}
	openTag := svg[start:tagEnd]

	var additions []string
	if !pelicanDefaultXmlnsPattern.MatchString(openTag) {
		additions = append(additions, `xmlns="http://www.w3.org/2000/svg"`)
	}
	declared := make(map[string]bool, len(pelicanNamespacePrefixes))
	for _, match := range pelicanDeclaredPrefixPattern.FindAllStringSubmatch(openTag, -1) {
		declared[strings.ToLower(match[1])] = true
	}
	for _, namespace := range pelicanNamespacePrefixes {
		if strings.Contains(lower, namespace.prefix+":") && !declared[namespace.prefix] {
			additions = append(additions, `xmlns:`+namespace.prefix+`="`+namespace.uri+`"`)
		}
	}
	if len(additions) == 0 {
		return svg
	}

	insertAt := tagEnd
	if insertAt > start && svg[insertAt-1] == '/' {
		insertAt--
	}
	return svg[:insertAt] + " " + strings.Join(additions, " ") + svg[insertAt:]
}

// pelicanSVGTagEnd finds the closing ">" of the root element without being
// fooled by ">" characters inside quoted attribute values.
func pelicanSVGTagEnd(svg string, start int) int {
	var quote byte
	for i := start; i < len(svg); i++ {
		ch := svg[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '>':
			return i
		}
	}
	return -1
}

// escapePelicanBareAmpersands turns a raw "&" into "&amp;". Models write text
// like "R&B" without escaping it, which makes the SVG invalid XML and shows a
// broken image. Existing entity references are kept as they are.
func escapePelicanBareAmpersands(svg string) string {
	if !strings.Contains(svg, "&") {
		return svg
	}
	var builder strings.Builder
	builder.Grow(len(svg))
	for i := 0; i < len(svg); i++ {
		if svg[i] != '&' {
			builder.WriteByte(svg[i])
			continue
		}
		end := pelicanEntityEnd(svg, i)
		if end < 0 {
			builder.WriteString("&amp;")
			continue
		}
		builder.WriteString(svg[i : end+1])
		i = end
	}
	return builder.String()
}

// pelicanEntityEnd returns the index of the ";" that closes an XML entity
// starting at "&", or -1 when the ampersand is not part of one. Only the five
// predefined names and numeric references are accepted, because any other name
// would still make the document invalid.
func pelicanEntityEnd(svg string, amp int) int {
	i := amp + 1
	if i >= len(svg) {
		return -1
	}
	if svg[i] == '#' {
		i++
		digits := i
		if i < len(svg) && (svg[i] == 'x' || svg[i] == 'X') {
			i++
			digits = i
			for i < len(svg) && (svg[i] >= '0' && svg[i] <= '9' || svg[i] >= 'a' && svg[i] <= 'f' || svg[i] >= 'A' && svg[i] <= 'F') {
				i++
			}
		} else {
			for i < len(svg) && svg[i] >= '0' && svg[i] <= '9' {
				i++
			}
		}
		if i == digits || i >= len(svg) || svg[i] != ';' {
			return -1
		}
		return i
	}
	start := i
	for i < len(svg) && (svg[i] >= 'a' && svg[i] <= 'z' || svg[i] >= 'A' && svg[i] <= 'Z') {
		i++
	}
	if i >= len(svg) || svg[i] != ';' {
		return -1
	}
	switch strings.ToLower(svg[start:i]) {
	case "amp", "lt", "gt", "quot", "apos":
		return i
	}
	return -1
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

// newPelicanChatRequest builds the drawing request. withThinkingHints asks
// reasoning models to answer directly, because they would otherwise spend the
// whole output budget thinking before drawing. Providers name that switch
// differently, so all known spellings are sent; a strict upstream that rejects
// an unknown field gets a retry without that field. Only max_tokens is set
// because some providers reject it together with max_completion_tokens.
func newPelicanChatRequest(modelName string, withThinkingHints bool, prompt string) *dto.GeneralOpenAIRequest {
	maxTokens := uint(8192)
	stream := false
	request := &dto.GeneralOpenAIRequest{
		Model:     modelName,
		Stream:    &stream,
		MaxTokens: &maxTokens,
		Messages: []dto.Message{
			{Role: "user", Content: prompt},
		},
	}
	if withThinkingHints {
		request.ReasoningEffort = "none"
		request.THINKING = json.RawMessage(`{"type":"disabled"}`)
		request.ChatTemplateKwargs = json.RawMessage(`{"enable_thinking":false}`)
		request.EnableThinking = json.RawMessage(`false`)
	}
	return request
}

type pelicanCallResult struct {
	status     string
	svg        string
	durationMs int64
	detail     string
}

// pelicanBodyExcerpt collapses whitespace and keeps a short prefix so an
// upstream response can be stored in the audit log without growing too large.
func pelicanBodyExcerpt(body string) string {
	text := strings.Join(strings.Fields(body), " ")
	runes := []rune(text)
	if len(runes) > 500 {
		return string(runes[:500]) + "..."
	}
	return text
}

// pelicanFailureDetail describes why one attempt failed for the audit log.
func pelicanFailureDetail(stage string, err error, timedOut bool) string {
	if timedOut {
		return fmt.Sprintf("timed out after %s at stage %s", pelicanModelTimeout, stage)
	}
	if err == nil {
		return fmt.Sprintf("failed at stage %s", stage)
	}
	return fmt.Sprintf("stage=%s: %v", stage, err)
}

// pelicanThinkingHintCount is the number of known spellings of the
// "answer without thinking" switch sent on the first request.
const pelicanThinkingHintCount = 4

// clearPelicanThinkingHint drops the switch named in an upstream rejection and
// returns its name, or "" when the body names none. enable_thinking is checked
// before thinking because the latter is a substring of the former.
func clearPelicanThinkingHint(request *dto.GeneralOpenAIRequest, body string) string {
	lower := strings.ToLower(body)
	switch {
	case strings.Contains(lower, "chat_template_kwargs"):
		if request.ChatTemplateKwargs == nil {
			return ""
		}
		request.ChatTemplateKwargs = nil
		return "chat_template_kwargs"
	case strings.Contains(lower, "reasoning_effort"):
		if request.ReasoningEffort == "" {
			return ""
		}
		request.ReasoningEffort = ""
		return "reasoning_effort"
	case strings.Contains(lower, "enable_thinking"):
		if request.EnableThinking == nil {
			return ""
		}
		request.EnableThinking = nil
		return "enable_thinking"
	case strings.Contains(lower, "thinking"):
		if request.THINKING == nil {
			return ""
		}
		request.THINKING = nil
		return "thinking"
	}
	return ""
}

// callPelicanModel sends the prompt to one fixed channel and returns its
// answer. It never retries on another channel and never changes health state.
func callPelicanModel(ctx context.Context, channel *model.Channel, modelName string, testUserID int, prompt string) pelicanCallResult {
	if !pelicanModelSupported(modelName) {
		return pelicanCallResult{status: model.PelicanStatusUnsupported, detail: "model does not accept text prompts"}
	}

	tik := time.Now()
	fail := func(stage string, err error) pelicanCallResult {
		common.SysLog(common.LogText("pelican call failed: channel_id=%d model=%s stage=%s error=%v", channel.Id, modelName, stage, err))
		timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
		return pelicanCallResult{
			status:     model.PelicanStatusFailed,
			durationMs: time.Since(tik).Milliseconds(),
			detail:     pelicanFailureDetail(stage, err, timedOut),
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", nil)
	cache, err := model.GetUserCache(testUserID)
	if err != nil {
		return fail("user_cache", err)
	}
	cache.WriteContext(c)
	c.Set("id", testUserID)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("channel", channel.Type)
	c.Set("base_url", channel.GetBaseURL())
	group, _ := model.GetUserGroup(testUserID, false)
	c.Set("group", group)
	if newAPIError := middleware.SetupContextForSelectedChannel(c, channel, modelName); newAPIError != nil {
		return fail("setup_channel", newAPIError)
	}

	request := newPelicanChatRequest(modelName, true, prompt)

	info, err := relaycommon.GenRelayInfo(c, types.RelayFormatOpenAI, request, nil)
	if err != nil {
		return fail("relay_info", err)
	}
	info.IsChannelTest = true
	info.InitChannelMeta(c)
	if err := helper.ModelMappedHelper(c, info, request); err != nil {
		return fail("model_mapping", err)
	}
	if err := helper.ApplyReasoningModelSuffix(c, info, request); err != nil {
		return fail("reasoning_suffix", err)
	}
	if info.UpstreamModelName != "" {
		request.SetModelName(info.UpstreamModelName)
	}

	adaptor := relay.GetAdaptor(info.ApiType)
	if adaptor == nil {
		return fail("no_adaptor", fmt.Errorf("api type %d", info.ApiType))
	}
	adaptor.Init(info)

	send := func(request *dto.GeneralOpenAIRequest) (*http.Response, *pelicanCallResult) {
		converted, err := adaptor.ConvertOpenAIRequest(c, info, request)
		if err != nil {
			result := fail("convert_request", err)
			return nil, &result
		}
		jsonData, err := common.Marshal(converted)
		if err != nil {
			result := fail("marshal", err)
			return nil, &result
		}
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				result := fail("param_override", err)
				return nil, &result
			}
		}
		c.Request.Body = io.NopCloser(bytes.NewBuffer(jsonData))

		resp, err := adaptor.DoRequest(c, info, bytes.NewBuffer(jsonData))
		if err != nil {
			result := fail("do_request", err)
			return nil, &result
		}
		httpResp, ok := resp.(*http.Response)
		if !ok || httpResp == nil {
			result := fail("bad_response", fmt.Errorf("unexpected response type %T", resp))
			return nil, &result
		}
		return httpResp, nil
	}

	// Providers disagree on the name of the "answer without thinking" switch,
	// so the first request carries every known spelling. A strict
	// OpenAI-compatible server rejects unknown fields with 400/422 and names the
	// argument, so only that hint is dropped and the call is retried with the
	// remaining switches. The plain request is reached only when every hint has
	// been rejected.
	var httpResp *http.Response
	var failure *pelicanCallResult
	for attempt := range pelicanThinkingHintCount + 1 {
		httpResp, failure = send(request)
		if failure != nil || httpResp.StatusCode != http.StatusBadRequest && httpResp.StatusCode != http.StatusUnprocessableEntity {
			break
		}
		body, _ := io.ReadAll(io.LimitReader(httpResp.Body, 2048))
		_ = httpResp.Body.Close()
		if hint := clearPelicanThinkingHint(request, string(body)); hint != "" {
			common.SysLog(common.LogText("pelican upstream rejected thinking hint, retrying without it: channel_id=%d model=%s hint=%s status=%d attempt=%d body=%s", channel.Id, modelName, hint, httpResp.StatusCode, attempt, string(body)))
			continue
		}
		if attempt == 0 {
			// Some providers reject the request without naming the offending
			// argument. Drop the two extra switches once and keep the two the
			// drawing relies on most, then fail if that is rejected too.
			request.EnableThinking = nil
			request.ReasoningEffort = ""
			common.SysLog(common.LogText("pelican upstream rejected thinking hints without naming one, retrying with fewer: channel_id=%d model=%s status=%d body=%s", channel.Id, modelName, httpResp.StatusCode, string(body)))
			continue
		}
		// The rejection is not about the thinking hints; keep the response
		// for the shared failure path instead of sending it again.
		httpResp.Body = io.NopCloser(bytes.NewReader(body))
		break
	}
	if failure != nil {
		return *failure
	}
	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(httpResp.Body, 2048))
		common.SysLog(common.LogText("pelican upstream non-200: channel_id=%d model=%s status=%d body=%s", channel.Id, modelName, httpResp.StatusCode, string(body)))
		httpResp.Body = io.NopCloser(bytes.NewReader(body))
		_ = service.RelayErrorHandler(c.Request.Context(), httpResp, true)
		return fail("upstream_status", fmt.Errorf("status %d: %s", httpResp.StatusCode, pelicanBodyExcerpt(string(body))))
	}
	if _, respErr := adaptor.DoResponse(c, httpResp, info); respErr != nil {
		return fail("do_response", respErr)
	}

	svg, ok := extractPelicanSVG(pelicanResponseText(w.Body.Bytes()))
	durationMs := time.Since(tik).Milliseconds()
	if !ok {
		common.SysLog(common.LogText("pelican response without svg: channel_id=%d model=%s body=%.600s", channel.Id, modelName, w.Body.String()))
		return fail("extract_svg", fmt.Errorf("no usable SVG in the response: %s", pelicanBodyExcerpt(w.Body.String())))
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
	seen := make(map[string]struct{}, len(selected))
	for _, name := range selected {
		if _, ok := availableSet[name]; !ok {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		models = append(models, name)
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
	prompt, err := model.GetPelicanPrompt()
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

			result := pelicanCallResult{status: model.PelicanStatusUnsupported, detail: "channel type does not support text prompts"}
			if pelicanChannelTypeSupported(channel.Type) {
				callCtx, cancel := context.WithTimeout(ctx, pelicanModelTimeout)
				result = callPelicanModel(callCtx, channel, modelName, testUserID, prompt)
				cancel()
			}
			if ctx.Err() != nil {
				return summary, ctx.Err()
			}
			if !pelicanGroupEnabled(group) {
				return summary, nil
			}

			createdAt := common.GetTimestamp()
			artwork := &model.PelicanArtwork{
				ChannelId:  channel.Id,
				ModelName:  modelName,
				Status:     result.status,
				Svg:        model.PelicanSVG(result.svg),
				DurationMs: result.durationMs,
				CreatedAt:  createdAt,
			}
			artworkSaved := true
			if err := model.SavePelicanArtwork(artwork); err != nil {
				artworkSaved = false
				common.SysLog(common.LogText("failed to save pelican artwork: channel_id=%d model=%s error=%v", channel.Id, modelName, err))
			}
			if err := model.SavePelicanTestLog(&model.PelicanTestLog{
				GroupName:   group,
				ChannelId:   channel.Id,
				ChannelName: channel.Name,
				ModelName:   modelName,
				Status:      result.status,
				DurationMs:  result.durationMs,
				Detail:      result.detail,
				CreatedAt:   createdAt,
			}); err != nil {
				common.SysLog(common.LogText("failed to save pelican test log: channel_id=%d model=%s error=%v", channel.Id, modelName, err))
			}
			if !artworkSaved {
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
	Running         bool                 `json:"running"`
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

// buildPelicanChannelItem shows the selected pelican models plus models that
// still have historical artwork, even when they are no longer selected for the
// test. Models that are no longer offered by the channel are dropped, because
// they cannot be tested and only keep stale history visible.
func buildPelicanChannelItem(channel *model.Channel, resultsByChannel map[int]map[string][]pelicanResultItem) pelicanChannelItem {
	availableSet := make(map[string]struct{})
	for _, name := range channel.GetModels() {
		availableSet[strings.TrimSpace(name)] = struct{}{}
	}
	byModel := resultsByChannel[channel.Id]
	seen := make(map[string]struct{})
	names := make([]string, 0, len(byModel))
	for _, modelName := range pelicanChannelModels(channel) {
		if _, ok := seen[modelName]; ok {
			continue
		}
		seen[modelName] = struct{}{}
		names = append(names, modelName)
	}
	historyNames := make([]string, 0, len(byModel))
	for modelName := range byModel {
		if _, ok := availableSet[strings.TrimSpace(modelName)]; !ok {
			continue
		}
		if _, ok := seen[modelName]; ok {
			continue
		}
		historyNames = append(historyNames, modelName)
	}
	sort.Strings(historyNames)
	names = append(names, historyNames...)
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
			belongs := false
			for _, name := range channel.GetGroups() {
				if name == config.Group {
					belongs = true
					break
				}
			}
			if !belongs {
				continue
			}
			item := buildPelicanChannelItem(channel, resultsByChannel)
			if len(item.Models) == 0 {
				continue
			}
			groupChannels = append(groupChannels, item)
		}
		if len(groupChannels) == 0 {
			continue
		}
		groups = append(groups, pelicanGroupItem{
			Group:           config.Group,
			Enabled:         config.Enabled,
			IntervalMinutes: config.IntervalMinutes,
			NextAt:          config.NextAt,
			Running:         pelicanGroupRunning(config.Group),
			Channels:        groupChannels,
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": groups})
}

type pelicanOverviewModel struct {
	Name        string             `json:"name"`
	Selected    bool               `json:"selected"`
	Available   bool               `json:"available"`
	Visible     bool               `json:"visible"`
	Reason      string             `json:"reason"`
	ResultCount int                `json:"result_count"`
	Latest      *pelicanResultItem `json:"latest"`
}

type pelicanOverviewChannel struct {
	Id          int                    `json:"id"`
	Name        string                 `json:"name"`
	Status      int                    `json:"status"`
	Removed     bool                   `json:"removed"`
	ResultCount int                    `json:"result_count"`
	Models      []pelicanOverviewModel `json:"models"`
}

type pelicanOverviewGroup struct {
	Group           string                   `json:"group"`
	Enabled         bool                     `json:"enabled"`
	IntervalMinutes int                      `json:"interval_minutes"`
	NextAt          int64                    `json:"next_at"`
	Running         bool                     `json:"running"`
	Channels        []pelicanOverviewChannel `json:"channels"`
}

type pelicanOverviewSummary struct {
	Groups                 int `json:"groups"`
	EnabledGroups          int `json:"enabled_groups"`
	Channels               int `json:"channels"`
	EnabledChannels        int `json:"enabled_channels"`
	DisabledChannels       int `json:"disabled_channels"`
	Results                int `json:"results"`
	DisabledChannelResults int `json:"disabled_channel_results"`
}

// buildPelicanOverviewChannel lists the models that matter for the pelican
// test (selected ones and ones with history), together with whether the public
// artwork page shows them and why.
func buildPelicanOverviewChannel(groupEnabled bool, channel *model.Channel, byModel map[string][]pelicanResultItem) pelicanOverviewChannel {
	availableSet := make(map[string]struct{})
	for _, name := range channel.GetModels() {
		availableSet[strings.TrimSpace(name)] = struct{}{}
	}
	selectedSet := make(map[string]struct{})
	names := make([]string, 0)
	seen := make(map[string]struct{})
	for _, name := range channel.GetPelicanModels() {
		selectedSet[name] = struct{}{}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	historyNames := make([]string, 0, len(byModel))
	for name := range byModel {
		if _, ok := seen[name]; ok {
			continue
		}
		historyNames = append(historyNames, name)
	}
	sort.Strings(historyNames)
	names = append(names, historyNames...)

	removed := channel.Status != common.ChannelStatusEnabled
	models := make([]pelicanOverviewModel, 0, len(names))
	channelResults := 0
	for _, modelName := range names {
		results := byModel[modelName]
		if results == nil {
			results = make([]pelicanResultItem, 0)
		}
		channelResults += len(results)
		_, selected := selectedSet[modelName]
		_, available := availableSet[strings.TrimSpace(modelName)]
		visible := groupEnabled && available && (selected || len(results) > 0)
		reason := "visible"
		switch {
		case !groupEnabled:
			reason = "group_disabled"
		case !available:
			reason = "model_unavailable"
		case removed:
			reason = "channel_disabled"
		case !selected && len(results) == 0:
			reason = "no_results"
		case len(results) == 0:
			reason = "pending"
		case !selected:
			reason = "history_only"
		}
		var latest *pelicanResultItem
		if len(results) > 0 {
			item := results[0]
			latest = &item
		}
		models = append(models, pelicanOverviewModel{
			Name:        modelName,
			Selected:    selected,
			Available:   available,
			Visible:     visible,
			Reason:      reason,
			ResultCount: len(results),
			Latest:      latest,
		})
	}
	return pelicanOverviewChannel{
		Id:          channel.Id,
		Name:        channel.Name,
		Status:      channel.Status,
		Removed:     removed,
		ResultCount: channelResults,
		Models:      models,
	}
}

// GetPelicanOverview lists every pelican group with its channels and models,
// including disabled groups and channels, so operators can see why a result is
// shown or hidden on the public artwork page.
func GetPelicanOverview(c *gin.Context) {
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

	groups := make(map[string]*pelicanOverviewGroup)
	for _, config := range configs {
		groups[config.Group] = &pelicanOverviewGroup{
			Group:           config.Group,
			Enabled:         config.Enabled,
			IntervalMinutes: config.IntervalMinutes,
			NextAt:          config.NextAt,
			Running:         pelicanGroupRunning(config.Group),
			Channels:        make([]pelicanOverviewChannel, 0),
		}
	}
	for _, channel := range channels {
		for _, group := range channel.GetGroups() {
			if group == "" {
				continue
			}
			if _, ok := groups[group]; ok {
				continue
			}
			groups[group] = &pelicanOverviewGroup{
				Group:           group,
				IntervalMinutes: model.PelicanDefaultIntervalMinutes,
				Channels:        make([]pelicanOverviewChannel, 0),
			}
		}
	}
	groupNames := make([]string, 0, len(groups))
	for name := range groups {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)

	items := make([]pelicanOverviewGroup, 0, len(groupNames))
	relevantChannels := make(map[int]struct{})
	summary := pelicanOverviewSummary{Groups: len(groupNames)}
	for _, name := range groupNames {
		group := groups[name]
		if group.Enabled {
			summary.EnabledGroups++
		}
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
			item := buildPelicanOverviewChannel(group.Enabled, channel, resultsByChannel[channel.Id])
			if len(item.Models) == 0 {
				continue
			}
			group.Channels = append(group.Channels, item)
			relevantChannels[channel.Id] = struct{}{}
		}
		items = append(items, *group)
	}
	for _, channel := range channels {
		if _, ok := relevantChannels[channel.Id]; !ok {
			continue
		}
		summary.Channels++
		if channel.Status == common.ChannelStatusEnabled {
			summary.EnabledChannels++
		} else {
			summary.DisabledChannels++
		}
		resultCount := 0
		for _, results := range resultsByChannel[channel.Id] {
			resultCount += len(results)
		}
		summary.Results += resultCount
		if channel.Status != common.ChannelStatusEnabled {
			summary.DisabledChannelResults += resultCount
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"groups":  items,
		"summary": summary,
	}})
}

type pelicanTestLogItem struct {
	Id          int64  `json:"id"`
	Group       string `json:"group"`
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	ModelName   string `json:"model"`
	Status      string `json:"status"`
	DurationMs  int64  `json:"duration_ms"`
	Detail      string `json:"detail"`
	CreatedAt   int64  `json:"created_at"`
}

// GetPelicanTestLogs returns the newest test audit rows, including the failure
// detail of each attempt.
func GetPelicanTestLogs(c *gin.Context) {
	limit := 200
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			common.ApiErrorMsg(c, "limit must be a positive number")
			return
		}
		limit = min(parsed, 1000)
	}
	logs, err := model.PelicanTestLogList(limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items := make([]pelicanTestLogItem, 0, len(logs))
	for _, entry := range logs {
		items = append(items, pelicanTestLogItem{
			Id:          entry.Id,
			Group:       entry.GroupName,
			ChannelId:   entry.ChannelId,
			ChannelName: entry.ChannelName,
			ModelName:   entry.ModelName,
			Status:      entry.Status,
			DurationMs:  entry.DurationMs,
			Detail:      entry.Detail,
			CreatedAt:   entry.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

type pelicanHistoryClearRequest struct {
	ChannelIds []int `json:"channel_ids"`
}

// ClearPelicanHistory deletes pelican artwork records of disabled channels,
// either all of them or the requested channel ids. Enabled channels are never
// touched.
func ClearPelicanHistory(c *gin.Context) {
	request := pelicanHistoryClearRequest{}
	if err := c.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		common.ApiError(c, err)
		return
	}
	requested := make(map[int]struct{}, len(request.ChannelIds))
	for _, id := range request.ChannelIds {
		if id > 0 {
			requested[id] = struct{}{}
		}
	}
	channels, err := model.GetAllChannelsForPelican()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channelIds := make([]int, 0)
	for _, channel := range channels {
		if channel.Status == common.ChannelStatusEnabled {
			continue
		}
		if len(requested) > 0 {
			if _, ok := requested[channel.Id]; !ok {
				continue
			}
		}
		channelIds = append(channelIds, channel.Id)
	}
	if len(channelIds) == 0 {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"deleted": 0, "channels": 0}})
		return
	}
	artworks, err := model.PelicanArtworkList(channelIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	resultsByChannel := make(map[int]int)
	for _, artwork := range artworks {
		resultsByChannel[artwork.ChannelId]++
	}
	deleted := 0
	deletedChannels := 0
	for _, channelId := range channelIds {
		if resultsByChannel[channelId] == 0 {
			continue
		}
		if err := model.DeletePelicanArtworksByChannel(channelId); err != nil {
			common.ApiError(c, err)
			return
		}
		deleted += resultsByChannel[channelId]
		deletedChannels++
	}
	recordManageAudit(c, "pelican.history_clear", map[string]any{
		"channel_ids": request.ChannelIds,
		"channels":    deletedChannels,
		"deleted":     deleted,
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"deleted":  deleted,
		"channels": deletedChannels,
	}})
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
	// Normalize on read as well so artwork stored before this fix renders with
	// its animations instead of as an invalid document.
	c.Data(http.StatusOK, "image/svg+xml; charset=utf-8", []byte(normalizePelicanSVG(string(artwork.Svg))))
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
	prompt, err := model.GetPelicanPrompt()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"groups": items,
		"admins": admins,
		"notify": notify,
		"prompt": prompt,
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

type pelicanPromptRequest struct {
	Prompt string `json:"prompt"`
}

// UpdatePelicanPrompt saves the drawing prompt sent to every model.
func UpdatePelicanPrompt(c *gin.Context) {
	request := pelicanPromptRequest{}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" {
		common.ApiErrorMsg(c, "prompt is required")
		return
	}
	if utf8.RuneCountInString(prompt) > model.PelicanPromptMaxLength {
		common.ApiErrorMsg(c, fmt.Sprintf("prompt must be at most %d characters", model.PelicanPromptMaxLength))
		return
	}
	if err := model.SavePelicanPrompt(prompt); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"prompt": prompt}})
}
