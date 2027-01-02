package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	db "marketing-engine/db/sqlc"
	"marketing-engine/engine"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// 与 risk_events 的 CHECK 约束严格对齐
const (
	RiskTypeUserScan        = "USER_SCAN"
	RiskTypeCrossRegionRate = "CROSS_REGION_RATE"

	RiskSeverityWarn = "WARN"
	RiskSeverityHigh = "HIGH"
)

type ScanEngineParams struct {
	Code           string
	ConsumerOpenID string

	// 扫码端位置信息（来自前端上报的行政区划编码与 GPS）
	ScanProvince string
	ScanCity     string
	ScanDistrict string
	ScanLat      float64
	ScanLng      float64
	HasScanGPS   bool

	// 可选：指定扫码时间（零值取 time.Now()）与固定万分比落点（nil 时使用 crypto/rand）
	Now     time.Time
	RollBps *int32
}

type DecisionTracePayload struct {
	Geo      engine.GeoResult     `json:"geo"`
	Priority engine.PriorityTrace `json:"priority"`
	Lottery  engine.LotteryTrace  `json:"lottery"`
}

type ScanEngineResult struct {
	Won              bool
	IsCrossRegion    bool
	IsDowngraded     bool
	SelectedCampaign db.Campaign
	ConsumerDraw     *db.DrawRecord
	ConsumerWallet   *db.Wallet
	GeoResult        engine.GeoResult
	PriorityTrace    engine.PriorityTrace
	LotteryTrace     engine.LotteryTrace
	DecisionTrace    []byte
}

