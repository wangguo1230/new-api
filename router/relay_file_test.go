package router

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const fileReply = `{"id":"file-abc","object":"file","filename":"clip.mp4","created_at":1784179000,"purpose":"user_data","bytes":5,"status":"processed"}`
const videoReadBody = `{"model":"` + relayTestModel + `","tools":[{"type":"video_read","execution":"server"}],"input":[{"role":"user","content":[{"type":"input_text","text":"描述视频"},{"type":"input_video_reference","file_id":"file-abc","execution":"server"}]}]}`

func (h *relayHarness) fileRequest(t *testing.T, token, method, path, contentType, body string) relayOutcome {
	t.Helper()
	req, err := http.NewRequest(method, h.gateway.URL+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cookie", "private=client")
	req.Header.Set("OpenAI-Organization", "untrusted")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	h.waitIdle(t)
	return relayOutcome{status: resp.StatusCode, header: resp.Header, body: string(data)}
}

func TestRelayFilesVideoRead(t *testing.T) {
	h := newRelayHarness(t)
	require.NoError(t, model.DB.AutoMigrate(&model.RelayFile{}))
	ch := h.newChannel(constant.ChannelTypeSub2API, "first-key\nsecond-key")
	ch.ChannelInfo = model.ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModePolling}
	ch.SetSetting(dto.ChannelSettings{PassThroughBodyEnabled: true})
	h.install(t, ch)
	const clip = "\x00\xff\x80ab"
	ct, up := multipartRequest(t, map[string]string{"purpose": "user_data", "expires_after[anchor]": "created_at", "expires_after[seconds]": "3600"}, formFile{"file", "clip.mp4", "video/mp4", []byte(clip)})
	h.upstream.respond = func(w http.ResponseWriter, _ int, r capturedRequest) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL {
		case "/v1/files", "/v1/files/file-abc":
			if r.Method == "DELETE" {
				_, _ = io.WriteString(w, `{"id":"file-abc","object":"file","deleted":true}`)
				return
			}
			_, _ = io.WriteString(w, fileReply)
		case "/v1/files/file-abc/content":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = io.WriteString(w, clip)
		case "/v1/responses":
			_, _ = io.WriteString(w, `{"id":"resp_1","object":"response","status":"completed","model":"gpt-4o-mini","output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":300,"output_tokens":200,"total_tokens":500}}`)
		case "/v1/chat/completions":
			writeChat(w, r)
		default:
			w.WriteHeader(404)
		}
	}
	res := h.send(t, "/v1/files", ct, up)
	require.Equal(t, 200, res.status, res.body)
	assert.JSONEq(t, fileReply, res.body)
	sent := h.upstream.captured()
	require.Len(t, sent, 1)
	auth := sent[0].Header.Get("Authorization")
	require.Contains(t, []string{"Bearer first-key", "Bearer second-key"}, auth)
	assert.Equal(t, ct, sent[0].Header.Get("Content-Type"))
	assert.Equal(t, up, sent[0].Body)
	var row model.RelayFile
	require.NoError(t, model.DB.First(&row).Error)
	assert.NotContains(t, fmt.Sprint(row), "-key")
	assert.NotContains(t, row.Metadata, clip)
	// Simulate a second process, a reordered key pool and a new higher priority provider.
	require.NoError(t, model.DB.Model(ch).Update("key", "second-key\nfirst-key").Error)
	other := h.newChannel(constant.ChannelTypeOpenAI, "wrong-provider")
	other.Priority = common.GetPointer(int64(99))
	require.NoError(t, other.Insert())
	model.InitChannelCache()
	get := func(path string) relayOutcome { return h.fileRequest(t, relayTestToken, "GET", path, "", "") }
	res = get("/v1/files?purpose=user_data&order=asc&limit=1")
	require.Equal(t, 200, res.status, res.body)
	assert.JSONEq(t, fileReply, gjson.Get(res.body, "data.0").Raw)
	assert.Empty(t, gjson.Get(get("/v1/files?after=file-abc").body, "data").Array())
	assert.Len(t, h.upstream.captured(), 1)
	assert.JSONEq(t, fileReply, get("/v1/files/file-abc").body)
	content := get("/v1/files/file-abc/content")
	assert.Equal(t, clip, content.body)
	assert.Equal(t, "attachment", content.header.Get("Content-Disposition"))
	res = h.post(t, "/v1/responses", videoReadBody)
	require.Equal(t, 200, res.status, res.body)
	assert.Positive(t, res.quota)
	sent = h.upstream.captured()
	require.Len(t, sent, 4)
	assert.JSONEq(t, videoReadBody, sent[3].Body)
	chat := `{"model":"` + relayTestModel + `","messages":[{"role":"user","content":[{"type":"file","file":{"file_id":"file-abc"}}]}]}`
	res = h.post(t, "/v1/chat/completions", chat)
	require.Equal(t, 200, res.status, res.body)
	for _, r := range h.upstream.captured() {
		assert.Equal(t, auth, r.Header.Get("Authorization"), r.URL)
		assert.Empty(t, r.Header.Get("Cookie"))
		assert.Empty(t, r.Header.Get("OpenAI-Organization"))
	}
	h.upstream.reset()
	second := model.Token{Key: "anothertoken", UserId: h.userID, Status: common.TokenStatusEnabled, Group: "default", ExpiredTime: -1, RemainQuota: 100000}
	require.NoError(t, model.DB.Create(&second).Error)
	for _, path := range []string{"/v1/files/file-abc", "/v1/files/file-abc/content", "/v1/files?after=file-abc"} {
		assert.Equal(t, 404, h.fileRequest(t, second.Key, "GET", path, "", "").status)
	}
	assert.Empty(t, gjson.Get(h.fileRequest(t, second.Key, "GET", "/v1/files", "", "").body, "data").Array())
	assert.Equal(t, 404, h.fileRequest(t, second.Key, "DELETE", "/v1/files/file-abc", "", "").status)
	assert.Equal(t, 404, h.fileRequest(t, second.Key, "POST", "/v1/responses", "application/json", videoReadBody).status)
	assert.Equal(t, 404, h.fileRequest(t, second.Key, "POST", "/v1/chat/completions", "application/json", chat).status)
	for _, ref := range []string{`"file_id":"file-abc","file_id":"foreign"`, `"file\u005fid":"foreign"`, `"file_id":"foreign","file_id":"file-abc"`} {
		assert.Equal(t, 404, h.post(t, "/v1/responses", strings.Replace(videoReadBody, `"file_id":"file-abc"`, ref, 1)).status)
	}
	assert.Equal(t, 403, h.fileRequest(t, relayTestToken+"-"+strconv.Itoa(ch.Id), "POST", "/v1/files", ct, up).status)
	require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", h.tokenID).Updates(map[string]any{"model_limits_enabled": true, "model_limits": "forbidden"}).Error)
	assert.Equal(t, 403, h.post(t, "/v1/responses", videoReadBody).status)
	require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", h.tokenID).Update("model_limits_enabled", false).Error)
	assert.Empty(t, h.upstream.captured())

	require.NoError(t, model.DB.Model(ch).Update("key", "replacement-key").Error)
	model.InitChannelCache()
	assert.Equal(t, 503, h.post(t, "/v1/responses", videoReadBody).status)
	assert.Equal(t, 503, get("/v1/files/file-abc/content").status)
	assert.Empty(t, h.upstream.captured())
	require.NoError(t, model.DB.Model(ch).Update("key", "first-key\nsecond-key").Error)
	model.InitChannelCache()
	res = h.fileRequest(t, relayTestToken, "DELETE", "/v1/files/file-abc", "", "")
	require.Equal(t, 200, res.status, res.body)
	assert.True(t, gjson.Get(res.body, "deleted").Bool())
	assert.Equal(t, 404, get("/v1/files/file-abc").status)
	assert.Equal(t, 404, h.post(t, "/v1/responses", videoReadBody).status)
	assert.Len(t, h.upstream.captured(), 1)
}

