package engine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestArbitrateCampaigns(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)

	makeCamp := func(id int64, scope, form, owner string, startOffset, endOffset time.Duration) CampaignCandidate {
		return CampaignCandidate{
			ID:               id,
			Name:             "camp",
			CampaignType:     "CONSUMER_BASE",
			PlayForm:         form,
			BudgetOwner:      owner,
			ScopeType:        scope,
			ScopeGranularity: 1,
			Status:           CampaignStatusActive,
			StartAt:          now.Add(startOffset),
			EndAt:            now.Add(endOffset),
		}
	}

	testCases := []struct {
		name          string
		input         PriorityInput
		wantErr       error
		wantWinnerID  int64
		wantDecidedBy string
		wantFiltered  int
	}{
		{
			name: "前置过滤_状态过期未开始与窜货率超标全部淘汰",
			input: PriorityInput{
				Now:                now,
				CampaignType:       "CONSUMER_BASE",
				EntityCrossRateBps: 800, // 门店历史窜货率 8%
				Candidates: []CampaignCandidate{
					{ID: 1, CampaignType: "CONSUMER_BASE", Status: "PAUSED", StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour)},
					{ID: 2, CampaignType: "CONSUMER_BASE", Status: "ACTIVE", StartAt: now.Add(time.Hour), EndAt: now.Add(2 * time.Hour)},
					{ID: 3, CampaignType: "CONSUMER_BASE", Status: "ACTIVE", StartAt: now.Add(-2 * time.Hour), EndAt: now.Add(-time.Hour)},
					{ID: 4, CampaignType: "CHANNEL_REVERSE", Status: "ACTIVE", StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour)},
					{ID: 5, CampaignType: "CONSUMER_BASE", Status: "ACTIVE", CrossRateLimitBps: 500, StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour)},
				},
			},
			wantErr:      ErrNoEligibleCampaign,
			wantFiltered: 5,
		},
		{
			name: "维度1_SCOPE精准范围优先(STORE击败REGION和ORG)",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Candidates: []CampaignCandidate{
					makeCamp(10, "ORG", "RED_PACKET_COUPON", BudgetOwnerHQ, -24*time.Hour, 24*time.Hour),
					makeCamp(11, "REGION", "RED_PACKET_COUPON", BudgetOwnerRegion, -24*time.Hour, 24*time.Hour),
					makeCamp(12, "STORE", "WHEEL", BudgetOwnerHQ, -24*time.Hour, 48*time.Hour),
				},
			},
			wantWinnerID:  12,
			wantDecidedBy: PriorityDimScope,
		},
		{
			name: "维度2_同SCOPE按CONSUMER_FORM玩法优先(RED_PACKET_COUPON击败WHEEL)",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Candidates: []CampaignCandidate{
					makeCamp(20, "STORE", "WHEEL", BudgetOwnerRegion, -24*time.Hour, 12*time.Hour),
					makeCamp(21, "STORE", "RED_PACKET_COUPON", BudgetOwnerHQ, -24*time.Hour, 72*time.Hour),
				},
			},
			wantWinnerID:  21,
			wantDecidedBy: PriorityDimConsumerForm,
		},
		{
			name: "维度3_同SCOPE与玩法按TIME默认先结束优先(END_SOONEST)",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Candidates: []CampaignCandidate{
					makeCamp(30, "STORE", "WHEEL", BudgetOwnerHQ, -48*time.Hour, 72*time.Hour),
					makeCamp(31, "STORE", "WHEEL", BudgetOwnerHQ, -12*time.Hour, 6*time.Hour),
				},
			},
			wantWinnerID:  31,
			wantDecidedBy: PriorityDimTime,
		},
		{
			name: "维度3_切换为最新上线优先(START_LATEST)结果反转",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Rules: PriorityRules{
					ConfigVersion: 2,
					TimeStrategy:  TimeStrategyStartLatest,
				},
				Candidates: []CampaignCandidate{
					makeCamp(30, "STORE", "WHEEL", BudgetOwnerHQ, -48*time.Hour, 6*time.Hour),
					makeCamp(31, "STORE", "WHEEL", BudgetOwnerHQ, -2*time.Hour, 72*time.Hour),
				},
			},
			wantWinnerID:  31,
			wantDecidedBy: PriorityDimTime,
		},
		{
			name: "动态重排维度_玩法优先于范围时反超胜出",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Rules: PriorityRules{
					ConfigVersion:     3,
					DimensionOrder:    []string{PriorityDimConsumerForm, PriorityDimScope, PriorityDimTime},
					ConsumerFormOrder: []string{"CARD_COLLECT", "WHEEL", "RED_PACKET_COUPON"},
				},
				Candidates: []CampaignCandidate{
					makeCamp(40, "STORE", "WHEEL", BudgetOwnerRegion, -24*time.Hour, 24*time.Hour),
					makeCamp(41, "REGION", "CARD_COLLECT", BudgetOwnerHQ, -24*time.Hour, 24*time.Hour),
				},
			},
			wantWinnerID:  41,
			wantDecidedBy: PriorityDimConsumerForm,
		},
		{
			name: "第4层兜底_三维度完全相同按区域预算优先于总部预算",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Candidates: []CampaignCandidate{
					makeCamp(50, "REGION", "WHEEL", BudgetOwnerHQ, -24*time.Hour, 24*time.Hour),
					makeCamp(51, "REGION", "WHEEL", BudgetOwnerRegion, -24*time.Hour, 24*time.Hour),
				},
			},
			wantWinnerID:  51,
			wantDecidedBy: "BUDGET_OWNER",
		},
		{
			name: "最终确定性兜底_所有条件一致按ID升序",
			input: PriorityInput{
				Now:          now,
				CampaignType: "CONSUMER_BASE",
				Candidates: []CampaignCandidate{
					makeCamp(99, "STORE", "WHEEL", BudgetOwnerRegion, -24*time.Hour, 24*time.Hour),
					makeCamp(88, "STORE", "WHEEL", BudgetOwnerRegion, -24*time.Hour, 24*time.Hour),
				},
			},
			wantWinnerID:  88,
			wantDecidedBy: "ID_ASC",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := ArbitrateCampaigns(tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Len(t, res.Trace.FilteredOut, tc.wantFiltered)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantWinnerID, res.Winner.ID)
			require.Equal(t, tc.wantWinnerID, res.Trace.WinnerID)
			require.Equal(t, tc.wantDecidedBy, res.Trace.DecidedBy)

			// 校验 decision_trace 可正常序列化为 PostgreSQL jsonb
			raw, marshalErr := json.Marshal(res.Trace)
			require.NoError(t, marshalErr)
			require.True(t, json.Valid(raw))
		})
	}
}
