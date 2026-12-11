package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSumUsedQuotaByChannelRangeAndHourly(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	previousLogDB := LOG_DB
	previousType := common.LogDatabaseType()
	LOG_DB = db
	common.SetLogDatabaseType(common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		LOG_DB = previousLogDB
		common.SetLogDatabaseType(previousType)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&Log{}))

	logs := []Log{
		{CreatedAt: 7200, Type: LogTypeConsume, ChannelId: 1, Quota: 100},
		{CreatedAt: 7300, Type: LogTypeConsume, ChannelId: 1, Quota: 200},
		{CreatedAt: 7200, Type: LogTypeConsume, ChannelId: 2, Quota: 50},
		{CreatedAt: 7200, Type: LogTypeTopup, ChannelId: 1, Quota: 999},
		{CreatedAt: 3600, Type: LogTypeConsume, ChannelId: 1, Quota: 300},
	}
	require.NoError(t, db.Create(&logs).Error)

	byChannel, err := SumUsedQuotaByChannelRange(7000, 7400)
	require.NoError(t, err)
	require.Equal(t, map[int]int64{1: 300, 2: 50}, byChannel)

	hourly, err := SumUsedQuotaByChannelHourly(1, 7000, 7400)
	require.NoError(t, err)
	require.Equal(t, map[int64]int64{2: 300}, hourly)
}
