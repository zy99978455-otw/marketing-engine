-- name: UpsertRiskRoster :one
INSERT INTO risk_roster (
    target_type, target_id, reason_code, is_active, hit_count
) VALUES (
             $1, $2, $3, true, 1
         )
    ON CONFLICT (target_type, target_id) DO UPDATE
                                                SET reason_code = EXCLUDED.reason_code,
                                                is_active = true,
                                                hit_count = risk_roster.hit_count + 1,
                                                updated_at = NOW()
                                                RETURNING *;

-- name: GetActiveRiskRoster :one
SELECT * FROM risk_roster
WHERE target_type = $1
  AND target_id = $2
  AND is_active = true
    LIMIT 1;

-- name: CreateRiskEvent :one
INSERT INTO risk_events (
    risk_type, severity, target_id, campaign_id, detail
) VALUES (
             $1, $2, $3, $4, $5
         )
    RETURNING *;

-- name: ListRiskEventsByTarget :many
SELECT * FROM risk_events
WHERE target_id = $1
ORDER BY id DESC;