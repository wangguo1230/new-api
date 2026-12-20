package model

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetGroupUsageStats(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	previousDB := DB
	previousType := common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	initCol()
	t.Cleanup(func() {
		DB = previousDB
		common.SetMainDatabaseType(previousType)
		initCol()
	})

	require.NoError(t, db.AutoMigrate(&Channel{}, &User{}, &Token{}))
	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Key: "k1", Status: common.ChannelStatusEnabled, Group: "alpha, beta"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "c2", Key: "k2", Status: common.ChannelStatusManuallyDisabled, Group: "beta"}).Error)
	require.NoError(t, db.Create(&User{Id: 1, Username: "u1", Password: "p1", Group: "alpha", AffCode: "a1"}).Error)
	require.NoError(t, db.Create(&User{Id: 2, Username: "u2", Password: "p2", Group: "alpha", AffCode: "a2"}).Error)
	require.NoError(t, db.Create(&Token{Id: 1, UserId: 1, Key: "t1", Status: 1, Group: "beta"}).Error)
	require.NoError(t, db.Create(&Token{Id: 2, UserId: 1, Key: "t2", Status: 2, Group: "beta"}).Error)
	require.NoError(t, db.Create(&Token{Id: 3, UserId: 1, Key: "t3", Status: 1, Group: ""}).Error)

	stats, err := GetGroupUsageStats(context.Background())
	require.NoError(t, err)

	assert.Len(t, stats.Channels, 2)
	assert.Equal(t, "alpha, beta", stats.Channels[0].Group)
	assert.Equal(t, 2, stats.UserCounts["alpha"])
	assert.Equal(t, 2, stats.TokenCounts["beta"])
	assert.Equal(t, 1, stats.EnabledTokenCounts["beta"])
	assert.NotContains(t, stats.TokenCounts, "")
}