func TestRelayFileTokenRouting(t *testing.T) {
	h := newRelayHarness(t)
	groups, ratios := setting.UserUsableGroups2JSONString(), ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(groups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(ratios))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","private":"Files","auto":"Auto"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"private":1}`))
	require.NoError(t, model.DB.AutoMigrate(&model.RelayFile{}))
	low := h.install(t, h.newChannel(constant.ChannelTypeOpenAI, "low"))
	high := h.newChannel(constant.ChannelTypeSub2API, "high")
	high.Priority = common.GetPointer(int64(2))
	require.NoError(t, high.Insert())
	private := h.newChannel(constant.ChannelTypeOpenAI, "private")
	private.Group = "private"
	private.Priority = common.GetPointer(int64(100))
	require.NoError(t, private.Insert())
	model.InitChannelCache()
	ct, up := multipartRequest(t, map[string]string{"purpose": "user_data"}, formFile{"file", "clip.mp4", "video/mp4", []byte("video")})
	h.upstream.respond = func(w http.ResponseWriter, _ int, r capturedRequest) {
		switch r.URL {
		case "/v1/files":
			id := "file-" + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			_, _ = io.WriteString(w, strings.Replace(fileReply, "file-abc", id, 1))
		case "/v1/responses":
			w.WriteHeader(503)
			_, _ = io.WriteString(w, `{"error":{"message":"busy","type":"server_error"}}`)
		}
	}
	assert.Equal(t, 401, h.fileRequest(t, "", "POST", "/v1/files", ct, up).status)
	assert.Equal(t, 400, h.send(t, "/v1/files", "application/json", "{}").status)
	assert.Empty(t, h.upstream.captured())
	res := h.send(t, "/v1/files", ct, up)
	require.Equal(t, 200, res.status, res.body)
	assert.Equal(t, "file-high", gjson.Get(res.body, "id").String())
	for _, group := range []string{"private", "auto"} {
		token := model.Token{UserId: h.userID, Key: "files" + group, Group: group, ExpiredTime: -1, RemainQuota: 100000, Status: common.TokenStatusEnabled}
		if group == "auto" {
			require.NoError(t, token.SetAutoGroups([]string{"private", "default"}))
		}
		require.NoError(t, model.DB.Create(&token).Error)
		res = h.fileRequest(t, token.Key, "POST", "/v1/files", ct, up)
		require.Equal(t, 200, res.status, res.body)
		assert.Equal(t, "file-private", gjson.Get(res.body, "id").String())
	}
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", h.userID).Update("role", common.RoleAdminUser).Error)
	token := "sk-" + relayTestToken + "-" + strconv.Itoa(low.Id)
	res = h.fileRequest(t, token, "POST", "/v1/files", ct, up)
	require.Equal(t, 200, res.status, res.body)
	assert.Equal(t, "file-low", gjson.Get(res.body, "id").String())
	assert.Equal(t, 404, h.fileRequest(t, token, "GET", "/v1/files/file-high", "", "").status)
	h.upstream.reset()
	both := strings.Replace(videoReadBody, `"file_id":"file-abc"`, `"file_id":"file-high"},{"type":"input_file","file_id":"file-low"`, 1)
	assert.Equal(t, 400, h.post(t, "/v1/responses", both).status)
	require.NoError(t, model.DB.Model(&model.RelayFile{}).Where("file_id = ?", "file-high").Update("expires_at", time.Now().Unix()-1).Error)
	assert.Equal(t, 404, h.post(t, "/v1/responses", strings.Replace(videoReadBody, "file-abc", "file-high", 1)).status)
	assert.Empty(t, h.upstream.captured())
	oldRetry := common.RetryTimes
	common.RetryTimes = 3
	t.Cleanup(func() { common.RetryTimes = oldRetry })
	res = h.post(t, "/v1/responses", strings.Replace(videoReadBody, "file-abc", "file-low", 1))
	assert.Equal(t, 503, res.status, res.body)
	requests := h.upstream.captured()
	require.Len(t, requests, 1)
	assert.Equal(t, "Bearer low", requests[0].Header.Get("Authorization"))
}

