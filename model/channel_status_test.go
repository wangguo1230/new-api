package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func runChannelDatabaseMatrix(t *testing.T, prefix string, run func(*testing.T, *gorm.DB)) {
	t.Helper()
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "channel-tags.db"))
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(2)
			previousDB, previousType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
				assert.NoError(t, db.Migrator().DropTable(&Ability{}, &Channel{}, &SystemTask{}))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}, &SystemTask{}))
			var version string
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)

			run(t, db)
		})
	}
}

func TestBatchSetChannelTagDatabaseMatrix(t *testing.T) {
	runChannelDatabaseMatrix(t, "channel_tag_test_", func(t *testing.T, db *gorm.DB) {
		oldTag, newTag := "old-tag", "new-tag"
		priority, weight := int64(7), uint(23)
		channels := []Channel{
			{Name: "enabled", Status: common.ChannelStatusEnabled},
			{Name: "disabled", Status: common.ChannelStatusAutoDisabled},
			{Name: "unselected", Status: common.ChannelStatusEnabled},
		}
		for i := range channels {
			channel := &channels[i]
			channel.Models, channel.Group = "model-a,model-b", "default,second"
			channel.Tag, channel.Priority, channel.Weight = &oldTag, &priority, &weight
			require.NoError(t, db.Create(channel).Error)
			require.NoError(t, channel.AddAbilities(db))
		}
		ids := []int{channels[0].Id, channels[1].Id}
		for _, tc := range []struct {
			name string
			tag  *string
		}{
			{name: "set", tag: &newTag},
			{name: "clear", tag: nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				require.NoError(t, BatchSetChannelTag(ids, tc.tag))
				for i, channel := range channels {
					wantTag := tc.tag
					if i == 2 {
						wantTag = &oldTag
					}
					var stored Channel
					require.NoError(t, db.First(&stored, channel.Id).Error)
					assert.Equal(t, wantTag, stored.Tag, channel.Name)
					assert.Equal(t, channel.Status, stored.Status, channel.Name)
					var abilities []Ability
					require.NoError(t, db.Where("channel_id = ?", channel.Id).Find(&abilities).Error)
					require.Len(t, abilities, 4)
					for _, ability := range abilities {
						assert.Equal(t, wantTag, ability.Tag, channel.Name)
						assert.Equal(t, channel.Status == common.ChannelStatusEnabled, ability.Enabled, channel.Name)
						assert.Equal(t, channel.Priority, ability.Priority, channel.Name)
						assert.Equal(t, weight, ability.Weight, channel.Name)
					}
				}
			})
		}
	})
}

func setChannelStatusSettingForTest(t *testing.T, setting operation_setting.ChannelStatusSetting) {
	t.Helper()
	require.True(t, handleConfigUpdate("channel_status_setting.enabled", strconv.FormatBool(setting.Enabled)))
	groupsJSON, err := common.Marshal(setting.MonitoredGroups)
	require.NoError(t, err)
	require.True(t, handleConfigUpdate("channel_status_setting.monitored_groups", string(groupsJSON)))
	modelsJSON, err := common.Marshal(setting.MonitoredModels)
	require.NoError(t, err)
	require.True(t, handleConfigUpdate("channel_status_setting.monitored_models", string(modelsJSON)))
	require.True(t, handleConfigUpdate("channel_status_setting.poll_interval_minutes", strconv.Itoa(setting.PollIntervalMinutes)))
}

func TestPricingSupportsChatSkipsNonChatModels(t *testing.T) {
	assert.False(t, pricingSupportsChat(Pricing{
		ModelName:              "text-embedding-3-small",
		SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
	}))
	assert.False(t, pricingSupportsChat(Pricing{
		ModelName:              "gpt-image-1",
		SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
	}))
	assert.False(t, pricingSupportsChat(Pricing{
		ModelName:              "gpt-5.6-sol",
		SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeEmbeddings},
	}))
	assert.True(t, pricingSupportsChat(Pricing{
		ModelName:              "gpt-5.6-sol",
		SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
	}))
	assert.True(t, pricingSupportsChat(Pricing{ModelName: "claude-3-5-haiku"}))
}

