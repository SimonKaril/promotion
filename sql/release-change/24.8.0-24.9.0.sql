SET SQL_SAFE_UPDATES = 0;

DROP TABLE IF EXISTS promotion_condition_currency;
CREATE TABLE promotion_condition_currency
(
    `id`          bigint auto_increment,
    `condition_id` bigint not null comment '推广条件ID',
    `currency`     varchar(16) not null comment '币种',
    `total_amount_require` decimal(20,6) not null comment '累计充值要求',
    `total_flow_amount_require` decimal(20,6) not null comment '累计流水要求',
    `amount_require` decimal(20,6) not null comment '金额要求',
    `promotion_stable` decimal(20,6) not null comment '单笔固定奖励',
    `promotion_max_limit` decimal(20,6) not null comment '活动奖励上限',
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`),
    index `condition_id` (`condition_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '活动推广条件币种金额信息';

INSERT INTO promotion_condition_currency
    (condition_id, currency, total_amount_require, total_flow_amount_require, amount_require, promotion_stable, promotion_max_limit, create_time, update_time, delete_time)
SELECT
    pc.id, p.currency_code, pc.total_amount_require, pc.total_flow_amount_require, pc.amount_require, pc.promotion_stable, pc.promotion_max_limit, pc.create_time, pc.update_time, pc.delete_time
FROM promotion_condition pc
    LEFT JOIN promotion_refer pr ON pc.promotion_refer_id = pr.id
    LEFT JOIN promotion p ON pr.promotion_id = p.id
WHERE p.currency_code IS NOT NULL;

ALTER TABLE promotion_condition
    DROP COLUMN total_amount_require,
    DROP COLUMN total_flow_amount_require,
    DROP COLUMN amount_require,
    DROP COLUMN promotion_stable,
    DROP COLUMN promotion_max_limit;

DROP TABLE IF EXISTS invite_promotion_condition_currency;
CREATE TABLE invite_promotion_condition_currency
(
    `id`          bigint auto_increment,
    `invite_promotion_condition_id` bigint not null comment '邀请条件ID',
    `currency`     varchar(16) not null comment '币种',
    `deposit_amount_threshold` decimal(20,6) not null comment '累计充值要求',
    `bet_amount_threshold` decimal(20,6) not null comment '累计下注要求',
    `reward_amount_per_invitee` decimal(20,6) not null comment '奖励金额',
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`),
    index `invite_promotion_condition_id` (`invite_promotion_condition_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '邀请活动条件币种金额相关';

INSERT INTO invite_promotion_condition_currency
    (invite_promotion_condition_id, currency, deposit_amount_threshold, bet_amount_threshold, reward_amount_per_invitee, create_time, update_time, delete_time)
    SELECT
        pc.id, p.currency_code, pc.deposit_amount_threshold, pc.bet_amount_threshold, pc.reward_amount_per_invitee, pc.create_time, pc.update_time, pc.delete_time
    FROM invite_promotion_condition pc
             LEFT JOIN promotion_refer pr ON pc.promotion_refer_id = pr.id
             LEFT JOIN promotion p ON pr.promotion_id = p.id
    WHERE p.currency_code IS NOT NULL;

ALTER TABLE invite_promotion_condition
    DROP COLUMN deposit_amount_threshold,
    DROP COLUMN bet_amount_threshold,
    DROP COLUMN reward_amount_per_invitee;

DROP TABLE IF EXISTS invite_promotion_custom_currency;
CREATE TABLE invite_promotion_custom_currency
(
    `id`          bigint auto_increment,
    `invite_promotion_custom_id` bigint not null comment '邀请条件ID',
    `currency`     varchar(16) not null comment '币种',
    `deposit_amount_threshold` decimal(20,6) not null comment '累计充值要求',
    `bet_amount_threshold` decimal(20,6) not null comment '累计下注要求',
    `reward_amount` decimal(20,6) not null comment '奖励金额',
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`),
    index `invite_promotion_custom_id` (`invite_promotion_custom_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '邀请活动custom币种金额相关';

INSERT INTO invite_promotion_custom_currency
    (invite_promotion_custom_id, currency, deposit_amount_threshold, bet_amount_threshold, reward_amount, create_time, update_time, delete_time)
    SELECT
        pc.id, p.currency_code, pc.deposit_amount_threshold, pc.bet_amount_threshold, pc.reward_amount, pc.create_time, pc.update_time, pc.delete_time
    FROM invite_promotion_custom pc
             LEFT JOIN promotion_refer pr ON pc.promotion_refer_id = pr.id
             LEFT JOIN promotion p ON pr.promotion_id = p.id
    WHERE p.currency_code IS NOT NULL;

ALTER TABLE invite_promotion_custom
    DROP COLUMN deposit_amount_threshold,
    DROP COLUMN bet_amount_threshold,
    DROP COLUMN reward_amount;

ALTER TABLE promotion_transaction
    ADD COLUMN `condition_currency_id` bigint not null comment '币种金额条件ID' AFTER `condition_id`,
    ADD COLUMN `currency` varchar(16) not null comment '币种' AFTER `condition_currency_id`;

-- 更新活动交易中活动推广条件币种金额信息(不包含邀请活动和转盘活动)
UPDATE promotion_transaction pt
    JOIN promotion_condition_currency pcc ON pt.condition_id = pcc.condition_id
    JOIN promotion p ON pt.promotion_id = p.id
SET pt.condition_currency_id = pcc.id, pt.currency = p.currency_code WHERE p.`key` != 4 AND p.key != 5;

-- 更新转盘活动交易中活动推广条件币种信息
UPDATE promotion_transaction pt
    JOIN promotion_condition_currency pcc ON pt.condition_id = pcc.condition_id
    JOIN promotion p ON pt.promotion_id = p.id
SET pt.currency = p.currency_code WHERE p.`key` = 5;

-- 更新活动交易中邀请活动推广条件币种金额信息（邀请人）
UPDATE promotion_transaction pt
    JOIN invite_promotion_condition_currency ipcc ON pt.condition_id = ipcc.invite_promotion_condition_id
    JOIN promotion p ON pt.promotion_id = p.id
SET pt.condition_currency_id = ipcc.id WHERE p.`key` = 4 AND pt.condition_id != 0;

-- 更新活动交易中邀请活动推广条件币种金额信息（被邀请人）
UPDATE promotion_transaction pt
    JOIN promotion p ON pt.promotion_id = p.id
    JOIN promotion_refer pr ON pr.promotion_id = p.id
    JOIN invite_promotion_custom ipc ON ipc.promotion_refer_id = pr.id
    JOIN invite_promotion_custom_currency ipcc ON ipcc.invite_promotion_custom_id = ipc.id
SET pt.condition_currency_id = ipcc.id WHERE p.`key` = 4 AND pt.condition_id = 0;

UPDATE promotion SET currency_code = JSON_ARRAY(currency_code);

ALTER TABLE promotion DROP INDEX idx_currency_code;

ALTER TABLE promotion MODIFY currency_code JSON NOT NULL;

SET SQL_SAFE_UPDATES = 1;