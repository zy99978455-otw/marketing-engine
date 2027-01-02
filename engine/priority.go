package engine

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrNoEligibleCampaign = errors.New("no eligible campaign matched")

// 与 campaigns / priority_configs 的 CHECK 约束严格对齐
const (
	CampaignStatusActive = "ACTIVE"

	BudgetOwnerRegion = "REGION"
	BudgetOwnerHQ     = "HQ"

	PriorityDimScope        = "SCOPE"
	PriorityDimTime         = "TIME"
	PriorityDimConsumerForm = "CONSUMER_FORM"

	TimeStrategyEndSoonest  = "END_SOONEST"
	TimeStrategyStartLatest = "START_LATEST"
)

var (
	DefaultDimensionOrder = []string{
		PriorityDimScope,
		PriorityDimConsumerForm,
		PriorityDimTime,
	}
	DefaultScopeOrder = []string{
		"CODE",
		"ORDER",
		"STORE",
		"DISTRIBUTOR",
		"DEALER",
		"REGION",
		"ORG",
	}
	DefaultConsumerFormOrder = []string{
		"RED_PACKET_COUPON",
		"ADD_CASH_EXCHANGE",
		"WHEEL",
		"CARD_COLLECT",
	}
)

// CampaignCandidate 对应 campaigns 表中参与规则裁决的核心字段
type CampaignCandidate struct {
	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	CampaignType      string    `json:"campaign_type"`
	PlayForm          string    `json:"play_form,omitempty"`
	BudgetOwner       string    `json:"budget_owner"`
	ScopeType         string    `json:"scope_type"`
	ScopeGranularity  int32     `json:"scope_granularity"`
	CrossRateLimitBps int32     `json:"cross_rate_limit_bps"`
	Status            string    `json:"status"`
	StartAt           time.Time `json:"start_at"`
	EndAt             time.Time `json:"end_at"`
}

// PriorityRules 对应 priority_configs 表的动态优先级配置
type PriorityRules struct {
	ConfigVersion     int32    `json:"config_version"`
	DimensionOrder    []string `json:"dimension_order"`     // 例：["SCOPE", "CONSUMER_FORM", "TIME"]
	ScopeOrder        []string `json:"scope_order"`         // 越靠前优先级越高
	ConsumerFormOrder []string `json:"consumer_form_order"` // 越靠前优先级越高
	TimeStrategy      string   `json:"time_strategy"`       // END_SOONEST / START_LATEST
}

type PriorityInput struct {
	Now                time.Time
	CampaignType       string // 非空时只筛选该类型的活动
	EntityCrossRateBps int32  // 当前扫码归属主体的历史窜货率（万分比）
	Candidates         []CampaignCandidate
	Rules              PriorityRules
}

type FilteredCampaign struct {
	CampaignID int64  `json:"campaign_id"`
	Reason     string `json:"reason"`
}

type PriorityTrace struct {
	ConfigVersion   int32              `json:"config_version"`
	DimensionOrder  []string           `json:"dimension_order"`
	TimeStrategy    string             `json:"time_strategy"`
	TotalCandidates int                `json:"total_candidates"`
	EligibleCount   int                `json:"eligible_count"`
	RankedIDs       []int64            `json:"ranked_ids"`
	FilteredOut     []FilteredCampaign `json:"filtered_out,omitempty"`
	WinnerID        int64              `json:"winner_id,omitempty"`
	DecidedBy       string             `json:"decided_by,omitempty"`
}

type PriorityResult struct {
	Winner CampaignCandidate   `json:"winner"`
	Ranked []CampaignCandidate `json:"ranked"`
	Trace  PriorityTrace       `json:"trace"`
}

// ArbitrateCampaigns 执行资格过滤与四层动态优先级裁决
func ArbitrateCampaigns(in PriorityInput) (PriorityResult, error) {
	rules := normalizeRules(in.Rules)
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}

	trace := PriorityTrace{
		ConfigVersion:   rules.ConfigVersion,
		DimensionOrder:  rules.DimensionOrder,
		TimeStrategy:    rules.TimeStrategy,
		TotalCandidates: len(in.Candidates),
	}

	// Step 1: 资格过滤
	eligible := make([]CampaignCandidate, 0, len(in.Candidates))
	for _, c := range in.Candidates {
		if reason := checkEligibility(c, now, in.CampaignType, in.EntityCrossRateBps); reason != "" {
			trace.FilteredOut = append(trace.FilteredOut, FilteredCampaign{
				CampaignID: c.ID,
				Reason:     reason,
			})
			continue
		}
		eligible = append(eligible, c)
	}
	trace.EligibleCount = len(eligible)

	if len(eligible) == 0 {
		return PriorityResult{Trace: trace}, ErrNoEligibleCampaign
	}

	// Step 2: 构造索引映射，按四层动态优先级排序（不修改调用方原切片）
	scopeRank := buildRankMap(rules.ScopeOrder)
	formRank := buildRankMap(rules.ConsumerFormOrder)

	sort.SliceStable(eligible, func(i, j int) bool {
		cmp, _ := compareCampaigns(eligible[i], eligible[j], rules, scopeRank, formRank)
		return cmp < 0
	})

	rankedIDs := make([]int64, len(eligible))
	for i, c := range eligible {
		rankedIDs[i] = c.ID
	}
	trace.RankedIDs = rankedIDs
	trace.WinnerID = eligible[0].ID

	if len(eligible) == 1 {
		trace.DecidedBy = "ONLY_ELIGIBLE"
	} else {
		_, decidedBy := compareCampaigns(eligible[0], eligible[1], rules, scopeRank, formRank)
		trace.DecidedBy = decidedBy
	}

	return PriorityResult{
		Winner: eligible[0],
		Ranked: eligible,
		Trace:  trace,
	}, nil
}

