package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	db "marketing-engine/db/sqlc"
	"marketing-engine/tests/factory"
	"marketing-engine/util"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func newTestStore(t *testing.T) db.Store {
	t.Helper()
	cfg, err := util.LoadConfig("..")
	require.NoError(t, err)

	pool, err := pgxpool.New(context.Background(), cfg.DBURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	require.NoError(t, pool.Ping(context.Background()))
	return db.NewStore(pool)
}

func TestScanOpenConcurrentSameCode(t *testing.T) {
	store := newTestStore(t)
	svc := NewScanService(store)

	fx := factory.SeedSupplyChain(t, store, 6)
	camp, prize := factory.SeedBaseCampaignWithPrize(t, store, 100)

	const concurrency = 50
	targetCode := fx.Codes[0].Code
	startCh := make(chan struct{})

	type outcome struct {
		res ScanOpenResult
		err error
	}
	results := make(chan outcome, concurrency)

	var wg sync.WaitGroup
	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		openID := fmt.Sprintf("wx_user_%d_%s", i, targetCode)
		go func(uid string) {
			defer wg.Done()
			<-startCh
			res, err := svc.ScanOpen(context.Background(), ScanOpenParams{
				Code:           targetCode,
				ConsumerOpenID: uid,
				CampaignID:     camp.ID,
				PrizeID:        prize.ID,
			})
			results <- outcome{res: res, err: err}
		}(openID)
	}

	close(startCh)
	wg.Wait()
	close(results)

	var (
		successCount int
		alreadyCount int
		winnerRes    ScanOpenResult
	)
	for out := range results {
		switch {
		case out.err == nil:
			successCount++
			winnerRes = out.res
		case errors.Is(out.err, ErrCodeAlreadyOpened):
			alreadyCount++
		default:
			t.Fatalf("unexpected error: %v", out.err)
		}
	}

	// 1. 严格 1 胜 49 败
	require.Equal(t, 1, successCount)
	require.Equal(t, concurrency-1, alreadyCount)

	// 2. 消费者钱包守恒
	require.Equal(t, int64(500), winnerRes.ConsumerWallet.Available)
	require.Equal(t, int64(500), winnerRes.ConsumerWallet.TotalEarned)

	// 3. 奖品库存严格只扣 1（100 -> 99）
	prizes, err := store.ListPrizesByCampaign(context.Background(), camp.ID)
	require.NoError(t, err)
	require.Len(t, prizes, 1)
	require.Equal(t, int32(99), prizes[0].RemainStock)
}

func TestScanOpenConcurrentSameBoxReverseQuota(t *testing.T) {
	store := newTestStore(t)
	svc := NewScanService(store)

	// 1 箱 6 瓶（箱总返利额度 = 6）
	fx := factory.SeedSupplyChain(t, store, 6)
	camp, prize := factory.SeedBaseCampaignWithPrize(t, store, 100)

	const (
		bottles       = 6
		multiplier    = 2   // 扫 1 瓶消耗 2 份箱额度 -> 整箱严格触发 3 次门店返利
		rebatePerUnit = 100 // 每份 100 分 -> 每次返利 200 分，共 600 分
	)

	startCh := make(chan struct{})
	type outcome struct {
		res ScanOpenResult
		err error
	}
	results := make(chan outcome, bottles)

	var wg sync.WaitGroup
	wg.Add(bottles)
	for i := 0; i < bottles; i++ {
		code := fx.Codes[i].Code
		openID := fmt.Sprintf("wx_box_user_%d_%s", i, code)
		go func(c, uid string) {
			defer wg.Done()
			<-startCh
			res, err := svc.ScanOpen(context.Background(), ScanOpenParams{
				Code:                     c,
				ConsumerOpenID:           uid,
				CampaignID:               camp.ID,
				PrizeID:                  prize.ID,
				ReverseMultiplier:        multiplier,
				StoreRebatePerShareCents: rebatePerUnit,
			})
			results <- outcome{res: res, err: err}
		}(code, openID)
	}

	close(startCh)
	wg.Wait()
	close(results)

	var (
		consumerWinCount int
		storeRebateCount int
	)
	for out := range results {
		require.NoError(t, out.err)
		consumerWinCount++
		if out.res.StoreRebateGranted {
			storeRebateCount++
			require.Equal(t, int64(200), out.res.StoreRebateCents)
		}
	}

	// 1. 6 瓶全部正常开瓶，严格 3 瓶拿到门店箱返利
	require.Equal(t, bottles, consumerWinCount)
	require.Equal(t, 3, storeRebateCount)

	// 2. 核对箱剩余额度归零，且门店钱包并发入账零丢失（精确 = 600 分）
	err := store.ExecTx(context.Background(), func(q db.Querier) error {
		box, err := q.GetBoxQuotaForUpdate(context.Background(), fx.Box.BoxCode)
		require.NoError(t, err)
		require.Equal(t, int32(0), box.RemainQuota)

		storeWallet, err := q.GetWalletForUpdate(context.Background(), db.GetWalletForUpdateParams{
			OwnerType:  TargetTypeStore,
			OwnerID:    fx.Store.EntityCode,
			WalletType: WalletTypeChannelFee,
		})
		require.NoError(t, err)
		require.Equal(t, int64(600), storeWallet.Available)
		require.Equal(t, int64(600), storeWallet.TotalEarned)
		require.Equal(t, int64(0), storeWallet.Frozen)
		return nil
	})
	require.NoError(t, err)
}
