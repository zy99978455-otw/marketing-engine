CREATE TABLE "entities" (
                            "id" bigserial PRIMARY KEY,
                            "entity_code" varchar(64) UNIQUE NOT NULL,
                            "entity_type" varchar(20) NOT NULL,
                            "name" varchar(128) NOT NULL,
                            "parent_entity_id" bigint,
                            "is_sub_account" boolean NOT NULL DEFAULT false,
                            "org_code" varchar(64) NOT NULL,
                            "province_code" varchar(16) NOT NULL,
                            "city_code" varchar(16) NOT NULL,
                            "district_code" varchar(16) NOT NULL,
                            "lat" float8,
                            "lng" float8,
                            "market_level" varchar(16),
                            "cross_region_rate_bps" int NOT NULL DEFAULT 0,
                            "status" varchar(16) NOT NULL DEFAULT 'ACTIVE',
                            "created_at" timestamptz NOT NULL DEFAULT (now()),
                            "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "consumers" (
                             "openid" varchar(64) PRIMARY KEY,
                             "tags" jsonb NOT NULL DEFAULT ('[]'::jsonb),
                             "created_at" timestamptz NOT NULL DEFAULT (now()),
                             "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "box_reverse_quotas" (
                                      "box_code" varchar(64) PRIMARY KEY,
                                      "total_bottles" int NOT NULL,
                                      "remain_quota" int NOT NULL,
                                      "is_unboxed" boolean NOT NULL DEFAULT false,
                                      "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "code_snapshots" (
                                  "code" varchar(64) PRIMARY KEY,
                                  "bottle_code" varchar(64) UNIQUE NOT NULL,
                                  "carton_code" varchar(64),
                                  "box_code" varchar(64) NOT NULL,
                                  "pallet_code" varchar(64),
                                  "brand_code" varchar(32) NOT NULL,
                                  "sku_code" varchar(64) NOT NULL,
                                  "sales_order_no" varchar(64),
                                  "sales_order_time" timestamptz,
                                  "dealer_code" varchar(64),
                                  "distributor_code" varchar(64),
                                  "store_code" varchar(64),
                                  "store_inbound_time" timestamptz,
                                  "special_report_province" varchar(16),
                                  "is_opened" boolean NOT NULL DEFAULT false,
                                  "opened_at" timestamptz,
                                  "opened_by_openid" varchar(64),
                                  "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "priority_configs" (
                                    "id" bigserial PRIMARY KEY,
                                    "dimension" varchar(32) UNIQUE NOT NULL,
                                    "ordered_keys" jsonb NOT NULL,
                                    "version" int NOT NULL DEFAULT 1,
                                    "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "campaigns" (
                             "id" bigserial PRIMARY KEY,
                             "campaign_code" varchar(64) UNIQUE NOT NULL,
                             "name" varchar(128) NOT NULL,
                             "campaign_type" varchar(32) NOT NULL,
                             "play_form" varchar(32),
                             "budget_owner" varchar(16) NOT NULL,
                             "brand_code" varchar(32) NOT NULL,
                             "org_code" varchar(64) NOT NULL,
                             "scope_type" varchar(32) NOT NULL,
                             "scope_granularity" int NOT NULL DEFAULT 1,
                             "rule_elements" jsonb NOT NULL,
                             "reverse_multiplier" int NOT NULL DEFAULT 1,
                             "stackable_campaign_ids" jsonb NOT NULL DEFAULT ('[]'::jsonb),
                             "override_campaign_ids" jsonb NOT NULL DEFAULT ('[]'::jsonb),
                             "cross_rate_limit_bps" int NOT NULL DEFAULT 2000,
                             "status" varchar(20) NOT NULL DEFAULT 'DRAFT',
                             "start_at" timestamptz NOT NULL,
                             "end_at" timestamptz NOT NULL,
                             "approved_at" timestamptz,
                             "created_at" timestamptz NOT NULL DEFAULT (now()),
                             "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "campaign_prizes" (
                                   "id" bigserial PRIMARY KEY,
                                   "campaign_id" bigint NOT NULL,
                                   "prize_level" int NOT NULL,
                                   "prize_name" varchar(64) NOT NULL,
                                   "reward_type" varchar(24) NOT NULL,
                                   "amount_cents" bigint NOT NULL DEFAULT 0,
                                   "random_config" jsonb,
                                   "freeze_days" int NOT NULL DEFAULT 0,
                                   "probability_bps" int NOT NULL,
                                   "total_stock" int NOT NULL,
                                   "remain_stock" int NOT NULL,
                                   "user_daily_limit" int NOT NULL DEFAULT 0,
                                   "user_total_limit" int NOT NULL DEFAULT 0,
                                   "prize_daily_limit" int NOT NULL DEFAULT 0,
                                   "prereq_rule" jsonb,
                                   "downgrade_strategy" varchar(24),
                                   "is_fallback_lowest" boolean NOT NULL DEFAULT false,
                                   "created_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "draw_records" (
                                "id" bigserial PRIMARY KEY,
                                "code" varchar(64) NOT NULL,
                                "campaign_id" bigint NOT NULL,
                                "prize_id" bigint,
                                "target_type" varchar(20) NOT NULL,
                                "winner_id" varchar(64) NOT NULL,
                                "reward_type" varchar(24) NOT NULL,
                                "reward_amount_cents" bigint NOT NULL DEFAULT 0,
                                "coupon_code" varchar(64) UNIQUE,
                                "is_cross_region" boolean NOT NULL DEFAULT false,
                                "is_downgraded" boolean NOT NULL DEFAULT false,
                                "decision_trace" jsonb NOT NULL,
                                "status" varchar(20) NOT NULL DEFAULT 'ISSUED',
                                "created_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "wallets" (
                           "id" bigserial PRIMARY KEY,
                           "owner_type" varchar(20) NOT NULL,
                           "owner_id" varchar(64) NOT NULL,
                           "wallet_type" varchar(24) NOT NULL,
                           "total_earned" bigint NOT NULL DEFAULT 0,
                           "available" bigint NOT NULL DEFAULT 0,
                           "frozen" bigint NOT NULL DEFAULT 0,
                           "used" bigint NOT NULL DEFAULT 0,
                           "version" int NOT NULL DEFAULT 1,
                           "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "wallet_ledgers" (
                                  "id" bigserial PRIMARY KEY,
                                  "wallet_id" bigint NOT NULL,
                                  "idempotency_key" varchar(128) UNIQUE NOT NULL,
                                  "biz_type" varchar(32) NOT NULL,
                                  "biz_ref_id" varchar(64) NOT NULL,
                                  "delta_amount" bigint NOT NULL,
                                  "balance_before" bigint NOT NULL,
                                  "balance_after" bigint NOT NULL,
                                  "unfreeze_at" timestamptz,
                                  "status" varchar(20) NOT NULL DEFAULT 'SUCCESS',
                                  "created_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "redemption_tasks" (
                                    "id" bigserial PRIMARY KEY,
                                    "draw_record_id" bigint NOT NULL,
                                    "coupon_code" varchar(64) UNIQUE NOT NULL,
                                    "store_code" varchar(64) NOT NULL,
                                    "upstream_entity_code" varchar(64),
                                    "need_outbound" boolean NOT NULL DEFAULT false,
                                    "accounting_mode" varchar(16) NOT NULL DEFAULT 'AUTO',
                                    "status" varchar(24) NOT NULL DEFAULT 'UNUSED',
                                    "created_at" timestamptz NOT NULL DEFAULT (now()),
                                    "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "risk_roster" (
                               "id" bigserial PRIMARY KEY,
                               "target_type" varchar(20) NOT NULL,
                               "target_id" varchar(64) NOT NULL,
                               "reason_code" varchar(32) NOT NULL,
                               "is_active" boolean NOT NULL DEFAULT true,
                               "hit_count" int NOT NULL DEFAULT 1,
                               "created_at" timestamptz NOT NULL DEFAULT (now()),
                               "updated_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE TABLE "risk_events" (
                               "id" bigserial PRIMARY KEY,
                               "risk_type" varchar(32) NOT NULL,
                               "severity" varchar(16) NOT NULL,
                               "target_id" varchar(64),
                               "campaign_id" bigint,
                               "detail" jsonb NOT NULL,
                               "notified" boolean NOT NULL DEFAULT false,
                               "created_at" timestamptz NOT NULL DEFAULT (now())
);