func TestPublicGroupStatusesDatabaseMatrix(t *testing.T) {
	runChannelDatabaseMatrix(t, "public_group_status_test_", func(t *testing.T, db *gorm.DB) {
		channels := []Channel{{Name: "A", Group: "default, vip", Status: common.ChannelStatusEnabled}, {Name: "B", Status: common.ChannelStatusAutoDisabled}, {Name: "C", Group: "main", Status: common.ChannelStatusEnabled}}
		require.NoError(t, db.Create(&channels).Error)
		t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(&ChannelProbeLog{})) })
		require.NoError(t, db.AutoMigrate(&ChannelProbeLog{}))
		now := time.Now()
		windowStart := now.Add(-7 * 24 * time.Hour).Unix()
		for i := range 62 {
			stamp := now.Unix() - 100 + int64(i)
			if i == 0 {
				stamp = windowStart - 1
			}
			require.NoError(t, db.Create(&ChannelProbeLog{GroupName: "vip", Model: "cheap-model", CreatedAt: stamp, Success: i != 61, LatencyMs: int64(i)}).Error)
		}
		previous := operation_setting.GetChannelStatusSetting()
		t.Cleanup(func() { setChannelStatusSettingForTest(t, previous) })
		setChannelStatusSettingForTest(t, operation_setting.ChannelStatusSetting{
			Enabled:             true,
			MonitoredGroups:     []string{"vip", "main", "missing"},
			PollIntervalMinutes: 5,
		})
		data, err := PublicGroupStatuses(t.Context(), now, 7)
		require.NoError(t, err)
		require.Len(t, data, 3)
		assert.Equal(t, "vip", data[0].Group)
		assert.Equal(t, ChannelProbeStatusUnhealthy, data[0].Status)
		body, err := common.Marshal(data)
		require.NoError(t, err)
		assert.NotContains(t, string(body), `"model":`)
		assert.NotContains(t, string(body), "cheap-model")
		assert.NotContains(t, string(body), `"failed_attempts":`)
		assert.NotContains(t, string(body), `"api_key":`)
		require.NotNil(t, data[0].Availability)
		assert.InDelta(t, 6000.0/61, *data[0].Availability, 1e-9)
		require.NotNil(t, data[0].LatencyMs)
		assert.EqualValues(t, 61, *data[0].LatencyMs)
		assert.EqualValues(t, now.Unix()-39, data[0].LastProbedAt)
		require.Len(t, data[0].History, 60)
		assert.True(t, data[0].History[0].Succeeded)
		assert.EqualValues(t, 2, data[0].History[0].LatencyMs)
		assert.False(t, data[0].History[59].Succeeded)
		assert.EqualValues(t, 61, data[0].History[59].LatencyMs)
		assert.Equal(t, "main", data[1].Group)
		assert.Equal(t, ChannelProbeStatusUnknown, data[1].Status)
		assert.Equal(t, []PublicGroupStatusSample{}, data[1].History)
		assert.Nil(t, data[1].Availability)
		assert.Nil(t, data[1].LatencyMs)
		assert.Equal(t, "missing", data[2].Group)
		groups, err := AvailableChannelGroups(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []string{"default", "main", "vip"}, groups)
	})
}

// channelsRevision is the id of the newest channels sync task, 0 without one.
func channelsRevision(t *testing.T) int64 {
	t.Helper()
	revisions, err := GetLatestSyncRevisions()
	require.NoError(t, err)
	return revisions[SyncTopicChannels]
}

func setupChannelStatusTest(t *testing.T) {
	t.Helper()
	truncateTables(t)
	require.NoError(t, DB.Exec("DELETE FROM abilities").Error)
	require.NoError(t, DB.Exec("DELETE FROM channels").Error)

	memoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		common.MemoryCacheEnabled = memoryCacheEnabled
	})
}

