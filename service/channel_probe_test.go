package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestChannelProbeFallback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	previous := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = previous
		assert.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.ChannelProbeLog{}))
	users := []model.User{
		{Username: "customer", AffCode: "member", Role: common.RoleCommonUser, Status: common.UserStatusEnabled},
		{Username: "operator", AffCode: "admin", Role: common.RoleRootUser, Status: common.UserStatusEnabled},
	}
	require.NoError(t, db.Create(&users).Error)
	tokens := []model.Token{
		{UserId: users[0].Id, Name: "channel-probe", Group: "vip", Key: "customer-key", UnlimitedQuota: true},
		{UserId: users[1].Id, Name: "channel-probe", Group: "vip", Key: "operator-probe-key", UnlimitedQuota: true,
			ModelLimitsEnabled: true, ModelLimits: "first,empty,next,unused"},
	}
	require.NoError(t, db.Create(&tokens).Error)
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer sk-operator-probe-key", r.Header.Get("Authorization"))
		var request struct {
			Model     string `json:"model"`
			MaxTokens int    `json:"max_tokens"`
		}
		if !assert.NoError(t, common.DecodeJson(r.Body, &request)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		assert.Equal(t, 1, request.MaxTokens)
		requested = append(requested, request.Model)
		switch request.Model {
		case "first":
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, `{"error":{"message":"echo %s"}}`, r.Header.Get("Authorization"))
		case "empty":
			fmt.Fprint(w, `{"choices":[]}`)
		case "next":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":4,"completion_tokens":1}}`)
		default:
			t.Errorf("unexpected model %q", request.Model)
		}
	}))
	defer server.Close()
	assert.True(t, probeChannelGroup(t.Context(), server.Client(), server.URL, "vip", "manual",
		[]string{"first", "blocked", "empty", "next", "unused"}))
	assert.False(t, probeChannelGroup(t.Context(), server.Client(), server.URL, "vip", "manual",
		[]string{"first", "blocked"}))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.False(t, probeChannelGroup(ctx, server.Client(), server.URL, "vip", "manual", []string{"next"}))
	server.Close()
	assert.Equal(t, []string{"first", "empty", "next", "first"}, requested)

	logs, err := model.ListChannelProbeLogs(t.Context(), "vip", 10)
	require.NoError(t, err)
	require.Len(t, logs, 3)
	assert.Zero(t, logs[0].AttemptCount)
	assert.Contains(t, logs[0].ErrorMessage, "cancelled")
	assert.False(t, logs[1].Success)
	assert.Equal(t, 2, logs[1].AttemptCount)
	assert.Empty(t, logs[1].ApiKey)
	assert.Zero(t, logs[1].TokenId)
	assert.Zero(t, logs[1].StatusCode)
	assert.True(t, logs[2].Success)
	assert.True(t, logs[2].Fallback)
	assert.Equal(t, 4, logs[2].AttemptCount)
	assert.Equal(t, "next", logs[2].Model)
	assert.Equal(t, tokens[1].Id, logs[2].TokenId)
	assert.Equal(t, 5, logs[2].TotalTokens)
	assert.Contains(t, logs[2].FailedAttempts, "HTTP 503")
	assert.Contains(t, logs[2].FailedAttempts, "invalid probe response")
	assert.Empty(t, logs[2].ErrorMessage)
	raw, err := common.Marshal(logs)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "operator-probe-key")
	assert.NotContains(t, string(raw), "customer-key")
	assert.NotContains(t, string(raw), "echo ")
}