CREATE INDEX ON "entities" ("parent_entity_id");

CREATE INDEX ON "entities" ("entity_type", "city_code");

CREATE INDEX ON "code_snapshots" ("box_code");

CREATE INDEX ON "code_snapshots" ("store_code");

CREATE INDEX ON "code_snapshots" ("dealer_code");

CREATE INDEX ON "campaigns" ("status", "campaign_type");

CREATE INDEX ON "campaigns" ("brand_code", "org_code");

CREATE UNIQUE INDEX ON "campaign_prizes" ("campaign_id", "prize_level");

CREATE UNIQUE INDEX "uq_draw_code_campaign_target" ON "draw_records" ("code", "campaign_id", "target_type");

CREATE INDEX ON "draw_records" ("winner_id", "created_at");

CREATE UNIQUE INDEX ON "wallets" ("owner_type", "owner_id", "wallet_type");

CREATE INDEX ON "wallet_ledgers" ("wallet_id", "created_at");

CREATE UNIQUE INDEX ON "risk_roster" ("target_type", "target_id");

CREATE INDEX ON "risk_events" ("risk_type", "created_at");

COMMENT ON COLUMN "entities"."entity_code" IS '业务编码，如 DLR_NJ_001 / STR_NJ_088';

COMMENT ON COLUMN "entities"."entity_type" IS 'DEALER / DISTRIBUTOR / STORE / PROMOTER';