func TestUpdateChannelStatusPersistsMultiKeyState(t *testing.T) {
	setupChannelStatusTest(t)

	channel := Channel{
		Name:   "multi-key-status",
		Key:    "key-a\nkey-b",
		Status: common.ChannelStatusEnabled,
		ChannelInfo: ChannelInfo{
			IsMultiKey:           true,
			MultiKeySize:         2,
			MultiKeyMode:         constant.MultiKeyModePolling,
			MultiKeyPollingIndex: 1,
		},
	}
	require.NoError(t, DB.Create(&channel).Error)

	changed := UpdateChannelStatus(channel.Id, "key-a", common.ChannelStatusAutoDisabled, "provider rejected key")
	require.True(t, changed)

	var stored Channel
	require.NoError(t, DB.First(&stored, channel.Id).Error)
	assert.Equal(t, common.ChannelStatusEnabled, stored.Status)
	assert.Equal(t, common.ChannelStatusAutoDisabled, stored.ChannelInfo.MultiKeyStatusList[0])
	assert.Equal(t, "provider rejected key", stored.ChannelInfo.MultiKeyDisabledReason[0])
	assert.NotZero(t, stored.ChannelInfo.MultiKeyDisabledTime[0])
	assert.Equal(t, 1, stored.ChannelInfo.MultiKeyPollingIndex)
}

// writeAfterNextChannelRead stands for another node: right after the next
// read of the channel, before the writer under test writes, it stores the
// columns write returns for the channel it reads.
func writeAfterNextChannelRead(t *testing.T, channelID int, write func(stored *Channel) map[string]any) {
	t.Helper()
	var done atomic.Bool
	require.NoError(t, DB.Callback().Query().After("gorm:query").Register("test:other_node_write", func(tx *gorm.DB) {
		if !strings.HasSuffix(tx.Statement.Table, "channels") || !done.CompareAndSwap(false, true) {
			return
		}
		var stored Channel
		require.NoError(t, DB.First(&stored, "id = ?", channelID).Error)
		require.NoError(t, DB.Model(&Channel{}).Where("id = ?", channelID).Updates(write(&stored)).Error)
	}))
	t.Cleanup(func() { _ = DB.Callback().Query().Remove("test:other_node_write") })
}

