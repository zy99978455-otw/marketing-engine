-- name: UpsertPriorityConfig :one
INSERT INTO priority_configs (dimension, ordered_keys, version)
VALUES ($1, $2, 1)
    ON CONFLICT (dimension) DO UPDATE
                                   SET ordered_keys = EXCLUDED.ordered_keys,
                                   version = priority_configs.version + 1,
                                   updated_at = NOW()
                                   RETURNING *;

-- name: ListPriorityConfigs :many
SELECT * FROM priority_configs
ORDER BY id ASC;

-- name: CreateCampaign :one
INSERT INTO campaigns (
    campaign_code, name, campaign_type, play_form, budget_owner,
    brand_code, org_code, scope_type, scope_granularity, rule_elements,
    reverse_multiplier, stackable_campaign_ids, override_campaign_ids,
    cross_rate_limit_bps, status, start_at, end_at, approved_at
) VALUES (
             $1, $2, $3, $4, $5,
             $6, $7, $8, $9, $10,
             $11, $12, $13,
             $14, $15, $16, $17, $18
         )
    RETURNING *;

-- name: ListActiveCampaignsByBrand :many
SELECT * FROM campaigns
WHERE brand_code = $1
  AND status = 'ACTIVE'
  AND approved_at IS NOT NULL
  AND approved_at <= $2
  AND start_at <= $2
  AND end_at >= $2
ORDER BY id ASC;

-- name: CreateCampaignPrize :one
INSERT INTO campaign_prizes (
    campaign_id, prize_level, prize_name, reward_type, amount_cents,
    random_config, freeze_days, probability_bps, total_stock, remain_stock,
    user_daily_limit, user_total_limit, prize_daily_limit,
    prereq_rule, downgrade_strategy, is_fallback_lowest
) VALUES (
             $1, $2, $3, $4, $5,
             $6, $7, $8, $9, $10,
             $11, $12, $13,
             $14, $15, $16
         )
    RETURNING *;

-- name: ListPrizesByCampaign :many
SELECT * FROM campaign_prizes
WHERE campaign_id = $1
ORDER BY prize_level ASC;

-- name: DeductPrizeStock :one
UPDATE campaign_prizes
SET remain_stock = remain_stock - 1
WHERE id = $1
  AND remain_stock >= 1
    RETURNING *;