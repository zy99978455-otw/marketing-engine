package engine

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCryptoRollBps(t *testing.T) {
	for i := 0; i < 200; i++ {
		roll, err := CryptoRollBps()
		require.NoError(t, err)
		require.GreaterOrEqual(t, roll, int32(0))
		require.Less(t, roll, int32(TotalProbabilityBps))
	}
}

func TestDrawPrize(t *testing.T) {
	basePool := func() []PrizeCandidate {
		return []PrizeCandidate{
			{
				ID:                101,
				Name:              "一等奖_88元",
				PrizeLevel:        1,
				RewardType:        "RED_PACKET",
				AmountCents:       8800,
				ProbabilityBps:    1000, // [0, 1000)
				RemainStock:       10,
				UserDailyLimit:    1,
				DowngradeStrategy: DowngradeNextLevel,
			},
			{
				ID:                102,
				Name:              "二等奖_8.8元",
				PrizeLevel:        2,
				RewardType:        "RED_PACKET",
				AmountCents:       880,
				ProbabilityBps:    3000, // [1000, 4000)
				RemainStock:       50,
				DowngradeStrategy: DowngradeNextLevel,
			},
			{
				ID:             103,
				Name:           "三等奖_1元兜底",
				PrizeLevel:     3,
				RewardType:     "RED_PACKET",
				AmountCents:    100,
				ProbabilityBps: 5000, // [4000, 9000)
				RemainStock:    1000,
			},
		}
	}

	testCases := []struct {
		name           string
		input          LotteryInput
		wantErr        error
		wantWon        bool
		wantPrizeID    int64
		wantDowngraded bool
	}{
		{
			name: "正常落点_命中一等奖",
			input: LotteryInput{
				Prizes:  basePool(),
				RollBps: 999,
			},
			wantWon:        true,
			wantPrizeID:    101,
			wantDowngraded: false,
		},
		{
			name: "正常落点_命中二等奖边界",
			input: LotteryInput{
				Prizes:  basePool(),
				RollBps: 1000,
			},
			wantWon:        true,
			wantPrizeID:    102,
			wantDowngraded: false,
		},
		{
			name: "未中奖区间_总概率9000落点9500返回未中奖",
			input: LotteryInput{
				Prizes:  basePool(),
				RollBps: 9500,
			},
			wantWon:        false,
			wantDowngraded: false,
		},
		{
			name: "库存耗尽_NEXT_LEVEL顺延降级至二等奖",
			input: func() LotteryInput {
				pool := basePool()
				pool[0].RemainStock = 0
				return LotteryInput{Prizes: pool, RollBps: 100}
			}(),
			wantWon:        true,
			wantPrizeID:    102,
			wantDowngraded: true,
		},
		{
			name: "连续无库存_NEXT_LEVEL穿透二等奖落至三等奖",
			input: func() LotteryInput {
				pool := basePool()
				pool[0].RemainStock = 0
				pool[1].RemainStock = 0
				return LotteryInput{Prizes: pool, RollBps: 100}
			}(),
			wantWon:        true,
			wantPrizeID:    103,
			wantDowngraded: true,
		},
		{
			name: "触及用户日限_LOWEST_LEVEL跳过二等奖直落最低档三等奖",
			input: func() LotteryInput {
				pool := basePool()
				pool[0].DowngradeStrategy = DowngradeLowestLevel
				return LotteryInput{
					Prizes:  pool,
					RollBps: 50,
					Usage: map[int64]PrizeUsage{
						101: {UserDailyCount: 1}, // 已达 UserDailyLimit=1
					},
				}
			}(),
			wantWon:        true,
			wantPrizeID:    103,
			wantDowngraded: true,
		},
		{
			name: "风控静默降级_即使落点为0也直落三等奖兜底",
			input: LotteryInput{
				Prizes:               basePool(),
				RollBps:              0,
				ForceSilentDowngrade: true,
				DowngradeReason:      "RISK_ROSTER:HIGH_FREQ_SCAN",
			},
			wantWon:        true,
			wantPrizeID:    103,
			wantDowngraded: true,
		},
		{
			name: "风控静默降级_三等奖无库存时自动上浮取最低可用二等奖",
			input: func() LotteryInput {
				pool := basePool()
				pool[2].RemainStock = 0
				return LotteryInput{
					Prizes:               pool,
					RollBps:              0,
					ForceSilentDowngrade: true,
					DowngradeReason:      "CROSS_REGION",
				}
			}(),
			wantWon:        true,
			wantPrizeID:    102,
			wantDowngraded: true,
		},
		{
			name: "无降级策略且命中奖无库存_返回无可用奖品错误",
			input: func() LotteryInput {
				pool := basePool()
				pool[0].RemainStock = 0
				pool[0].DowngradeStrategy = ""
				return LotteryInput{Prizes: pool, RollBps: 100}
			}(),
			wantErr: ErrNoAvailablePrize,
		},
		{
			name: "全部下级奖品耗尽_返回无可用奖品错误",
			input: func() LotteryInput {
				pool := basePool()
				pool[0].RemainStock = 0
				pool[1].RemainStock = 0
				pool[2].RemainStock = 0
				return LotteryInput{Prizes: pool, RollBps: 100}
			}(),
			wantErr: ErrNoAvailablePrize,
		},
		{
			name: "非法万分比落点_返回参数错误",
			input: LotteryInput{
				Prizes:  basePool(),
				RollBps: 10000,
			},
			wantErr: ErrInvalidRollBps,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := DrawPrize(tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantWon, res.Won)
			require.Equal(t, tc.wantDowngraded, res.IsDowngraded)

			if tc.wantWon {
				require.NotNil(t, res.Prize)
				require.Equal(t, tc.wantPrizeID, res.Prize.ID)
				require.Equal(t, tc.wantPrizeID, res.Trace.FinalPrizeID)
			} else {
				require.Nil(t, res.Prize)
			}

			raw, marshalErr := json.Marshal(res.Trace)
			require.NoError(t, marshalErr)
			require.True(t, json.Valid(raw))
		})
	}
}