// A writer of other_info writes back only while no other writer, on any node,
// changed it since the read; otherwise it reads again, so both changes are
// kept. It writes its own columns only, so a stale read never puts back the
// key, counters, models or channel_info another writer stored.
func TestChannelOtherInfoWritesKeepConcurrentChanges(t *testing.T) {
	useScheduledChannelDatabase(t)
	common.MemoryCacheEnabled = false

	t.Run("a status change and a balance query of another node", func(t *testing.T) {
		channel := Channel{Name: "status-race", Key: "original-key", Status: common.ChannelStatusEnabled, Models: "original-model", Group: "default", UsedQuota: 100}
		require.NoError(t, channel.Insert())
		concurrentInfo := ChannelInfo{MultiKeyMode: constant.MultiKeyModePolling, MultiKeyPollingIndex: 1}
		writeAfterNextChannelRead(t, channel.Id, func(stored *Channel) map[string]any {
			info := stored.GetOtherInfo()
			info[channelBalanceDetailKey] = map[string]any{"amount": 7, "currency": "USD"}
			stored.SetOtherInfo(info)
			return map[string]any{
				"other_info":   stored.OtherInfo,
				"key":          "rotated-key",
				"used_quota":   gorm.Expr("used_quota + ?", 250),
				"models":       "concurrent-model",
				"channel_info": concurrentInfo,
			}
		})

		require.True(t, UpdateChannelStatus(channel.Id, "", common.ChannelStatusManuallyDisabled, "manual operation"))

		var stored Channel
		require.NoError(t, DB.First(&stored, channel.Id).Error)
		assert.Equal(t, common.ChannelStatusManuallyDisabled, stored.Status)
		assert.Equal(t, "manual operation", stored.GetOtherInfo()["status_reason"])
		detail := stored.GetBalanceDetail()
		require.NotNil(t, detail, stored.OtherInfo)
		require.NotNil(t, detail.Amount)
		assert.Equal(t, 7.0, *detail.Amount)
		assert.Equal(t, "rotated-key", stored.Key)
		assert.Equal(t, int64(350), stored.UsedQuota)
		assert.Equal(t, "concurrent-model", stored.Models)
		assert.Equal(t, concurrentInfo, stored.ChannelInfo)
	})

	t.Run("a balance query and a status change of another node", func(t *testing.T) {
		channel := Channel{Name: "balance-race", Key: "key", Status: common.ChannelStatusEnabled, Models: "balance-model", Group: "default"}
		require.NoError(t, channel.Insert())
		// A channel stored before other_info was written has it NULL.
		require.NoError(t, DB.Model(&Channel{}).Where("id = ?", channel.Id).Update("other_info", gorm.Expr("NULL")).Error)
		writeAfterNextChannelRead(t, channel.Id, func(stored *Channel) map[string]any {
			info := stored.GetOtherInfo()
			info["status_reason"] = "other node"
			stored.SetOtherInfo(info)
			return map[string]any{"other_info": stored.OtherInfo, "status": common.ChannelStatusManuallyDisabled}
		})
		amount := 3.5
		detail, err := UpdateChannelBalanceDetail(channel.Id, func(*ChannelBalanceDetail) (*ChannelBalanceDetail, *float64) {
			return &ChannelBalanceDetail{BalanceResult: jsplugin.BalanceResult{Amount: &amount, Currency: "USD"}}, &amount
		})
		require.NoError(t, err)
		require.NotNil(t, detail)

		var stored Channel
		require.NoError(t, DB.First(&stored, channel.Id).Error)
		assert.Equal(t, common.ChannelStatusManuallyDisabled, stored.Status)
		assert.Equal(t, "other node", stored.GetOtherInfo()["status_reason"])
		assert.Equal(t, 3.5, stored.Balance)
		assert.NotZero(t, stored.BalanceUpdatedTime)
		require.NotNil(t, stored.GetBalanceDetail())
		assert.Equal(t, 3.5, *stored.GetBalanceDetail().Amount)

		// Storing the same failure twice writes the same values again, which
		// MySQL reports as no changed row.
		for range 2 {
			_, err = UpdateChannelBalanceDetail(channel.Id, func(stored *ChannelBalanceDetail) (*ChannelBalanceDetail, *float64) {
				stored.Error = "upstream failed"
				return stored, nil
			})
			require.NoError(t, err)
		}
		require.NoError(t, DB.First(&stored, channel.Id).Error)
		assert.Equal(t, "upstream failed", stored.GetBalanceDetail().Error)
		assert.Equal(t, "other node", stored.GetOtherInfo()["status_reason"])
	})
}

