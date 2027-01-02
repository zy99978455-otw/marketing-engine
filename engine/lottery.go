package engine

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

var (
	ErrInvalidRollBps   = errors.New("roll_bps must be in [0, 9999]")
	ErrNoAvailablePrize = errors.New("no available prize can be awarded")
)

// 与 campaign_prizes.downgrade_strategy 的 CHECK 约束严格对齐
const (
	DowngradeNextLevel   = "NEXT_LEVEL"
	DowngradeLowestLevel = "LOWEST_LEVEL"

	TotalProbabilityBps = 10000
)

// PrizeCandidate 对应 campaign_prizes 表参与抽奖与降级的核心字段
type PrizeCandidate struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	PrizeLevel        int32  `json:"prize_level"` // 数值越小等级越高（1 为最高奖）
	RewardType        string `json:"reward_type"`
	AmountCents       int64  `json:"amount_cents"`
	FreezeDays        int32  `json:"freeze_days"`
	ProbabilityBps    int32  `json:"probability_bps"`
	RemainStock       int32  `json:"remain_stock"`
	UserDailyLimit    int32  `json:"user_daily_limit"`
	UserTotalLimit    int32  `json:"user_total_limit"`
	PrizeDailyLimit   int32  `json:"prize_daily_limit"`
	DowngradeStrategy string `json:"downgrade_strategy,omitempty"`
}

// PrizeUsage 调用方传入的当前用户/奖项已领次数统计（0 表示无记录）
type PrizeUsage struct {
	UserDailyCount  int32
	UserTotalCount  int32
	PrizeDailyCount int32
}

type LotteryInput struct {
	Prizes               []PrizeCandidate
	RollBps              int32                // 万分比落点 [0, 9999]
	ForceSilentDowngrade bool                 // 风控/窜货触发静默降级，直落最低档可用奖
	DowngradeReason      string               // 例：RISK_ROSTER / CROSS_REGION
	Usage                map[int64]PrizeUsage // key = prize_id
}

type LotteryTrace struct {
	RollBps           int32    `json:"roll_bps"`
	InitialPrizeID    int64    `json:"initial_prize_id,omitempty"`
	InitialPrizeLevel int32    `json:"initial_prize_level,omitempty"`
	FinalPrizeID      int64    `json:"final_prize_id,omitempty"`
	FinalPrizeLevel   int32    `json:"final_prize_level,omitempty"`
	IsDowngraded      bool     `json:"is_downgraded"`
	DowngradePath     []string `json:"downgrade_path,omitempty"`
}

type LotteryResult struct {
	Won          bool            `json:"won"`
	Prize        *PrizeCandidate `json:"prize,omitempty"`
	IsDowngraded bool            `json:"is_downgraded"`
	Trace        LotteryTrace    `json:"trace"`
}

// CryptoRollBps 使用 crypto/rand 生成不可预测的 [0, 9999] 万分比落点
func CryptoRollBps() (int32, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(TotalProbabilityBps))
	if err != nil {
		return 0, fmt.Errorf("generate crypto roll: %w", err)
	}
	return int32(n.Int64()), nil
}

