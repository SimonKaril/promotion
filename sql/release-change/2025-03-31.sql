ALTER TABLE promotion
    ADD COLUMN `auto_lottery` bool default false COMMENT '转盘专用的自动抽奖' AFTER `join`;
ALTER TABLE lucky_wheel_prize
    ADD COLUMN `currency` varchar(16) default '' COMMENT '转盘currency下的奖项' AFTER `promotion_refer_id`;


DROP TABLE IF EXISTS `user_spin_times_record_detail`;
CREATE TABLE `user_spin_times_record_detail`
(
    `id`                          bigint                auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `currency`                    varchar(16)           not null default '' comment '币种',
    `condition_id`                bigint                not null default 0 comment '优惠规则Id，系统派发时会记录',
    `condition_currency_id`       bigint                not null default 0 comment '优惠规则下的currency条件Id，系统派发时会记录',
    `prize_id`                    bigint                not null default 0 comment '系统派发时中奖的Id',
    `times`                       tinyint               not null default 0 comment '抽奖次数的变动',
    `operation_type`              tinyint               not null default 0 comment '操作类型 1：系统派发 2：人工派发 3：用户抽奖',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    unique `idx_user_promotion` (`user_id`, `promotion_id`, `currency`, `condition_id`, `condition_currency_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户抽奖次数变动的记录详情表';

DROP TABLE IF EXISTS `user_spin_times_record`;
CREATE TABLE `user_spin_times_record`
(
    `id`                          bigint                auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `currency`                    varchar(16)           not null default '' comment '币种',
    `last_day_residue_times`      tinyint               not null default 0 comment '前日剩余次数',
    `system_gift_times`           tinyint               not null default 0 comment '系统派发次数',
    `manual_gift_times`           tinyint               not null default 0 comment '人工派发次数',
    `used_times`                  tinyint               not null default 0 comment '使用的次数',
    `residue_times`               tinyint               not null default 0 comment '剩余次数',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_user_promotion` (`user_id`, `promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户抽奖次数的每日统计表';

DROP TABLE IF EXISTS `user_amount_flow`;
CREATE TABLE `user_amount_flow`
(
    `id`                          bigint                auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `currency`                    varchar(16)           not null default '' comment '币种',
    `withdraw_amount_flow`        decimal(20,6)         not null default 0 comment '提款要求的流水的负数',
    `promotion_amount_flow`       decimal(20,6)         not null default 0 comment '活动产生的流水',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    unique `idx_user_promotion` (`user_id`, `promotion_id`, `currency`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户流水值记录表';