func TestAutoDisableKeepsManualDisable(t *testing.T) {
	for _, cacheEnabled := range []bool{false, true} {
		for _, tc := range []struct {
			name          string
			multiKey      bool
			initialStatus int
			wantChanged   bool
			wantStatus    int
		}{
			{name: "single key manual disable is kept", initialStatus: common.ChannelStatusManuallyDisabled, wantStatus: common.ChannelStatusManuallyDisabled},
			{name: "multi key manual disable is kept", multiKey: true, initialStatus: common.ChannelStatusManuallyDisabled, wantStatus: common.ChannelStatusManuallyDisabled},
			{name: "single key enabled is auto disabled", initialStatus: common.ChannelStatusEnabled, wantChanged: true, wantStatus: common.ChannelStatusAutoDisabled},
			{name: "multi key enabled is auto disabled", multiKey: true, initialStatus: common.ChannelStatusEnabled, wantChanged: true, wantStatus: common.ChannelStatusAutoDisabled},
		} {
			t.Run(fmt.Sprintf("cache=%t/%s", cacheEnabled, tc.name), func(t *testing.T) {
				setupChannelStatusTest(t)
				common.MemoryCacheEnabled = cacheEnabled

				channel := Channel{Name: t.Name(), Key: "key-a", Status: tc.initialStatus, Models: "test-model", Group: "default"}
				usingKey := "key-a"
				if tc.multiKey {
					// key-b already failed, so a failure on key-a disables every key.
					channel.Key = "key-a\nkey-b"
					channel.ChannelInfo = ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyStatusList: map[int]int{1: common.ChannelStatusAutoDisabled}}
				}
				channel.SetOtherInfo(map[string]any{"status_reason": "manual operation", "status_time": int64(1234)})
				require.NoError(t, channel.Insert())
				InitChannelCache()

				changed := UpdateChannelStatus(channel.Id, usingKey, common.ChannelStatusAutoDisabled, "provider rejected key")
				assert.Equal(t, tc.wantChanged, changed)

				stored, err := GetChannelById(channel.Id, true)
				require.NoError(t, err)
				assert.Equal(t, tc.wantStatus, stored.Status)
				if !tc.wantChanged {
					assert.Equal(t, "manual operation", stored.GetOtherInfo()["status_reason"])
					assert.Equal(t, float64(1234), stored.GetOtherInfo()["status_time"])
					assert.Equal(t, channel.ChannelInfo.MultiKeyStatusList, stored.ChannelInfo.MultiKeyStatusList)
				}
				var abilities []Ability
				require.NoError(t, DB.Where("channel_id = ?", channel.Id).Find(&abilities).Error)
				require.NotEmpty(t, abilities)
				for _, ability := range abilities {
					assert.False(t, ability.Enabled)
				}
				if cacheEnabled {
					cached, err := CacheGetChannel(channel.Id)
					require.NoError(t, err)
					assert.Equal(t, tc.wantStatus, cached.Status)
					assert.Equal(t, stored.ChannelInfo.MultiKeyStatusList, cached.ChannelInfo.MultiKeyStatusList)
				}
			})
		}
	}
}

// A status set by hand reaches every node at once through the channels topic.
// An automatic change, made for the key a request or a channel test used, is
// left to the periodic channel sync and bumps nothing.
func TestUpdateChannelStatusBumpsChannelsOnlyForChangesByHand(t *testing.T) {
	for _, cacheEnabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache=%t", cacheEnabled), func(t *testing.T) {
			setupChannelStatusTest(t)
			common.MemoryCacheEnabled = cacheEnabled
			revision := func() int64 { return channelsRevision(t) }
			single := Channel{Name: "status-single", Key: "key-a", Status: common.ChannelStatusEnabled, Models: "status-model", Group: "default"}
			multi := Channel{Name: "status-multi", Key: "key-a\nkey-b", Status: common.ChannelStatusEnabled, Models: "status-model", Group: "default",
				ChannelInfo: ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModePolling}}
			require.NoError(t, single.Insert())
			require.NoError(t, multi.Insert())
			InitChannelCache()

			for _, step := range []struct {
				name     string
				id       int
				usingKey string
				status   int
				bump     bool
			}{
				{name: "a request disables a key", id: multi.Id, usingKey: "key-a", status: common.ChannelStatusAutoDisabled},
				{name: "a request disables a single-key channel", id: single.Id, usingKey: "key-a", status: common.ChannelStatusAutoDisabled},
				{name: "a test re-enables the channel", id: single.Id, usingKey: "key-a", status: common.ChannelStatusEnabled},
				{name: "an admin disables a channel", id: single.Id, status: common.ChannelStatusManuallyDisabled, bump: true},
				{name: "an admin disables it again", id: single.Id, status: common.ChannelStatusManuallyDisabled},
				{name: "an admin enables a channel", id: single.Id, status: common.ChannelStatusEnabled, bump: true},
				{name: "an admin disables a multi-key channel", id: multi.Id, status: common.ChannelStatusManuallyDisabled, bump: true},
			} {
				before := revision()
				changed := UpdateChannelStatus(step.id, step.usingKey, step.status, step.name)
				assert.Equal(t, step.bump || step.usingKey != "", changed, step.name)
				assert.Equal(t, step.bump, before != revision(), step.name)
			}
		})
	}
}