// ScanWithEngine 串联防窜货判定、风控名单、四层优先级裁决、万分比抽奖与原子账本入账
func (s *ScanService) ScanWithEngine(ctx context.Context, arg ScanEngineParams) (ScanEngineResult, error) {
	var result ScanEngineResult

	now := arg.Now
	if now.IsZero() {
		now = time.Now()
	}

	err := s.store.ExecTx(ctx, func(q db.Querier) error {
		// 1. 锁盖内码，防止并发重开
		snap, err := q.GetCodeSnapshotForUpdate(ctx, arg.Code)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrCodeNotFound
			}
			return fmt.Errorf("lock code snapshot: %w", err)
		}
		if snap.IsOpened {
			return ErrCodeAlreadyOpened
		}

		// 2. 加载货权归属门店信息，供防窜货判定和窜货率校验使用
		var (
			storeEntity        db.Entity
			hasStoreEntity     bool
			entityCrossRateBps int32
		)
		if snap.StoreCode.Valid && snap.StoreCode.String != "" {
			e, err := q.GetEntityByCode(ctx, snap.StoreCode.String)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("get store entity: %w", err)
			}
			if err == nil {
				storeEntity = e
				hasStoreEntity = true
				entityCrossRateBps = e.CrossRegionRateBps
			}
		}

		// 3. 五步防窜货判定
		geoIn := engine.GeoInput{
			ScanProvince:          arg.ScanProvince,
			ScanCity:              arg.ScanCity,
			ScanDistrict:          arg.ScanDistrict,
			ScanLat:               arg.ScanLat,
			ScanLng:               arg.ScanLng,
			HasScanGPS:            arg.HasScanGPS,
			SpecialReportProvince: snap.SpecialReportProvince.String,
		}
		if hasStoreEntity {
			geoIn.TargetProvince = storeEntity.ProvinceCode
			geoIn.TargetCity = storeEntity.CityCode
			geoIn.TargetDistrict = storeEntity.DistrictCode
			geoIn.MarketLevel = storeEntity.MarketLevel.String
			if storeEntity.Lat.Valid && storeEntity.Lng.Valid {
				geoIn.TargetLat = storeEntity.Lat.Float64
				geoIn.TargetLng = storeEntity.Lng.Float64
				geoIn.HasTargetGPS = true
			}
		}
		geoRes := engine.EvaluateGeo(geoIn)
		result.GeoResult = geoRes
		result.IsCrossRegion = geoRes.IsCrossRegion

		// 4. 校验消费者是否命中风控名单（命中或窜货均触发静默降级，不直接报错惊动黑产）
		var (
			hitRiskRoster        bool
			forceSilentDowngrade bool
			downgradeReason      string
		)
		roster, err := q.GetActiveRiskRoster(ctx, db.GetActiveRiskRosterParams{
			TargetType: TargetTypeConsumer,
			TargetID:   arg.ConsumerOpenID,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check consumer risk roster: %w", err)
		}
		if err == nil {
			hitRiskRoster = true
			forceSilentDowngrade = true
			downgradeReason = "RISK_ROSTER:" + roster.ReasonCode
		} else if geoRes.IsCrossRegion {
			forceSilentDowngrade = true
			downgradeReason = "CROSS_REGION:" + geoRes.Step
		}

		// 5. 加载动态优先级配置与同品牌生效活动，执行四层优先级裁决
		rules, err := loadPriorityRules(ctx, q)
		if err != nil {
			return fmt.Errorf("load priority configs: %w", err)
		}

		activeCamps, err := q.ListActiveCampaignsByBrand(ctx, db.ListActiveCampaignsByBrandParams{
			BrandCode:  snap.BrandCode,
			ApprovedAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("list active campaigns: %w", err)
		}

		campByID := make(map[int64]db.Campaign, len(activeCamps))
		candidates := make([]engine.CampaignCandidate, 0, len(activeCamps))
		for _, c := range activeCamps {
			if !matchesRuleElements(c.RuleElements, snap.SkuCode) {
				continue
			}
			campByID[c.ID] = c
			candidates = append(candidates, engine.CampaignCandidate{
				ID:                c.ID,
				Name:              c.Name,
				CampaignType:      c.CampaignType,
				PlayForm:          c.PlayForm.String,
				BudgetOwner:       c.BudgetOwner,
				ScopeType:         c.ScopeType,
				ScopeGranularity:  c.ScopeGranularity,
				CrossRateLimitBps: c.CrossRateLimitBps,
				Status:            c.Status,
				StartAt:           c.StartAt,
				EndAt:             c.EndAt,
			})
		}

		prioRes, err := engine.ArbitrateCampaigns(engine.PriorityInput{
			Now:                now,
			CampaignType:       "CONSUMER_BASE",
			EntityCrossRateBps: entityCrossRateBps,
			Candidates:         candidates,
			Rules:              rules,
		})
		if err != nil {
			return err
		}
		winnerCamp := campByID[prioRes.Winner.ID]
		result.SelectedCampaign = winnerCamp
		result.PriorityTrace = prioRes.Trace

		// 6. 拉取胜出活动奖品池，执行万分比抽奖与降级
		dbPrizes, err := q.ListPrizesByCampaign(ctx, winnerCamp.ID)
		if err != nil {
			return fmt.Errorf("list prizes by campaign: %w", err)
		}

		prizeCandidates := make([]engine.PrizeCandidate, 0, len(dbPrizes))
		for _, p := range dbPrizes {
			prizeCandidates = append(prizeCandidates, engine.PrizeCandidate{
				ID:                p.ID,
				Name:              p.PrizeName,
				PrizeLevel:        p.PrizeLevel,
				RewardType:        p.RewardType,
				AmountCents:       p.AmountCents,
				FreezeDays:        p.FreezeDays,
				ProbabilityBps:    p.ProbabilityBps,
				RemainStock:       p.RemainStock,
				UserDailyLimit:    p.UserDailyLimit,
				UserTotalLimit:    p.UserTotalLimit,
				PrizeDailyLimit:   p.PrizeDailyLimit,
				DowngradeStrategy: p.DowngradeStrategy.String,
			})
		}

		var rollBps int32
		if arg.RollBps != nil {
			rollBps = *arg.RollBps
		} else {
			rollBps, err = engine.CryptoRollBps()
			if err != nil {
				return err
			}
		}

		lotteryRes, err := engine.DrawPrize(engine.LotteryInput{
			Prizes:               prizeCandidates,
			RollBps:              rollBps,
			ForceSilentDowngrade: forceSilentDowngrade,
			DowngradeReason:      downgradeReason,
		})
		if err != nil {
			return err
		}
		result.Won = lotteryRes.Won
		result.IsDowngraded = lotteryRes.IsDowngraded
		result.LotteryTrace = lotteryRes.Trace

		// 7. 拼装全链路 decision_trace JSON
		traceBytes, err := json.Marshal(DecisionTracePayload{
			Geo:      geoRes,
			Priority: prioRes.Trace,
			Lottery:  lotteryRes.Trace,
		})
		if err != nil {
			return fmt.Errorf("marshal decision trace: %w", err)
		}
		result.DecisionTrace = traceBytes

		// 8. 原子标记已开瓶
		_, err = q.MarkCodeOpened(ctx, db.MarkCodeOpenedParams{
			Code:           arg.Code,
			OpenedByOpenid: pgtype.Text{String: arg.ConsumerOpenID, Valid: true},
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrCodeAlreadyOpened
			}
			return fmt.Errorf("mark code opened: %w", err)
		}

		// 9. 中奖时原子扣库存、写发奖记录并守恒入账
		if lotteryRes.Won && lotteryRes.Prize != nil {
			prize, err := q.DeductPrizeStock(ctx, lotteryRes.Prize.ID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrPrizeOutOfStock
				}
				return fmt.Errorf("deduct prize stock: %w", err)
			}

			draw, err := q.CreateDrawRecord(ctx, db.CreateDrawRecordParams{
				Code:              arg.Code,
				CampaignID:        winnerCamp.ID,
				PrizeID:           pgtype.Int8{Int64: prize.ID, Valid: true},
				TargetType:        TargetTypeConsumer,
				WinnerID:          arg.ConsumerOpenID,
				RewardType:        prize.RewardType,
				RewardAmountCents: prize.AmountCents,
				CouponCode:        pgtype.Text{Valid: false},
				IsCrossRegion:     geoRes.IsCrossRegion,
				IsDowngraded:      lotteryRes.IsDowngraded,
				DecisionTrace:     traceBytes,
				Status:            DrawStatusIssued,
			})
			if err != nil {
				return fmt.Errorf("create consumer draw record: %w", err)
			}
			result.ConsumerDraw = &draw

			if prize.AmountCents > 0 {
				wallet, err := creditWalletTx(ctx, q, creditWalletInput{
					OwnerType:      TargetTypeConsumer,
					OwnerID:        arg.ConsumerOpenID,
					WalletType:     WalletTypeCashRedPacket,
					AmountCents:    prize.AmountCents,
					FreezeDays:     prize.FreezeDays,
					IdempotencyKey: fmt.Sprintf("DRAW:%d:CONSUMER", draw.ID),
					BizType:        LedgerBizRewardIn,
					BizRefID:       strconv.FormatInt(draw.ID, 10),
				})
				if err != nil {
					return fmt.Errorf("credit consumer wallet: %w", err)
				}
				result.ConsumerWallet = &wallet
			}
		}

		// 10. 窜货与风控命中记录落库至 risk_events
		if geoRes.IsCrossRegion {
			_, err = q.CreateRiskEvent(ctx, db.CreateRiskEventParams{
				RiskType:   RiskTypeCrossRegionRate,
				Severity:   RiskSeverityWarn,
				TargetID:   snap.StoreCode,
				CampaignID: pgtype.Int8{Int64: winnerCamp.ID, Valid: true},
				Detail:     traceBytes,
			})
			if err != nil {
				return fmt.Errorf("create cross-region risk event: %w", err)
			}
		}

		if hitRiskRoster {
			_, err = q.CreateRiskEvent(ctx, db.CreateRiskEventParams{
				RiskType:   RiskTypeUserScan,
				Severity:   RiskSeverityHigh,
				TargetID:   pgtype.Text{String: arg.ConsumerOpenID, Valid: true},
				CampaignID: pgtype.Int8{Int64: winnerCamp.ID, Valid: true},
				Detail:     traceBytes,
			})
			if err != nil {
				return fmt.Errorf("create roster risk event: %w", err)
			}
		}

		return nil
	})

	return result, err
}

