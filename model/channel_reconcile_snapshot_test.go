package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func useChannelReconcileTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{TablePrefix: "reconcile_test_"},
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	previousDB := DB
	DB = db
	t.Cleanup(func() {
		DB = previousDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&ChannelReconcileSnapshot{}))
	return db
}

func TestChannelReconcileSnapshotQueries(t *testing.T) {
	db := useChannelReconcileTestDB(t)

	snapshots := []*ChannelReconcileSnapshot{
		{ChannelId: 1, UpstreamType: "new-api", CapturedAt: 100, UpstreamTotalUsedQuota: 1000, QuotaPerUnit: 100},
		{ChannelId: 1, UpstreamType: "new-api", CapturedAt: 200, UpstreamTotalUsedQuota: 1250, QuotaPerUnit: 100},
		{ChannelId: 1, UpstreamType: "new-api", CapturedAt: 300, UpstreamTotalUsedQuota: 1500, QuotaPerUnit: 100},
	}
	for _, snapshot := range snapshots {
		require.NoError(t, CreateChannelReconcileSnapshot(snapshot))
	}
	require.NoError(t, db.Create(&ChannelReconcileSnapshot{
		ChannelId: 2, UpstreamType: "sub2api", CapturedAt: 400, BalanceUsd: floatPtr(1.5),
	}).Error)

	snapshot, err := GetReconcileSnapshotAtOrBefore(1, 250)
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	require.Equal(t, int64(200), snapshot.CapturedAt)

	snapshot, err = GetReconcileSnapshotAtOrBefore(1, 99)
	require.NoError(t, err)
	require.Nil(t, snapshot)

	latest, err := GetLatestReconcileSnapshot(1)
	require.NoError(t, err)
	require.NotNil(t, latest)
	require.Equal(t, int64(300), latest.CapturedAt)

	oldest, newest, ok, err := GetReconcileSnapshotBounds(1)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(100), oldest)
	require.Equal(t, int64(300), newest)

	_, _, ok, err = GetReconcileSnapshotBounds(99)
	require.NoError(t, err)
	require.False(t, ok)

	deleted, err := DeleteChannelReconcileSnapshotsBefore(250)
	require.NoError(t, err)
	require.Equal(t, int64(2), deleted)

	oldest, newest, ok, err = GetReconcileSnapshotBounds(1)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(300), oldest)
	require.Equal(t, int64(300), newest)
}

func TestDeleteChannelReconcileSnapshotsCutoffIsExclusive(t *testing.T) {
	db := useChannelReconcileTestDB(t)
	for _, capturedAt := range []int64{10, 20} {
		require.NoError(t, CreateChannelReconcileSnapshot(&ChannelReconcileSnapshot{
			ChannelId: 7, UpstreamType: "new-api", CapturedAt: capturedAt,
		}))
	}
	deleted, err := DeleteChannelReconcileSnapshotsBefore(20)
	require.NoError(t, err)
	require.Equal(t, int64(1), deleted)

	var remaining int64
	require.NoError(t, db.Model(&ChannelReconcileSnapshot{}).Where("channel_id = ?", 7).Count(&remaining).Error)
	require.Equal(t, int64(1), remaining)
}

func floatPtr(v float64) *float64 {
	return &v
}