COMMENT ON COLUMN "entities"."parent_entity_id" IS '副号指主号；促销员指门店；下游指上级';

COMMENT ON COLUMN "entities"."is_sub_account" IS '是否经销商副号（代扫归原主号）';

COMMENT ON COLUMN "entities"."org_code" IS '所属销售组织编码';

COMMENT ON COLUMN "entities"."lat" IS '门店纬度，算500m围栏和边界缓冲';

COMMENT ON COLUMN "entities"."lng" IS '门店经度';

COMMENT ON COLUMN "entities"."market_level" IS '终端市场等级：GOOD / NORMAL / POOR';

COMMENT ON COLUMN "entities"."cross_region_rate_bps" IS '近一年异地开瓶率（万分比，2000=20%）';

COMMENT ON COLUMN "consumers"."openid" IS '微信 OpenID';

COMMENT ON COLUMN "consumers"."tags" IS '人群标签，如 ["NEW_USER", "HIGH_FREQ"]';

COMMENT ON COLUMN "box_reverse_quotas"."box_code" IS '箱码，行锁粒度控制在单箱';

COMMENT ON COLUMN "box_reverse_quotas"."total_bottles" IS '整箱瓶数，如 6';

COMMENT ON COLUMN "box_reverse_quotas"."remain_quota" IS '扫一反多剩余可返利瓶数额度';

COMMENT ON COLUMN "box_reverse_quotas"."is_unboxed" IS '拆箱互斥标记';

COMMENT ON COLUMN "code_snapshots"."code" IS '盖内码（开瓶唯一标识）';

COMMENT ON COLUMN "code_snapshots"."bottle_code" IS '瓶码（盖外码）';

COMMENT ON COLUMN "code_snapshots"."carton_code" IS '盒码';

COMMENT ON COLUMN "code_snapshots"."box_code" IS '归属箱码';

COMMENT ON COLUMN "code_snapshots"."pallet_code" IS '归属垛码';

COMMENT ON COLUMN "code_snapshots"."sales_order_no" IS '关联渠道销售订单号';

COMMENT ON COLUMN "code_snapshots"."sales_order_time" IS '销售订单时间';

COMMENT ON COLUMN "code_snapshots"."dealer_code" IS '原主号经销商编码（已归并副号）';

COMMENT ON COLUMN "code_snapshots"."distributor_code" IS '分销商编码';

COMMENT ON COLUMN "code_snapshots"."store_code" IS '终端门店编码';

COMMENT ON COLUMN "code_snapshots"."store_inbound_time" IS '终端最新入库时间';

COMMENT ON COLUMN "code_snapshots"."special_report_province" IS '特殊码异地报备目标省（仅限省内报省外）';

COMMENT ON COLUMN "code_snapshots"."is_opened" IS '是否已开瓶（防重开瓶锁）';

COMMENT ON COLUMN "priority_configs"."dimension" IS 'SCOPE / TIME / CONSUMER_FORM';

COMMENT ON COLUMN "priority_configs"."ordered_keys" IS '拖拽排序后的优先级数组';

COMMENT ON COLUMN "campaigns"."campaign_type" IS 'CONSUMER_BASE / CONSUMER_SECONDARY / CHANNEL_REVERSE / CHANNEL_SHARE / PROMOTER';

