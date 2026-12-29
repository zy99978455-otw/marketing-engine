-- name: CreateDrawRecord :one
INSERT INTO draw_records (
    code, campaign_id, prize_id, target_type, winner_id,
    reward_type, reward_amount_cents, coupon_code,
    is_cross_region, is_downgraded, decision_trace, status
) VALUES (
             $1, $2, $3, $4, $5,
             $6, $7, $8,
             $9, $10, $11, $12
         )
    RETURNING *;

-- name: EnsureWallet :exec
INSERT INTO wallets (owner_type, owner_id, wallet_type)
VALUES ($1, $2, $3)
    ON CONFLICT (owner_type, owner_id, wallet_type) DO NOTHING;

-- name: GetWalletForUpdate :one
SELECT * FROM wallets
WHERE owner_type = $1
  AND owner_id = $2
  AND wallet_type = $3
    LIMIT 1
FOR NO KEY UPDATE;

-- name: CreditWalletAvailable :one
UPDATE wallets
SET total_earned = total_earned + sqlc.arg(amount),
    available = available + sqlc.arg(amount),
    version = version + 1,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
    RETURNING *;

-- name: CreditWalletFrozen :one
UPDATE wallets
SET total_earned = total_earned + sqlc.arg(amount),
    frozen = frozen + sqlc.arg(amount),
    version = version + 1,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
    RETURNING *;

-- name: CreateWalletLedger :one
INSERT INTO wallet_ledgers (
    wallet_id, idempotency_key, biz_type, biz_ref_id,
    delta_amount, balance_before, balance_after, unfreeze_at, status
) VALUES (
             $1, $2, $3, $4,
             $5, $6, $7, $8, $9
         )
    RETURNING *;