// The master runs a plugin's scheduled hook when a key is disabled
// automatically, so a follower's automatic disable of such a key bumps the
// channels topic; the master's own, or one for a plugin without the hook,
// does not.
func TestAutoDisableOfAScheduledPluginKeyBumpsChannelsOnFollowers(t *testing.T) {
	setupChannelStatusTest(t)
	master := common.IsMasterNode
	t.Cleanup(func() { common.IsMasterNode = master })
	for key, hooks := range map[string]string{
		"status-scheduled": `export function scheduled() { return {next: 3600}; }`,
		"status-plain":     "",
	} {
		_, err := jsplugin.DefaultRegistry.Register(`export const meta = {apiVersion: 1, key: "`+key+`", name: "Status", version: "1.0.0", author: {name: "Test"}, relay: [{incoming_path: "/v1/chat/completions", upstream_path: "/chat"}]};`+hooks, jsplugin.Options{})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, jsplugin.DefaultRegistry.Unregister(key)) })
	}
	revision := func() int64 { return channelsRevision(t) }

	for _, tc := range []struct {
		plugin string
		master bool
		bump   bool
	}{
		{plugin: "status-scheduled", bump: true},
		{plugin: "status-scheduled", master: true},
		{plugin: "status-plain"},
	} {
		t.Run(fmt.Sprintf("%s/master=%t", tc.plugin, tc.master), func(t *testing.T) {
			common.IsMasterNode = tc.master
			channel := Channel{Type: constant.ChannelTypeTaskPlugin, Name: t.Name(), Key: "key-a", Status: common.ChannelStatusEnabled, Models: "status-model", Group: "default"}
			channel.SetSetting(dto.ChannelSettings{TaskPluginKey: tc.plugin})
			require.NoError(t, channel.Insert())

			before := revision()
			require.True(t, UpdateChannelStatus(channel.Id, "key-a", common.ChannelStatusAutoDisabled, "quota"))
			assert.Equal(t, tc.bump, before != revision())
		})
	}
}

func TestChannelProbeTokenDatabaseMatrix(t *testing.T) {
	runChannelDatabaseMatrix(t, "probe_token_test_", func(t *testing.T, db *gorm.DB) {
		t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(&Token{}, &User{})) })
		require.NoError(t, db.AutoMigrate(&User{}, &Token{}))
		users := []User{
			{Username: "customer", AffCode: "cust", Role: common.RoleCommonUser, Status: common.UserStatusEnabled},
			{Username: "operator", AffCode: "root", Role: common.RoleRootUser, Status: common.UserStatusEnabled},
		}
		require.NoError(t, db.Create(&users).Error)
		customerID, rootID := users[0].Id, users[1].Id
		tokens := []Token{
			{UserId: customerID, Name: "channel-probe", Group: "vip", Key: "customer-key", UnlimitedQuota: true},
			{UserId: rootID, Name: "personal", Group: "vip", Key: "personal-key", UnlimitedQuota: true},
			{UserId: rootID, Name: "channel-probe", Group: "other", Key: "other-key", UnlimitedQuota: true},
			{UserId: rootID, Name: "channel-probe", Group: "vip", Key: "expired-key", UnlimitedQuota: true, ExpiredTime: time.Now().Unix() - 1},
			{UserId: rootID, Name: "channel-probe", Group: "vip", Key: "spent-key"},
			{UserId: rootID, Name: "channel-probe", Group: "vip", Key: "probe-key", RemainQuota: 100, ModelLimitsEnabled: true, ModelLimits: "allowed"},
		}
		require.NoError(t, db.Create(&tokens).Error)
		token, err := FindProbeTokenForGroup("vip", "blocked")
		require.Error(t, err)
		assert.Nil(t, token)
		token, err = FindProbeTokenForGroup("vip", "allowed")
		require.NoError(t, err)
		require.NotNil(t, token)
		assert.Equal(t, tokens[5].Id, token.Id)
		require.NoError(t, db.Model(&users[1]).Update("status", common.UserStatusDisabled).Error)
		token, err = FindProbeTokenForGroup("vip", "allowed")
		require.Error(t, err)
		assert.Nil(t, token)
	})
}