func TestRelayFileFixedUploadGroups(t *testing.T) {
	h := newRelayHarness(t)
	require.NoError(t, model.DB.AutoMigrate(&model.RelayFile{}))
	ordinary := h.newChannel(constant.ChannelTypeOpenAI, "ordinary")
	ordinary.Priority = common.GetPointer(int64(100))
	h.install(t, ordinary)
	fixed := h.newChannel(constant.ChannelTypeSub2API, "fixed")
	fixed.Group = "default,private"
	fixed.SetSetting(dto.ChannelSettings{FileUploadGroups: []string{"private"}})
	require.NoError(t, fixed.Insert())
	model.InitChannelCache()
	ct, body := multipartRequest(t, map[string]string{"purpose": "user_data"}, formFile{"file", "clip.mp4", "video/mp4", []byte("video")})
	h.upstream.respond = func(w http.ResponseWriter, _ int, r capturedRequest) {
		if r.URL == "/v1/chat/completions" {
			writeChat(w, r)
			return
		}
		id := "file-" + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		_, _ = io.WriteString(w, strings.Replace(fileReply, "file-abc", id, 1))
	}
	upload := func() relayOutcome { return h.send(t, "/v1/files", ct, body) }
	first := upload()
	require.Equal(t, 200, first.status, first.body)
	assert.Equal(t, "file-ordinary", gjson.Get(first.body, "id").String())

	fixed.SetSetting(dto.ChannelSettings{FileUploadGroups: []string{"default", "private"}})
	require.NoError(t, model.DB.Model(fixed).Update("setting", fixed.Setting).Error)
	model.InitChannelCache()
	second := upload()
	require.Equal(t, 200, second.status, second.body)
	assert.Equal(t, "file-fixed", gjson.Get(second.body, "id").String())
	meta := h.fileRequest(t, relayTestToken, "GET", "/v1/files/file-ordinary", "", "")
	require.Equal(t, 200, meta.status, meta.body)
	chat := h.post(t, "/v1/chat/completions", relayTestBody)
	require.Equal(t, 200, chat.status, chat.body)
	requests := h.upstream.captured()
	require.Len(t, requests, 4)
	assert.Equal(t, "Bearer ordinary", requests[2].Header.Get("Authorization"))
	assert.Equal(t, "Bearer ordinary", requests[3].Header.Get("Authorization"))

	preferred := h.newChannel(constant.ChannelTypeNewAPI, "preferred")
	preferred.Priority = common.GetPointer(int64(50))
	preferred.SetSetting(dto.ChannelSettings{FileUploadGroups: []string{"default"}})
	require.NoError(t, preferred.Insert())
	model.InitChannelCache()
	third := upload()
	require.Equal(t, 200, third.status, third.body)
	assert.Equal(t, "file-preferred", gjson.Get(third.body, "id").String())

	h.upstream.reset()
	require.NoError(t, model.DB.Model(preferred).Update("status", common.ChannelStatusManuallyDisabled).Error)
	require.NoError(t, model.UpdateAbilityStatus(preferred.Id, false))
	require.NoError(t, model.DB.Model(fixed).Update("status", common.ChannelStatusManuallyDisabled).Error)
	require.NoError(t, model.UpdateAbilityStatus(fixed.Id, false))
	model.InitChannelCache()
	assert.Equal(t, 503, upload().status)
	assert.Empty(t, h.upstream.captured(), "a disabled fixed channel must not send the file to an unrelated upstream")
}