COMMENT ON COLUMN "campaigns"."play_form" IS 'RED_PACKET_COUPON / ADD_CASH_EXCHANGE / WHEEL / CARD_COLLECT';

COMMENT ON COLUMN "campaigns"."budget_owner" IS 'HQ(总公司) / REGION(区域组织)';

COMMENT ON COLUMN "campaigns"."scope_type" IS 'CODE / ORDER / STORE / DISTRIBUTOR / DEALER / REGION / ORG';

COMMENT ON COLUMN "campaigns"."scope_granularity" IS '同要素粒度：值越小粒度越细（如区县1 < 地市2 < 省3）';

COMMENT ON COLUMN "campaigns"."rule_elements" IS 'SKU/区域/黑白名单/三大时间窗/地理围栏等过滤条件';

COMMENT ON COLUMN "campaigns"."reverse_multiplier" IS '反向活动扫一反多倍数';

COMMENT ON COLUMN "campaigns"."stackable_campaign_ids" IS '允许叠加的活动 ID 列表';

COMMENT ON COLUMN "campaigns"."override_campaign_ids" IS '强制覆盖的活动 ID 列表';

COMMENT ON COLUMN "campaigns"."cross_rate_limit_bps" IS '异地开瓶率熔断红线（万分比）';

COMMENT ON COLUMN "campaigns"."status" IS 'DRAFT / PENDING_AUDIT / ACTIVE / PAUSED / EXPIRED / CLOSED';

COMMENT ON COLUMN "campaigns"."approved_at" IS '审批通过时间，红线：仅对之后新开瓶生效';

COMMENT ON COLUMN "campaign_prizes"."prize_level" IS '奖等：1=一等奖，数字越大等级越低';

COMMENT ON COLUMN "campaign_prizes"."reward_type" IS 'RED_PACKET / CHANNEL_FEE / COUPON / POINTS / COMBO';

COMMENT ON COLUMN "campaign_prizes"."amount_cents" IS '固定金额（单位：分）或积分值';

COMMENT ON COLUMN "campaign_prizes"."random_config" IS '定额随机子区间配置';

COMMENT ON COLUMN "campaign_prizes"."freeze_days" IS '渠道费用冻结天数';

COMMENT ON COLUMN "campaign_prizes"."probability_bps" IS '万分比中奖率（0~10000）';

COMMENT ON COLUMN "campaign_prizes"."user_daily_limit" IS '0表示不限';

COMMENT ON COLUMN "campaign_prizes"."prereq_rule" IS '前置奖项要求（如基础活动必中一等奖）';

COMMENT ON COLUMN "campaign_prizes"."downgrade_strategy" IS 'NEXT_LEVEL / LOWEST_LEVEL';

COMMENT ON COLUMN "campaign_prizes"."is_fallback_lowest" IS '是否无前置条件的兜底末等奖';

COMMENT ON COLUMN "draw_records"."target_type" IS 'CONSUMER / STORE / DISTRIBUTOR / DEALER / PROMOTER';

COMMENT ON COLUMN "draw_records"."winner_id" IS 'openid 或 entity_code（多态关联）';

COMMENT ON COLUMN "draw_records"."coupon_code" IS '卡券全局唯一核销码';

COMMENT ON COLUMN "draw_records"."is_downgraded" IS '是否发生前置奖或风控降级';

COMMENT ON COLUMN "draw_records"."decision_trace" IS '活动过滤/裁决/降级/防窜货完整决策瀑布流';

COMMENT ON COLUMN "draw_records"."status" IS 'ISSUED / BLOCKED / FAILED';

COMMENT ON COLUMN "wallets"."owner_type" IS 'CONSUMER / DEALER / DISTRIBUTOR / STORE / PROMOTER';

COMMENT ON COLUMN "wallets"."owner_id" IS 'openid 或 entity_code（多态关联）';

COMMENT ON COLUMN "wallets"."wallet_type" IS 'CASH_RED_PACKET / CHANNEL_FEE / POINTS';

COMMENT ON COLUMN "wallets"."total_earned" IS '累计获得（分）';

COMMENT ON COLUMN "wallets"."available" IS '可用余额（分）';

COMMENT ON COLUMN "wallets"."frozen" IS '冻结及提现/签收处理中（分）';

COMMENT ON COLUMN "wallets"."used" IS '已提现或已使用（分）';

COMMENT ON COLUMN "wallets"."version" IS '乐观锁版本号';