// DrawPrize 执行纯内存万分比抽奖、库存/限额降级与风控静默降级
func DrawPrize(in LotteryInput) (LotteryResult, error) {
	trace := LotteryTrace{
		RollBps: in.RollBps,
	}

	if len(in.Prizes) == 0 {
		trace.DowngradePath = append(trace.DowngradePath, "EMPTY_PRIZE_POOL")
		return LotteryResult{Trace: trace}, ErrNoAvailablePrize
	}

	// 复制并按 prize_level 升序、ID 升序排列（不修改调用方切片）
	sorted := make([]PrizeCandidate, len(in.Prizes))
	copy(sorted, in.Prizes)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].PrizeLevel != sorted[j].PrizeLevel {
			return sorted[i].PrizeLevel < sorted[j].PrizeLevel
		}
		return sorted[i].ID < sorted[j].ID
	})

	// 路径 A：风控/窜货触发静默降级 -> 无视概率落点，直接寻找最低档可用兜底奖
	if in.ForceSilentDowngrade {
		reason := strings.TrimSpace(in.DowngradeReason)
		if reason == "" {
			reason = "RISK_SILENT_DOWNGRADE"
		}
		trace.DowngradePath = append(trace.DowngradePath, fmt.Sprintf("SILENT_DOWNGRADE:%s", reason))

		for i := len(sorted) - 1; i >= 0; i-- {
			p := sorted[i]
			if ok, blockReason := isPrizeEligible(p, in.Usage); ok {
				chosen := p
				trace.FinalPrizeID = chosen.ID
				trace.FinalPrizeLevel = chosen.PrizeLevel
				trace.IsDowngraded = true
				trace.DowngradePath = append(trace.DowngradePath, fmt.Sprintf("SELECTED_FALLBACK:prize#%d(level=%d)", chosen.ID, chosen.PrizeLevel))
				return LotteryResult{
					Won:          true,
					Prize:        &chosen,
					IsDowngraded: true,
					Trace:        trace,
				}, nil
			} else {
				trace.DowngradePath = append(trace.DowngradePath, fmt.Sprintf("SKIP:prize#%d(%s)", p.ID, blockReason))
			}
		}
		return LotteryResult{Trace: trace}, ErrNoAvailablePrize
	}

	// 路径 B：正常万分比区间落点抽奖
	if in.RollBps < 0 || in.RollBps >= TotalProbabilityBps {
		return LotteryResult{Trace: trace}, ErrInvalidRollBps
	}

	hitIdx := -1
	var cumulative int32
	for i, p := range sorted {
		if p.ProbabilityBps <= 0 {
			continue
		}
		cumulative += p.ProbabilityBps
		if in.RollBps < cumulative {
			hitIdx = i
			break
		}
	}

	// 总概率不足 10000 且落点落在未中奖区间
	if hitIdx == -1 {
		trace.DowngradePath = append(trace.DowngradePath, fmt.Sprintf("MISS:roll=%d>=total_prob=%d", in.RollBps, cumulative))
		return LotteryResult{
			Won:   false,
			Trace: trace,
		}, nil
	}

	hit := sorted[hitIdx]
	trace.InitialPrizeID = hit.ID
	trace.InitialPrizeLevel = hit.PrizeLevel

	// 命中奖品本身可用，直接发放
	if ok, blockReason := isPrizeEligible(hit, in.Usage); ok {
		chosen := hit
		trace.FinalPrizeID = chosen.ID
		trace.FinalPrizeLevel = chosen.PrizeLevel
		return LotteryResult{
			Won:          true,
			Prize:        &chosen,
			IsDowngraded: false,
			Trace:        trace,
		}, nil
	} else {
		trace.DowngradePath = append(trace.DowngradePath, fmt.Sprintf("HIT_BLOCKED:prize#%d(%s)", hit.ID, blockReason))
	}

	// 命中奖品库存不足或触及限额，按 downgrade_strategy 降级
	strategy := strings.ToUpper(strings.TrimSpace(hit.DowngradeStrategy))
	fallback, ok := findDowngradePrize(sorted, hitIdx, strategy, in.Usage, &trace.DowngradePath)
	if !ok {
		return LotteryResult{Trace: trace}, ErrNoAvailablePrize
	}

	trace.FinalPrizeID = fallback.ID
	trace.FinalPrizeLevel = fallback.PrizeLevel
	trace.IsDowngraded = true
	return LotteryResult{
		Won:          true,
		Prize:        &fallback,
		IsDowngraded: true,
		Trace:        trace,
	}, nil
}

// findDowngradePrize 根据降级策略在更低档位中寻找第一个可用奖品
func findDowngradePrize(sorted []PrizeCandidate, hitIdx int, strategy string, usage map[int64]PrizeUsage, path *[]string) (PrizeCandidate, bool) {
	switch strategy {
	case DowngradeNextLevel:
		*path = append(*path, "APPLY_STRATEGY:NEXT_LEVEL")
		for i := hitIdx + 1; i < len(sorted); i++ {
			p := sorted[i]
			if ok, reason := isPrizeEligible(p, usage); ok {
				*path = append(*path, fmt.Sprintf("DOWNGRADED_TO:prize#%d(level=%d)", p.ID, p.PrizeLevel))
				return p, true
			} else {
				*path = append(*path, fmt.Sprintf("SKIP:prize#%d(%s)", p.ID, reason))
			}
		}
	case DowngradeLowestLevel:
		*path = append(*path, "APPLY_STRATEGY:LOWEST_LEVEL")
		for i := len(sorted) - 1; i > hitIdx; i-- {
			p := sorted[i]
			if ok, reason := isPrizeEligible(p, usage); ok {
				*path = append(*path, fmt.Sprintf("DOWNGRADED_TO:prize#%d(level=%d)", p.ID, p.PrizeLevel))
				return p, true
			} else {
				*path = append(*path, fmt.Sprintf("SKIP:prize#%d(%s)", p.ID, reason))
			}
		}
	default:
		*path = append(*path, "NO_DOWNGRADE_STRATEGY")
	}

	return PrizeCandidate{}, false
}

func isPrizeEligible(p PrizeCandidate, usage map[int64]PrizeUsage) (bool, string) {
	if p.RemainStock <= 0 {
		return false, "OUT_OF_STOCK"
	}
	u := usage[p.ID]
	if p.UserDailyLimit > 0 && u.UserDailyCount >= p.UserDailyLimit {
		return false, "USER_DAILY_LIMIT"
	}
	if p.UserTotalLimit > 0 && u.UserTotalCount >= p.UserTotalLimit {
		return false, "USER_TOTAL_LIMIT"
	}
	if p.PrizeDailyLimit > 0 && u.PrizeDailyCount >= p.PrizeDailyLimit {
		return false, "PRIZE_DAILY_LIMIT"
	}
	return true, ""
}