func TestRelayFileDatabaseMatrix(t *testing.T) {
	runChannelDatabaseMatrix(t, "relay_file_test_", func(t *testing.T, db *gorm.DB) {
		require.NoError(t, db.AutoMigrate(&RelayFile{}))
		t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(&RelayFile{})) })
		ch := Channel{Name: "file-test", Type: constant.ChannelTypeOpenAI, Group: "default", Status: common.ChannelStatusEnabled, Models: "model-a", Key: "opaque"}
		require.NoError(t, ch.Insert())
		ctx := t.Context()
		channels, abilities, err := FileChannelsForGroups(ctx, []string{"default"}, ch.Id)
		require.NoError(t, err)
		require.Len(t, channels, 1)
		assert.Empty(t, channels[0].Key)
		require.Len(t, abilities[ch.Id], 1)
		assert.Equal(t, "model-a", abilities[ch.Id][0].Model)
		ch.SetSetting(dto.ChannelSettings{FileUploadGroups: []string{"default"}})
		require.NoError(t, db.Model(&ch).Updates(map[string]any{"setting": ch.Setting, "status": common.ChannelStatusManuallyDisabled}).Error)
		require.NoError(t, UpdateAbilityStatus(ch.Id, false))
		channels, abilities, err = FileChannelsForGroups(ctx, []string{"default"}, 0)
		require.NoError(t, err)
		require.Len(t, channels, 1)
		assert.Equal(t, []string{"default"}, channels[0].GetSetting().FileUploadGroups)
		assert.Empty(t, abilities[ch.Id])
		rows := []RelayFile{
			{UserID: 1, TokenID: 2, ChannelID: ch.Id, FileID: "file-A", GroupName: "default", CreatedAt: 100, Purpose: "user_data", Metadata: "音视频"},
			{UserID: 1, TokenID: 2, ChannelID: ch.Id, FileID: "file-B", GroupName: "default", CreatedAt: 100, Purpose: "user_data"},
			{UserID: 1, TokenID: 2, ChannelID: ch.Id, FileID: "file-C", GroupName: "default", CreatedAt: 101, ExpiresAt: 102},
			{UserID: 1, TokenID: 3, ChannelID: ch.Id, FileID: "file-A", GroupName: "default", CreatedAt: 103},
		}
		require.NoError(t, db.Create(&rows).Error)
		scope := RelayFileScope{UserID: 1, TokenID: 2, Groups: []string{"default"}}
		found, err := scope.Find(ctx, map[string]bool{"file-A": true, "file-B": true})
		require.NoError(t, err)
		assert.Len(t, found, 2)
		for _, id := range []string{"file-a", "file-C", "../secret"} {
			_, err = scope.Find(ctx, map[string]bool{id: true})
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
		}
		page, err := scope.List(ctx, "", "", false, 1)
		require.NoError(t, err)
		require.Len(t, page, 2)
		assert.Equal(t, "file-B", page[0].FileID)
		page, err = scope.List(ctx, page[0].FileID, "user_data", false, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, "音视频", page[0].Metadata)
		require.NoError(t, DeleteExpiredRelayFiles(102))
		var remaining int64
		require.NoError(t, db.Model(&RelayFile{}).Count(&remaining).Error)
		assert.Equal(t, int64(3), remaining)
		scope.UserID = 4
		_, err = scope.Find(ctx, map[string]bool{"file-A": true})
		assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	})
}
