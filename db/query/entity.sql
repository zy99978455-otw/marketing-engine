-- name: CreateEntity :one
INSERT INTO entities (
    entity_code, entity_type, name, parent_entity_id, is_sub_account,
    org_code, province_code, city_code, district_code,
    lat, lng, market_level, cross_region_rate_bps
) VALUES (
             $1, $2, $3, $4, $5,
             $6, $7, $8, $9,
             $10, $11, $12, $13
         )
    RETURNING *;

-- name: GetEntityByCode :one
SELECT * FROM entities
WHERE entity_code = $1
    LIMIT 1;