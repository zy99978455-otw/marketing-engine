package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	db "marketing-engine/db/sqlc"
	"marketing-engine/engine"
	"marketing-engine/tests/factory"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

type engineFixture struct {
	brandCode  string
	storeCode  string
	code       string
	storeCamp  db.Campaign
	regionCamp db.Campaign
	topPrize   db.CampaignPrize
	lowPrize   db.CampaignPrize
}

func seedEngineScenario(t *testing.T, store db.Store) engineFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	suffix := now.UnixNano()
	brandCode := fmt.Sprintf("B_%d", suffix)

	// 复用工厂建出南京新街口门店（320000 / 320100 / 320102，GOOD 市场）
	fx := factory.SeedSupplyChain(t, store, 1)

	// 用独立 brand_code 造一个干净的盖内码，避免被库里历史活动干扰
	snap, err := store.CreateCodeSnapshot(ctx, db.CreateCodeSnapshotParams{
		Code:             fmt.Sprintf("CAP_E2E_%d", suffix),
		BottleCode:       fmt.Sprintf("BTL_E2E_%d", suffix),
		BoxCode:          fx.Box.BoxCode,
		BrandCode:        brandCode,
		SkuCode:          "SKU_V3_500ML",
		SalesOrderNo:     pgtype.Text{String: fmt.Sprintf("ORD_E2E_%d", suffix), Valid: true},
		SalesOrderTime:   pgtype.Timestamptz{Time: now.Add(-48 * time.Hour), Valid: true},
		DealerCode:       pgtype.Text{String: fx.Dealer.EntityCode, Valid: true},
		DistributorCode:  pgtype.Text{String: fx.Distributor.EntityCode, Valid: true},
		StoreCode:        pgtype.Text{String: fx.Store.EntityCode, Valid: true},
		StoreInboundTime: pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true},
	})
	require.NoError(t, err)

	// 活动 A：总部 REGION 范围托底活动（优先级更低）
	regionCamp, err := store.CreateCampaign(ctx, db.CreateCampaignParams{
		CampaignCode:         fmt.Sprintf("CMP_REG_%d", suffix),
		Name:                 "总部大区基础活动",
		CampaignType:         "CONSUMER_BASE",
		PlayForm:             pgtype.Text{String: "RED_PACKET_COUPON", Valid: true},
		BudgetOwner:          "HQ",
		BrandCode:            brandCode,
		OrgCode:              "ORG_JS_NJ",
		ScopeType:            "REGION",
		ScopeGranularity:     2,
		RuleElements:         []byte(`{"sku_codes":["SKU_V3_500ML"]}`),
		ReverseMultiplier:    1,
		StackableCampaignIds: []byte(`[]`),
		OverrideCampaignIds:  []byte(`[]`),
		CrossRateLimitBps:    2000,
		Status:               "ACTIVE",
		StartAt:              now.Add(-1 * time.Hour),
		EndAt:                now.Add(24 * time.Hour),
		ApprovedAt:           pgtype.Timestamptz{Time: now.Add(-30 * time.Minute), Valid: true},
	})
	require.NoError(t, err)

	// 活动 B：区域 STORE 精准范围活动（SCOPE 更精准，裁决应胜出）
	storeCamp, err := store.CreateCampaign(ctx, db.CreateCampaignParams{
		CampaignCode:         fmt.Sprintf("CMP_STR_%d", suffix),
		Name:                 "门店精准高额开瓶活动",
		CampaignType:         "CONSUMER_BASE",
		PlayForm:             pgtype.Text{String: "RED_PACKET_COUPON", Valid: true},
		BudgetOwner:          "REGION",
		BrandCode:            brandCode,
		OrgCode:              "ORG_JS_NJ",
		ScopeType:            "STORE",
		ScopeGranularity:     1,
		RuleElements:         []byte(`{"sku_codes":["SKU_V3_500ML"]}`),
		ReverseMultiplier:    1,
		StackableCampaignIds: []byte(`[]`),
		OverrideCampaignIds:  []byte(`[]`),
		CrossRateLimitBps:    2000,
		Status:               "ACTIVE",
		StartAt:              now.Add(-1 * time.Hour),
		EndAt:                now.Add(24 * time.Hour),
		ApprovedAt:           pgtype.Timestamptz{Time: now.Add(-30 * time.Minute), Valid: true},
	})
	require.NoError(t, err)

	topPrize, err := store.CreateCampaignPrize(ctx, db.CreateCampaignPrizeParams{
		CampaignID:        storeCamp.ID,
		PrizeLevel:        1,
		PrizeName:         "一等奖88元",
		RewardType:        "RED_PACKET",
		AmountCents:       8800,
		ProbabilityBps:    1000, // [0, 1000)
		TotalStock:        10,
		RemainStock:       10,
		DowngradeStrategy: pgtype.Text{String: engine.DowngradeNextLevel, Valid: true},
		IsFallbackLowest:  false,
	})
	require.NoError(t, err)

	lowPrize, err := store.CreateCampaignPrize(ctx, db.CreateCampaignPrizeParams{
		CampaignID:       storeCamp.ID,
		PrizeLevel:       2,
		PrizeName:        "兜底1元",
		RewardType:       "RED_PACKET",
		AmountCents:      100,
		ProbabilityBps:   9000, // [1000, 10000)
		TotalStock:       100,
		RemainStock:      100,
		IsFallbackLowest: true,
	})
	require.NoError(t, err)

	return engineFixture{
		brandCode:  brandCode,
		storeCode:  fx.Store.EntityCode,
		code:       snap.Code,
		storeCamp:  storeCamp,
		regionCamp: regionCamp,
		topPrize:   topPrize,
		lowPrize:   lowPrize,
	}
}