func loadPriorityRules(ctx context.Context, q db.Querier) (engine.PriorityRules, error) {
	rows, err := q.ListPriorityConfigs(ctx)
	if err != nil {
		return engine.PriorityRules{}, err
	}

	var rules engine.PriorityRules
	for _, row := range rows {
		if row.Version > rules.ConfigVersion {
			rules.ConfigVersion = row.Version
		}
		var keys []string
		if err := json.Unmarshal(row.OrderedKeys, &keys); err != nil {
			continue
		}
		switch row.Dimension {
		case engine.PriorityDimScope:
			rules.ScopeOrder = keys
		case engine.PriorityDimConsumerForm:
			rules.ConsumerFormOrder = keys
		case engine.PriorityDimTime:
			if len(keys) > 0 {
				rules.TimeStrategy = keys[0]
			}
		}
	}
	return rules, nil
}

func matchesRuleElements(raw []byte, skuCode string) bool {
	if len(raw) == 0 {
		return true
	}
	var elem struct {
		SkuCodes []string `json:"sku_codes"`
	}
	if err := json.Unmarshal(raw, &elem); err != nil || len(elem.SkuCodes) == 0 {
		return true
	}
	for _, s := range elem.SkuCodes {
		if s == skuCode {
			return true
		}
	}
	return false
}
