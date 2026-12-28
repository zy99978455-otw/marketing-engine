-- name: CreateBoxQuota :one
INSERT INTO box_reverse_quotas (
    box_code, total_bottles, remain_quota, is_unboxed
) VALUES (
             $1, $2, $3, $4
         )
    RETURNING *;

-- name: GetBoxQuotaForUpdate :one
SELECT * FROM box_reverse_quotas
WHERE box_code = $1
    LIMIT 1
FOR NO KEY UPDATE;

-- name: DeductBoxQuota :one
UPDATE box_reverse_quotas
SET remain_quota = remain_quota - sqlc.arg(deduct_amount),
    updated_at = NOW()
WHERE box_code = sqlc.arg(box_code)
  AND remain_quota >= sqlc.arg(deduct_amount)
    RETURNING *;

-- name: CreateCodeSnapshot :one
INSERT INTO code_snapshots (
    code, bottle_code, carton_code, box_code, pallet_code,
    brand_code, sku_code, sales_order_no, sales_order_time,
    dealer_code, distributor_code, store_code, store_inbound_time,
    special_report_province
) VALUES (
             $1, $2, $3, $4, $5,
             $6, $7, $8, $9,
             $10, $11, $12, $13,
             $14
         )
    RETURNING *;

-- name: GetCodeSnapshotForUpdate :one
SELECT * FROM code_snapshots
WHERE code = $1
    LIMIT 1
FOR NO KEY UPDATE;

-- name: MarkCodeOpened :one
UPDATE code_snapshots
SET is_opened = true,
    opened_at = NOW(),
    opened_by_openid = $2,
    updated_at = NOW()
WHERE code = $1 AND is_opened = false
    RETURNING *;