COMMENT ON COLUMN "wallet_ledgers"."idempotency_key" IS '全局唯一幂等键，防重发与重试双扣';

COMMENT ON COLUMN "wallet_ledgers"."biz_type" IS 'REWARD_IN / WITHDRAW_FREEZE / WITHDRAW_SUCCESS / WITHDRAW_ROLLBACK / FEE_UNFREEZE';

COMMENT ON COLUMN "wallet_ledgers"."biz_ref_id" IS '关联 draw_record_id 或提现单号';

COMMENT ON COLUMN "wallet_ledgers"."delta_amount" IS '变动金额（正入负出，单位：分）';

COMMENT ON COLUMN "wallet_ledgers"."unfreeze_at" IS '渠道费用定时解冻时间';

COMMENT ON COLUMN "wallet_ledgers"."status" IS 'PENDING / SUCCESS / FAILED / ROLLED_BACK';

COMMENT ON COLUMN "redemption_tasks"."upstream_entity_code" IS '兑付上游（分销商或经销商）';

COMMENT ON COLUMN "redemption_tasks"."need_outbound" IS '补货是否需要扫码出库';

COMMENT ON COLUMN "redemption_tasks"."accounting_mode" IS 'AUTO(自动上账) / MANUAL(财务手动上账)';

COMMENT ON COLUMN "redemption_tasks"."status" IS 'UNUSED / REDEEMED / PENDING_SIGN / SIGNED / ACCOUNTED / CLOSED';

COMMENT ON COLUMN "risk_roster"."target_type" IS 'CONSUMER(静默降级末等奖) / STORE(停发反向奖励)';

COMMENT ON COLUMN "risk_roster"."reason_code" IS 'HIGH_FREQ_SCAN / NON_BRAND_CODE / CROSS_RATE_EXCEEDED';

COMMENT ON COLUMN "risk_roster"."is_active" IS '督察移出后置false，再次违规可二次激活';

COMMENT ON COLUMN "risk_events"."risk_type" IS 'USER_SCAN / WIN_ANOMALY / RED_PACKET / CROSS_REGION_RATE / CODE_REPEAT / CAMPAIGN_DEVIATION';

COMMENT ON COLUMN "risk_events"."severity" IS 'WARN / HIGH / CRITICAL';

COMMENT ON COLUMN "risk_events"."detail" IS '触发指标快照，如激增倍数、概率偏差值';

