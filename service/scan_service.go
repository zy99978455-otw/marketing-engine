package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	db "marketing-engine/db/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrCodeNotFound      = errors.New("code snapshot not found")
	ErrCodeAlreadyOpened = errors.New("code has already been opened")
	ErrPrizeOutOfStock   = errors.New("prize is out of stock")
)

// 与 000001_init_schema.up.sql 中的 CHECK 约束严格对齐
const (
	TargetTypeConsumer = "CONSUMER"
	TargetTypeStore    = "STORE"

	RewardTypeChannelFee = "CHANNEL_FEE"

	WalletTypeCashRedPacket = "CASH_RED_PACKET"
	WalletTypeChannelFee    = "CHANNEL_FEE"

	DrawStatusIssued = "ISSUED"

	LedgerBizRewardIn   = "REWARD_IN"
	LedgerStatusSuccess = "SUCCESS"
	LedgerStatusPending = "PENDING"
)

type ScanService struct {
	store db.Store
}

func NewScanService(store db.Store) *ScanService {
	return &ScanService{store: store}
}

type ScanOpenParams struct {
	Code                     string
	ConsumerOpenID           string
	CampaignID               int64
	PrizeID                  int64
	ReverseMultiplier        int32 // 扫一反多倍率（0 表示不触发门店箱返利）
	StoreRebatePerShareCents int64 // 每份箱返利金额（分）
}

type ScanOpenResult struct {
	ConsumerDraw       db.DrawRecord
	ConsumerWallet     db.Wallet
	StoreRebateGranted bool
	StoreRebateCents   int64
	StoreWallet        *db.Wallet
}

// ScanOpen 在单个 PostgreSQL 事务内完成防重开瓶、扣库存、扫一反多箱额度扣减与账本入账
func (s *ScanService) ScanOpen(ctx context.Context, arg ScanOpenParams) (ScanOpenResult, error) {
	var result ScanOpenResult

	err := s.store.ExecTx(ctx, func(q db.Querier) error {
		// 1. 锁盖内码（FOR NO KEY UPDATE），防止高并发重开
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

		// 2. 原子标记已开瓶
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

		// 3. 原子扣减奖品库存（WHERE remain_stock >= 1 防超卖）
		prize, err := q.DeductPrizeStock(ctx, arg.PrizeID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrPrizeOutOfStock
			}
			return fmt.Errorf("deduct prize stock: %w", err)
		}

		// 4. 写入消费者中奖记录
		consumerDraw, err := q.CreateDrawRecord(ctx, db.CreateDrawRecordParams{
			Code:              arg.Code,
			CampaignID:        arg.CampaignID,
			PrizeID:           pgtype.Int8{Int64: prize.ID, Valid: true},
			TargetType:        TargetTypeConsumer,
			WinnerID:          arg.ConsumerOpenID,
			RewardType:        prize.RewardType,
			RewardAmountCents: prize.AmountCents,
			CouponCode:        pgtype.Text{Valid: false},
			IsCrossRegion:     false,
			IsDowngraded:      false,
			DecisionTrace:     []byte(`{"stage":"phase3_tx_core"}`),
			Status:            DrawStatusIssued,
		})
		if err != nil {
			return fmt.Errorf("create consumer draw record: %w", err)
		}
		result.ConsumerDraw = consumerDraw

		// 5. 消费者钱包守恒入账 + 幂等流水
		if prize.AmountCents > 0 {
			wallet, err := creditWalletTx(ctx, q, creditWalletInput{
				OwnerType:      TargetTypeConsumer,
				OwnerID:        arg.ConsumerOpenID,
				WalletType:     WalletTypeCashRedPacket,
				AmountCents:    prize.AmountCents,
				FreezeDays:     prize.FreezeDays,
				IdempotencyKey: fmt.Sprintf("DRAW:%d:CONSUMER", consumerDraw.ID),
				BizType:        LedgerBizRewardIn,
				BizRefID:       strconv.FormatInt(consumerDraw.ID, 10),
			})
			if err != nil {
				return fmt.Errorf("credit consumer wallet: %w", err)
			}
			result.ConsumerWallet = wallet
		}

		// 6. 扫一反多箱级行锁与门店返利（箱额度不足时只跳过门店返利，不影响消费者开瓶）
		if arg.ReverseMultiplier > 0 && arg.StoreRebatePerShareCents > 0 && snap.StoreCode.Valid && snap.StoreCode.String != "" {
			boxQuota, err := q.GetBoxQuotaForUpdate(ctx, snap.BoxCode)
			if err != nil {
				return fmt.Errorf("lock box quota: %w", err)
			}

			if boxQuota.RemainQuota >= arg.ReverseMultiplier {
				_, err = q.DeductBoxQuota(ctx, db.DeductBoxQuotaParams{
					BoxCode:      snap.BoxCode,
					DeductAmount: arg.ReverseMultiplier,
				})
				if err != nil {
					return fmt.Errorf("deduct box quota: %w", err)
				}

				rebateCents := int64(arg.ReverseMultiplier) * arg.StoreRebatePerShareCents

				storeDraw, err := q.CreateDrawRecord(ctx, db.CreateDrawRecordParams{
					Code:              arg.Code,
					CampaignID:        arg.CampaignID,
					PrizeID:           pgtype.Int8{Int64: prize.ID, Valid: true},
					TargetType:        TargetTypeStore,
					WinnerID:          snap.StoreCode.String,
					RewardType:        RewardTypeChannelFee,
					RewardAmountCents: rebateCents,
					CouponCode:        pgtype.Text{Valid: false},
					IsCrossRegion:     false,
					IsDowngraded:      false,
					DecisionTrace:     []byte(fmt.Sprintf(`{"box_code":"%s","multiplier":%d}`, snap.BoxCode, arg.ReverseMultiplier)),
					Status:            DrawStatusIssued,
				})
				if err != nil {
					return fmt.Errorf("create store draw record: %w", err)
				}

				storeWallet, err := creditWalletTx(ctx, q, creditWalletInput{
					OwnerType:      TargetTypeStore,
					OwnerID:        snap.StoreCode.String,
					WalletType:     WalletTypeChannelFee,
					AmountCents:    rebateCents,
					FreezeDays:     0,
					IdempotencyKey: fmt.Sprintf("DRAW:%d:STORE_REBATE", storeDraw.ID),
					BizType:        LedgerBizRewardIn,
					BizRefID:       strconv.FormatInt(storeDraw.ID, 10),
				})
				if err != nil {
					return fmt.Errorf("credit store wallet: %w", err)
				}

				result.StoreRebateGranted = true
				result.StoreRebateCents = rebateCents
				result.StoreWallet = &storeWallet
			}
		}

		return nil
	})

	return result, err
}

