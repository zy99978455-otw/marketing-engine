package factory

import (
	"context"
	"testing"

	db "marketing-engine/db/sqlc"
	"marketing-engine/util"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestSeedSupplyChainAndCampaign(t *testing.T) {
	cfg, err := util.LoadConfig("../..")
	require.NoError(t, err)

	pool, err := pgxpool.New(context.Background(), cfg.DBURL)
	require.NoError(t, err)
	defer pool.Close()

	store := db.NewStore(pool)

	fx := SeedSupplyChain(t, store, 6)
	require.Len(t, fx.Codes, 6)
	require.Equal(t, int32(6), fx.Box.RemainQuota)

	camp, prize := SeedBaseCampaignWithPrize(t, store, 100)
	require.Equal(t, "ACTIVE", camp.Status)
	require.Equal(t, int64(500), prize.AmountCents)
}