ALTER TABLE "entities" ADD FOREIGN KEY ("parent_entity_id") REFERENCES "entities" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "code_snapshots" ADD FOREIGN KEY ("box_code") REFERENCES "box_reverse_quotas" ("box_code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "code_snapshots" ADD FOREIGN KEY ("dealer_code") REFERENCES "entities" ("entity_code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "code_snapshots" ADD FOREIGN KEY ("distributor_code") REFERENCES "entities" ("entity_code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "code_snapshots" ADD FOREIGN KEY ("store_code") REFERENCES "entities" ("entity_code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "campaign_prizes" ADD FOREIGN KEY ("campaign_id") REFERENCES "campaigns" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "draw_records" ADD FOREIGN KEY ("code") REFERENCES "code_snapshots" ("code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "draw_records" ADD FOREIGN KEY ("campaign_id") REFERENCES "campaigns" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "draw_records" ADD FOREIGN KEY ("prize_id") REFERENCES "campaign_prizes" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "wallet_ledgers" ADD FOREIGN KEY ("wallet_id") REFERENCES "wallets" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "redemption_tasks" ADD FOREIGN KEY ("draw_record_id") REFERENCES "draw_records" ("id") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "redemption_tasks" ADD FOREIGN KEY ("store_code") REFERENCES "entities" ("entity_code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "redemption_tasks" ADD FOREIGN KEY ("upstream_entity_code") REFERENCES "entities" ("entity_code") DEFERRABLE INITIALLY IMMEDIATE;

ALTER TABLE "risk_events" ADD FOREIGN KEY ("campaign_id") REFERENCES "campaigns" ("id") DEFERRABLE INITIALLY IMMEDIATE;

-- ==========================================
-- 1. 参与主体与五码快照 CHECK 约束
-- ==========================================
ALTER TABLE "entities"
    ADD CONSTRAINT "chk_entities_type"
        CHECK ("entity_type" IN ('DEALER', 'DISTRIBUTOR', 'STORE', 'PROMOTER')),
  ADD CONSTRAINT "chk_entities_market_level"
    CHECK ("market_level" IS NULL OR "market_level" IN ('GOOD', 'NORMAL', 'POOR')),
  ADD CONSTRAINT "chk_entities_cross_rate"
    CHECK ("cross_region_rate_bps" BETWEEN 0 AND 10000),
  -- 只有经销商才能是副号，且副号必须绑定主号 ID
  ADD CONSTRAINT "chk_entities_sub_account"
    CHECK ("is_sub_account" = false OR ("entity_type" = 'DEALER' AND "parent_entity_id" IS NOT NULL)),
  -- 促销员必须绑定所属终端门店
  ADD CONSTRAINT "chk_entities_promoter_store"
    CHECK ("entity_type" <> 'PROMOTER' OR "parent_entity_id" IS NOT NULL);

ALTER TABLE "box_reverse_quotas"
    ADD CONSTRAINT "chk_box_quotas_bottles"
        CHECK ("total_bottles" > 0),
  -- 核心防资损：扫一反多剩余额度不得为负，也不得超过整箱瓶数
  ADD CONSTRAINT "chk_box_quotas_remain"
    CHECK ("remain_quota" >= 0 AND "remain_quota" <= "total_bottles");

-- ==========================================
-- 2. 营销规则与活动配置 CHECK 约束
-- ==========================================
ALTER TABLE "priority_configs"
    ADD CONSTRAINT "chk_priority_dimension"
        CHECK ("dimension" IN ('SCOPE', 'TIME', 'CONSUMER_FORM')),
  ADD CONSTRAINT "chk_priority_version"
    CHECK ("version" > 0);

ALTER TABLE "campaigns"
    ADD CONSTRAINT "chk_campaigns_type"
        CHECK ("campaign_type" IN ('CONSUMER_BASE', 'CONSUMER_SECONDARY', 'CHANNEL_REVERSE', 'CHANNEL_SHARE', 'PROMOTER')),
  ADD CONSTRAINT "chk_campaigns_play_form"
    CHECK ("play_form" IS NULL OR "play_form" IN ('RED_PACKET_COUPON', 'ADD_CASH_EXCHANGE', 'WHEEL', 'CARD_COLLECT')),
  ADD CONSTRAINT "chk_campaigns_budget_owner"
    CHECK ("budget_owner" IN ('HQ', 'REGION')),
  ADD CONSTRAINT "chk_campaigns_scope_type"
    CHECK ("scope_type" IN ('CODE', 'ORDER', 'STORE', 'DISTRIBUTOR', 'DEALER', 'REGION', 'ORG')),
  ADD CONSTRAINT "chk_campaigns_granularity"
    CHECK ("scope_granularity" > 0),
  ADD CONSTRAINT "chk_campaigns_multiplier"
    CHECK ("reverse_multiplier" >= 1),
  ADD CONSTRAINT "chk_campaigns_cross_limit"
    CHECK ("cross_rate_limit_bps" BETWEEN 0 AND 10000),
  ADD CONSTRAINT "chk_campaigns_status"
    CHECK ("status" IN ('DRAFT', 'PENDING_AUDIT', 'ACTIVE', 'PAUSED', 'EXPIRED', 'CLOSED')),
  ADD CONSTRAINT "chk_campaigns_time_range"
    CHECK ("end_at" > "start_at");

ALTER TABLE "campaign_prizes"
    ADD CONSTRAINT "chk_prizes_level"
        CHECK ("prize_level" > 0),
  ADD CONSTRAINT "chk_prizes_reward_type"
    CHECK ("reward_type" IN ('RED_PACKET', 'CHANNEL_FEE', 'COUPON', 'POINTS', 'COMBO')),
  ADD CONSTRAINT "chk_prizes_amount_freeze"
    CHECK ("amount_cents" >= 0 AND "freeze_days" >= 0),
  -- 核心规则：万分比概率 0~10000
  ADD CONSTRAINT "chk_prizes_probability"
    CHECK ("probability_bps" BETWEEN 0 AND 10000),
  -- 核心防资损：奖项库存防超卖
  ADD CONSTRAINT "chk_prizes_stock"
    CHECK ("total_stock" >= 0 AND "remain_stock" >= 0 AND "remain_stock" <= "total_stock"),
  ADD CONSTRAINT "chk_prizes_limits"
    CHECK ("user_daily_limit" >= 0 AND "user_total_limit" >= 0 AND "prize_daily_limit" >= 0),
  ADD CONSTRAINT "chk_prizes_downgrade"
    CHECK ("downgrade_strategy" IS NULL OR "downgrade_strategy" IN ('NEXT_LEVEL', 'LOWEST_LEVEL'));

-- ==========================================
-- 3. 核心发奖与资金账本 CHECK 约束
-- ==========================================
ALTER TABLE "draw_records"
    ADD CONSTRAINT "chk_draw_target_type"
        CHECK ("target_type" IN ('CONSUMER', 'STORE', 'DISTRIBUTOR', 'DEALER', 'PROMOTER')),
  ADD CONSTRAINT "chk_draw_reward_type"
    CHECK ("reward_type" IN ('RED_PACKET', 'CHANNEL_FEE', 'COUPON', 'POINTS', 'COMBO')),
  ADD CONSTRAINT "chk_draw_amount"
    CHECK ("reward_amount_cents" >= 0),
  ADD CONSTRAINT "chk_draw_status"
    CHECK ("status" IN ('ISSUED', 'BLOCKED', 'FAILED'));

ALTER TABLE "wallets"
    ADD CONSTRAINT "chk_wallets_owner_type"
        CHECK ("owner_type" IN ('CONSUMER', 'DEALER', 'DISTRIBUTOR', 'STORE', 'PROMOTER')),
  ADD CONSTRAINT "chk_wallets_type"
    CHECK ("wallet_type" IN ('CASH_RED_PACKET', 'CHANNEL_FEE', 'POINTS')),
  ADD CONSTRAINT "chk_wallets_version"
    CHECK ("version" > 0),
  -- 核心防资损：余额非负 + 账本绝对守恒
  ADD CONSTRAINT "chk_wallets_non_negative"
    CHECK ("total_earned" >= 0 AND "available" >= 0 AND "frozen" >= 0 AND "used" >= 0),
  ADD CONSTRAINT "chk_wallets_conservation"
    CHECK ("total_earned" = "available" + "frozen" + "used");

ALTER TABLE "wallet_ledgers"
    ADD CONSTRAINT "chk_ledgers_biz_type"
        CHECK ("biz_type" IN ('REWARD_IN', 'WITHDRAW_FREEZE', 'WITHDRAW_SUCCESS', 'WITHDRAW_ROLLBACK', 'FEE_UNFREEZE')),
  ADD CONSTRAINT "chk_ledgers_status"
    CHECK ("status" IN ('PENDING', 'SUCCESS', 'FAILED', 'ROLLED_BACK')),
  -- 核心防资损：单笔流水变动前后余额一致
  ADD CONSTRAINT "chk_ledgers_balance_math"
    CHECK ("balance_before" >= 0 AND "balance_after" >= 0 AND "balance_before" + "delta_amount" = "balance_after");

ALTER TABLE "redemption_tasks"
    ADD CONSTRAINT "chk_redemption_mode"
        CHECK ("accounting_mode" IN ('AUTO', 'MANUAL')),
  ADD CONSTRAINT "chk_redemption_status"
    CHECK ("status" IN ('UNUSED', 'REDEEMED', 'PENDING_SIGN', 'SIGNED', 'ACCOUNTED', 'CLOSED'));

-- ==========================================
-- 4. 风控管控与告警 CHECK 约束
-- ==========================================
ALTER TABLE "risk_roster"
    ADD CONSTRAINT "chk_roster_target_type"
        CHECK ("target_type" IN ('CONSUMER', 'STORE')),
  ADD CONSTRAINT "chk_roster_reason"
    CHECK ("reason_code" IN ('HIGH_FREQ_SCAN', 'NON_BRAND_CODE', 'CROSS_RATE_EXCEEDED')),
  ADD CONSTRAINT "chk_roster_hit_count"
    CHECK ("hit_count" >= 1);

ALTER TABLE "risk_events"
    ADD CONSTRAINT "chk_risk_events_type"
        CHECK ("risk_type" IN ('USER_SCAN', 'WIN_ANOMALY', 'RED_PACKET', 'CROSS_REGION_RATE', 'CODE_REPEAT', 'CAMPAIGN_DEVIATION')),
  ADD CONSTRAINT "chk_risk_events_severity"
    CHECK ("severity" IN ('WARN', 'HIGH', 'CRITICAL'));