type creditWalletInput struct {
	OwnerType      string
	OwnerID        string
	WalletType     string
	AmountCents    int64
	FreezeDays     int32
	IdempotencyKey string
	BizType        string
	BizRefID       string
}

func creditWalletTx(ctx context.Context, q db.Querier, in creditWalletInput) (db.Wallet, error) {
	if err := q.EnsureWallet(ctx, db.EnsureWalletParams{
		OwnerType:  in.OwnerType,
		OwnerID:    in.OwnerID,
		WalletType: in.WalletType,
	}); err != nil {
		return db.Wallet{}, err
	}

	wallet, err := q.GetWalletForUpdate(ctx, db.GetWalletForUpdateParams{
		OwnerType:  in.OwnerType,
		OwnerID:    in.OwnerID,
		WalletType: in.WalletType,
	})
	if err != nil {
		return db.Wallet{}, err
	}

	var (
		updated       db.Wallet
		balanceBefore int64
		balanceAfter  int64
		unfreezeAt    pgtype.Timestamptz
		ledgerStatus  string
	)

	if in.FreezeDays > 0 {
		balanceBefore = wallet.Frozen
		updated, err = q.CreditWalletFrozen(ctx, db.CreditWalletFrozenParams{
			ID:     wallet.ID,
			Amount: in.AmountCents,
		})
		if err != nil {
			return db.Wallet{}, err
		}
		balanceAfter = updated.Frozen
		unfreezeAt = pgtype.Timestamptz{
			Time:  time.Now().Add(time.Duration(in.FreezeDays) * 24 * time.Hour),
			Valid: true,
		}
		ledgerStatus = LedgerStatusPending
	} else {
		balanceBefore = wallet.Available
		updated, err = q.CreditWalletAvailable(ctx, db.CreditWalletAvailableParams{
			ID:     wallet.ID,
			Amount: in.AmountCents,
		})
		if err != nil {
			return db.Wallet{}, err
		}
		balanceAfter = updated.Available
		ledgerStatus = LedgerStatusSuccess
	}

	_, err = q.CreateWalletLedger(ctx, db.CreateWalletLedgerParams{
		WalletID:       wallet.ID,
		IdempotencyKey: in.IdempotencyKey,
		BizType:        in.BizType,
		BizRefID:       in.BizRefID,
		DeltaAmount:    in.AmountCents,
		BalanceBefore:  balanceBefore,
		BalanceAfter:   balanceAfter,
		UnfreezeAt:     unfreezeAt,
		Status:         ledgerStatus,
	})
	if err != nil {
		return db.Wallet{}, err
	}

	return updated, nil
}