func TestRelayFileStreamingAndUploadLimit(t *testing.T) {
	h := newRelayHarness(t)
	require.NoError(t, model.DB.AutoMigrate(&model.RelayFile{}))
	oldLimit := constant.MaxFileUploadMB
	constant.MaxFileUploadMB = 1
	t.Cleanup(func() { constant.MaxFileUploadMB = oldLimit })
	ct, body := multipartRequest(t, map[string]string{"purpose": "user_data"}, formFile{"file", "clip.mp4", "video/mp4", []byte("first chunk and second chunk")})
	prefix, rest, found := strings.Cut(body, "second chunk")
	require.True(t, found)
	received := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := make([]byte, len(prefix))
		_, err := io.ReadFull(r.Body, first)
		assert.NoError(t, err)
		received <- string(first)
		tail, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Equal(t, "second chunk"+rest, string(tail))
		_, _ = io.WriteString(w, fileReply)
	}))
	t.Cleanup(upstream.Close)
	ch := h.newChannel(constant.ChannelTypeOpenAI, "streaming")
	ch.BaseURL = &upstream.URL
	h.install(t, ch)
	res := h.send(t, "/v1/files", ct, strings.Repeat("a", 1<<20+1))
	require.Equal(t, 413, res.status, res.body)
	reader, writer := io.Pipe()
	defer writer.Close()
	req, err := http.NewRequestWithContext(t.Context(), "POST", h.gateway.URL+"/v1/files", reader)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+relayTestToken)
	req.Header.Set("Content-Type", ct)
	done := make(chan error, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			defer resp.Body.Close()
			assert.Equal(t, 200, resp.StatusCode)
			_, err = io.Copy(io.Discard, resp.Body)
		}
		done <- err
	}()
	_, err = io.WriteString(writer, prefix)
	require.NoError(t, err)
	select {
	case first := <-received:
		assert.Equal(t, prefix, first)
	case <-time.After(5 * time.Second):
		t.Fatal("upstream did not receive the first chunk before the end of the upload")
	}
	_, err = io.WriteString(writer, "second chunk"+rest)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	require.NoError(t, <-done)
	h.waitIdle(t)
}