func TestScanWithEngine_PriorityAndNormalWin(t *testing.T) {
	store := newTestStore(t)
	svc := NewScanService(store)
	fx := seedEngineScenario(t, store)

	roll := int32(100) // 落入一等奖 [0, 1000)
	res, err := svc.ScanWithEngine(context.Background(), ScanEngineParams{
		Code:           fx.code,
		ConsumerOpenID: fmt.Sprintf("wx_normal_%s", fx.code),
		ScanProvince:   "320000",
		ScanCity:       "320100",
		ScanDistrict:   "320102",
		RollBps:        &roll,
	})
	require.NoError(t, err)

	// 1. 优先级精准选中 STORE 活动
	require.Equal(t, fx.storeCamp.ID, res.SelectedCampaign.ID)
	require.Equal(t, engine.PriorityDimScope, res.PriorityTrace.DecidedBy)

	// 2. 不窜货、不降级，命中 88 元一等奖
	require.True(t, res.Won)
	require.False(t, res.IsCrossRegion)
	require.False(t, res.IsDowngraded)
	require.Equal(t, engine.GeoStepAdminMatch, res.GeoResult.Step)
	require.NotNil(t, res.ConsumerDraw)
	require.Equal(t, int64(8800), res.ConsumerDraw.RewardAmountCents)
	require.NotNil(t, res.ConsumerWallet)
	require.Equal(t, int64(8800), res.ConsumerWallet.Available)

	// 3. 校验落库的 decision_trace 包含完整三段链路
	var trace DecisionTracePayload
	require.NoError(t, json.Unmarshal(res.ConsumerDraw.DecisionTrace, &trace))
	require.Equal(t, fx.storeCamp.ID, trace.Priority.WinnerID)
	require.Equal(t, fx.topPrize.ID, trace.Lottery.FinalPrizeID)
}

func TestScanWithEngine_CrossRegionSilentDowngrade(t *testing.T) {
	store := newTestStore(t)
	svc := NewScanService(store)
	fx := seedEngineScenario(t, store)

	roll := int32(0) // 正常本应中 88 元，但跨省窜货触发静默降级
	res, err := svc.ScanWithEngine(context.Background(), ScanEngineParams{
		Code:           fx.code,
		ConsumerOpenID: fmt.Sprintf("wx_cross_%s", fx.code),
		ScanProvince:   "440000", // 广东省（货权归属 320000 江苏省）
		ScanCity:       "440300",
		ScanDistrict:   "440305",
		RollBps:        &roll,
	})
	require.NoError(t, err)

	// 1. 判定跨省窜货并静默降级到 1 元兜底奖
	require.True(t, res.Won)
	require.True(t, res.IsCrossRegion)
	require.True(t, res.IsDowngraded)
	require.Equal(t, engine.GeoStepCrossProvince, res.GeoResult.Step)
	require.NotNil(t, res.ConsumerDraw)
	require.Equal(t, fx.lowPrize.ID, res.ConsumerDraw.PrizeID.Int64)
	require.Equal(t, int64(100), res.ConsumerDraw.RewardAmountCents)
	require.Equal(t, int64(100), res.ConsumerWallet.Available)

	// 2. 自动写入 CROSS_REGION_RATE 风控告警
	events, err := store.ListRiskEventsByTarget(context.Background(), pgtype.Text{String: fx.storeCode, Valid: true})
	require.NoError(t, err)
	require.NotEmpty(t, events)
	require.Equal(t, RiskTypeCrossRegionRate, events[0].RiskType)
	require.Equal(t, RiskSeverityWarn, events[0].Severity)
}

func TestScanWithEngine_RiskRosterSilentDowngrade(t *testing.T) {
	store := newTestStore(t)
	svc := NewScanService(store)
	fx := seedEngineScenario(t, store)

	openID := fmt.Sprintf("wx_blacklist_%s", fx.code)
	_, err := store.UpsertRiskRoster(context.Background(), db.UpsertRiskRosterParams{
		TargetType: TargetTypeConsumer,
		TargetID:   openID,
		ReasonCode: "HIGH_FREQ_SCAN",
	})
	require.NoError(t, err)

	roll := int32(0) // 同区正常位置但命中黑名单 -> 静默降级到 1 元
	res, err := svc.ScanWithEngine(context.Background(), ScanEngineParams{
		Code:           fx.code,
		ConsumerOpenID: openID,
		ScanProvince:   "320000",
		ScanCity:       "320100",
		ScanDistrict:   "320102",
		RollBps:        &roll,
	})
	require.NoError(t, err)

	require.True(t, res.Won)
	require.False(t, res.IsCrossRegion)
	require.True(t, res.IsDowngraded)
	require.Equal(t, fx.lowPrize.ID, res.ConsumerDraw.PrizeID.Int64)
	require.Equal(t, int64(100), res.ConsumerWallet.Available)

	events, err := store.ListRiskEventsByTarget(context.Background(), pgtype.Text{String: openID, Valid: true})
	require.NoError(t, err)
	require.NotEmpty(t, events)
	require.Equal(t, RiskTypeUserScan, events[0].RiskType)
	require.Equal(t, RiskSeverityHigh, events[0].Severity)
}
