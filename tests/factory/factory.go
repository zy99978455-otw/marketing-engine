package factory

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	db "marketing-engine/db/sqlc"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

var seq uint64

func nextID(prefix string) string {
	n := atomic.AddUint64(&seq, 1)
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), n)
}

// SupplyChainFixture 封装一条完整的上游货权测试数据
type SupplyChainFixture struct {
	Dealer      db.Entity
	Distributor db.Entity
	Store       db.Entity
	Box         db.BoxReverseQuota
	Codes       []db.CodeSnapshot
}

// SeedSupplyChain 一键造出：南京主号经销商 -> 分销商 -> 烟酒店 -> 1箱N瓶码
func SeedSupplyChain(t *testing.T, store db.Store, bottles int32) SupplyChainFixture {
	t.Helper()
	ctx := context.Background()

	dealer, err := store.CreateEntity(ctx, db.CreateEntityParams{
		EntityCode:   nextID("DLR"),
		EntityType:   "DEALER",
		Name:         "南京总经销",
		OrgCode:      "ORG_JS_NJ",
		ProvinceCode: "320000",
		CityCode:     "320100",
		DistrictCode: "320102",
	})
	require.NoError(t, err)

	distributor, err := store.CreateEntity(ctx, db.CreateEntityParams{
		EntityCode:     nextID("DST"),
		EntityType:     "DISTRIBUTOR",
		Name:           "南京玄武分销商",
		ParentEntityID: pgtype.Int8{Int64: dealer.ID, Valid: true},
		OrgCode:        "ORG_JS_NJ",
		ProvinceCode:   "320000",
		CityCode:       "320100",
		DistrictCode:   "320102",
	})
	require.NoError(t, err)

	storeEntity, err := store.CreateEntity(ctx, db.CreateEntityParams{
		EntityCode:         nextID("STR"),
		EntityType:         "STORE",
		Name:               "新街口烟酒店",
		ParentEntityID:     pgtype.Int8{Int64: distributor.ID, Valid: true},
		OrgCode:            "ORG_JS_NJ",
		ProvinceCode:       "320000",
		CityCode:           "320100",
		DistrictCode:       "320102",
		Lat:                pgtype.Float8{Float64: 32.0415, Valid: true},
		Lng:                pgtype.Float8{Float64: 118.7841, Valid: true},
		MarketLevel:        pgtype.Text{String: "GOOD", Valid: true},
		CrossRegionRateBps: 500, // 5%
	})
	require.NoError(t, err)

	box, err := store.CreateBoxQuota(ctx, db.CreateBoxQuotaParams{
		BoxCode:      nextID("BOX"),
		TotalBottles: bottles,
		RemainQuota:  bottles,
		IsUnboxed:    false,
	})
	require.NoError(t, err)

	now := time.Now()
	codes := make([]db.CodeSnapshot, 0, bottles)
	for i := int32(0); i < bottles; i++ {
		snap, err := store.CreateCodeSnapshot(ctx, db.CreateCodeSnapshotParams{
			Code:             nextID("CAP"),
			BottleCode:       nextID("BTL"),
			BoxCode:          box.BoxCode,
			BrandCode:        "BRAND_JSY",
			SkuCode:          "SKU_V3_500ML",
			SalesOrderNo:     pgtype.Text{String: nextID("ORD"), Valid: true},
			SalesOrderTime:   pgtype.Timestamptz{Time: now.Add(-48 * time.Hour), Valid: true},
			DealerCode:       pgtype.Text{String: dealer.EntityCode, Valid: true},
			DistributorCode:  pgtype.Text{String: distributor.EntityCode, Valid: true},
			StoreCode:        pgtype.Text{String: storeEntity.EntityCode, Valid: true},
			StoreInboundTime: pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true},
		})
		require.NoError(t, err)
		codes = append(codes, snap)
	}

	return SupplyChainFixture{
		Dealer:      dealer,
		Distributor: distributor,
		Store:       storeEntity,
		Box:         box,
		Codes:       codes,
	}
}

// SeedBaseCampaignWithPrize 一键造出一个已审批生效的消费者基础活动（100%中5元红包）
func SeedBaseCampaignWithPrize(t *testing.T, store db.Store, stock int32) (db.Campaign, db.CampaignPrize) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()

	camp, err := store.CreateCampaign(ctx, db.CreateCampaignParams{
		CampaignCode:         nextID("CMP_BASE"),
		Name:                 "国缘V3消费者基础开瓶活动",
		CampaignType:         "CONSUMER_BASE",
		PlayForm:             pgtype.Text{String: "RED_PACKET_COUPON", Valid: true},
		BudgetOwner:          "HQ",
		BrandCode:            "BRAND_JSY",
		OrgCode:              "ORG_JS_NJ",
		ScopeType:            "REGION",
		ScopeGranularity:     2,
		RuleElements:         []byte(`{"sku_codes":["SKU_V3_500ML"]}`),
		ReverseMultiplier:    1,
		StackableCampaignIds: []byte(`[]`),
		OverrideCampaignIds:  []byte(`[]`),
		CrossRateLimitBps:    2000,
		Status:               "ACTIVE",
		StartAt:              pgtype.Timestamptz{Time: now.Add(-1 * time.Hour), Valid: true},
		EndAt:                pgtype.Timestamptz{Time: now.Add(24 * time.Hour), Valid: true},
		ApprovedAt:           pgtype.Timestamptz{Time: now.Add(-30 * time.Minute), Valid: true},
	})
	require.NoError(t, err)

	prize, err := store.CreateCampaignPrize(ctx, db.CreateCampaignPrizeParams{
		CampaignID:       camp.ID,
		PrizeLevel:       1,
		PrizeName:        "5元现金红包",
		RewardType:       "RED_PACKET",
		AmountCents:      500,
		FreezeDays:       0,
		ProbabilityBps:   10000,
		TotalStock:       stock,
		RemainStock:      stock,
		IsFallbackLowest: true,
	})
	require.NoError(t, err)

	return camp, prize
}