func checkEligibility(c CampaignCandidate, now time.Time, wantType string, entityCrossRateBps int32) string {
	if strings.ToUpper(strings.TrimSpace(c.Status)) != CampaignStatusActive {
		return fmt.Sprintf("status=%s is not ACTIVE", c.Status)
	}
	if wantType != "" && c.CampaignType != wantType {
		return fmt.Sprintf("campaign_type=%s does not match %s", c.CampaignType, wantType)
	}
	if now.Before(c.StartAt) {
		return "campaign has not started yet"
	}
	if now.After(c.EndAt) {
		return "campaign has expired"
	}
	if c.CrossRateLimitBps > 0 && entityCrossRateBps > c.CrossRateLimitBps {
		return fmt.Sprintf("entity cross_rate=%dbps exceeds limit=%dbps", entityCrossRateBps, c.CrossRateLimitBps)
	}
	return ""
}

// compareCampaigns 返回值 < 0 表示 a 优先级高于 b，并返回决出胜负的维度名称
func compareCampaigns(a, b CampaignCandidate, rules PriorityRules, scopeRank, formRank map[string]int) (int, string) {
	for _, dim := range rules.DimensionOrder {
		switch dim {
		case PriorityDimScope:
			if cmp := compareScope(a, b, scopeRank); cmp != 0 {
				return cmp, PriorityDimScope
			}
		case PriorityDimConsumerForm:
			if cmp := compareRank(a.PlayForm, b.PlayForm, formRank); cmp != 0 {
				return cmp, PriorityDimConsumerForm
			}
		case PriorityDimTime:
			if cmp := compareTime(a, b, rules.TimeStrategy); cmp != 0 {
				return cmp, PriorityDimTime
			}
		}
	}

	// 第 4 层兜底：区域专项预算优先于总部托底预算
	if cmp := compareBudgetOwner(a.BudgetOwner, b.BudgetOwner); cmp != 0 {
		return cmp, "BUDGET_OWNER"
	}

	// 最终确定性兜底：ID 升序
	if a.ID < b.ID {
		return -1, "ID_ASC"
	}
	if a.ID > b.ID {
		return 1, "ID_ASC"
	}
	return 0, "TIE"
}

func compareScope(a, b CampaignCandidate, scopeRank map[string]int) int {
	if cmp := compareRank(a.ScopeType, b.ScopeType, scopeRank); cmp != 0 {
		return cmp
	}
	// 同 scope_type 时，颗粒度数值越小越精准
	if a.ScopeGranularity != b.ScopeGranularity {
		if a.ScopeGranularity < b.ScopeGranularity {
			return -1
		}
		return 1
	}
	return 0
}

func compareRank(aKey, bKey string, rankMap map[string]int) int {
	const unranked = 1 << 30
	ra, okA := rankMap[strings.ToUpper(strings.TrimSpace(aKey))]
	if !okA {
		ra = unranked
	}
	rb, okB := rankMap[strings.ToUpper(strings.TrimSpace(bKey))]
	if !okB {
		rb = unranked
	}
	if ra < rb {
		return -1
	}
	if ra > rb {
		return 1
	}
	return 0
}

func compareTime(a, b CampaignCandidate, strategy string) int {
	switch strategy {
	case TimeStrategyStartLatest:
		if a.StartAt.After(b.StartAt) {
			return -1
		}
		if a.StartAt.Before(b.StartAt) {
			return 1
		}
	default: // TimeStrategyEndSoonest
		if a.EndAt.Before(b.EndAt) {
			return -1
		}
		if a.EndAt.After(b.EndAt) {
			return 1
		}
	}
	return 0
}

func compareBudgetOwner(a, b string) int {
	rank := func(owner string) int {
		switch strings.ToUpper(strings.TrimSpace(owner)) {
		case BudgetOwnerRegion:
			return 0
		case BudgetOwnerHQ:
			return 1
		default:
			return 2
		}
	}
	ra, rb := rank(a), rank(b)
	if ra < rb {
		return -1
	}
	if ra > rb {
		return 1
	}
	return 0
}

func normalizeRules(r PriorityRules) PriorityRules {
	out := r
	if out.ConfigVersion <= 0 {
		out.ConfigVersion = 1
	}
	if len(out.DimensionOrder) == 0 {
		out.DimensionOrder = append([]string(nil), DefaultDimensionOrder...)
	}
	if len(out.ScopeOrder) == 0 {
		out.ScopeOrder = append([]string(nil), DefaultScopeOrder...)
	}
	if len(out.ConsumerFormOrder) == 0 {
		out.ConsumerFormOrder = append([]string(nil), DefaultConsumerFormOrder...)
	}
	if out.TimeStrategy == "" {
		out.TimeStrategy = TimeStrategyEndSoonest
	}
	return out
}

func buildRankMap(order []string) map[string]int {
	m := make(map[string]int, len(order))
	for idx, key := range order {
		m[strings.ToUpper(strings.TrimSpace(key))] = idx
	}
	return m
}
