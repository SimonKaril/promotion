drop table if exists `promotion`;
create table `promotion`
(
    `id`                          bigint auto_increment comment '主键',
    `company_id`                  bigint                not null default 0 comment '公司id',
    `key`                         tinyint               not null default 0 comment '优惠key',
    `event_start`                 bigint                not null default 0 comment '活动开始时间',
    `event_end`                   bigint                not null default 0 comment '活动结束时间',
    `member_create_start`         bigint                not null default 0 comment '会员创建开始时间',
    `member_create_end`           bigint                not null default 0 comment '会员创建结束时间',
    `currency_code`               json                  null comment '币种列表',
    `type_list`                   json                  null comment '优惠类型',
    `bank_type_list`              json                  null comment '银行类型列表',
    `sort`                        tinyint               not null default 0 comment '排序',
    `daily_promotion_limit`       json                  null comment '每日活动限制<货币,限制>', -- 改成json object map<string, integer>
    `image_link`                  varchar(256)          not null default '' comment '图片链接',
    `title`                       varchar(128)          not null default '' comment '标题',
    `description`                 text                  not null comment '描述',
    `disabled`                    bool                  not null default 0 comment '是否禁用',
    `extra`                       json                  null    comment '扩展字段',
    `require_every_currency`      bool default false COMMENT '首充送的 单货币/多货币 完成条件配置',
    `mode`                        tinyint               not null default 0 comment '活动形式 1.现金活动 2.游戏活动',
    `join`                        tinyint               not null default 0 comment '参与方式 1.默认参与 2.主动参与',
    `auto_lottery`                bool default false COMMENT '转盘专用的自动抽奖',
    `show_switch`                 bool default true COMMENT '是否显示开关',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '修改时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_event_start` (`event_start`),
    index `idx_event_end` (`event_end`),
    index `idx_member_create_start` (`member_create_start`),
    index `idx_member_create_end` (`member_create_end`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '优惠基础信息';



drop table if exists `promotion_game_type`;
create table `promotion_game_type`
(
    `id`                          bigint auto_increment comment '主键',
    `promotion_id`                bigint                not null default 0 comment '优惠id',
    `type`                        tinyint               not null default 0 comment '游戏类型',
    `sub_type`                    SMALLINT              not null default 0 comment '游戏子类型',
    `category_key`                varchar(32) NULL DEFAULT '' COMMENT '游戏种类key',
    `game_type_key`               varchar(32) NOT NULL DEFAULT '' COMMENT '游戏key',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '修改时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_promotion_id` (`promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '游戏种类';


drop table if exists `promotion_transaction`;
create table `promotion_transaction`
(
    `id`                          bigint auto_increment comment '主键',
    `transaction_id`              varchar(64)           not null default '' comment '交易id',
    `promotion_id`                bigint                not null default 0 comment '优惠id',
    `key`                         tinyint               not null default 0 comment '优惠key',
    `source`                      tinyint               not null default 0 comment '奖金来源',
    `company_id`                  bigint                not null default 0 comment '公司Id',
    `condition_id`                bigint                not null default 0 comment '条件id',
    `unique_key`                  varchar(64)           not null default '' comment '唯一标识',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `condition_currency_id`       bigint                not null comment '币种金额条件id',
    `amount`                      decimal(20,6)         not null default 0 comment '金额',
    `currency`                    varchar(16)           not null default '' comment '币种',
    `extra`                       json                  null comment '扩展字段',
    `status`                      tinyint               not null default 1 comment '0=pending(only insert), 1=granted(grpc ok), 2=failed/deleted',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '软删时间(ms), 0 表示未删除',
    primary key (`id`),
    unique `idx_transaction_id_promotion_id_condition_id_delete_time` (`transaction_id`, `promotion_id`, `condition_id`, `delete_time`),
    index `idx_promotion_id_condition_id` (`promotion_id`, `condition_id`),
    index `idx_unique_key` (`unique_key`),
    index `idx_user_prom` (`user_id`,`promotion_id`),
    index `idx_create_time` (`create_time`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '优惠交易';

drop table if exists `promotion_condition`;
create table `promotion_condition`
(
    `id`                                        bigint auto_increment comment '主键',
    `promotion_refer_id`                        bigint                not null default 0 comment '活动id',
    `member_create_start`                       bigint                not null default 0 comment '会员创建开始时间',
    `member_create_end`                         bigint                not null default 0 comment '会员创建结束时间',
    `total_amount_require_date_range_limit`     integer               not null default 0 comment '累计充值时间限制',
    `promotion_percent`                         decimal(10,4)         not null default 0 comment '优惠百分比',
    `cash_require_amount_flow_multiplier`       decimal(10,4)         not null default 0 comment '本金流水倍数',
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0 comment '优惠流水倍数',
    `promotion_date_range_limit`                integer               not null default 0 comment '优惠时间限制',
    `promotion_times_limit`                     integer               not null default 0 comment '优惠次数限制',
    `extra`                                     json                  null comment '扩展字段',
    `create_time`                               bigint                not null default 0 comment '创建时间',
    `update_time`                               bigint                not null default 0 comment '修改时间',
    `delete_time`                               bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '充值优惠条件';


drop table if exists `promotion_refer`;
create table `promotion_refer`
(
    `id`                                  bigint auto_increment comment '主键',
    `promotion_id`                        bigint                not null default 0 comment '优惠id',
    `deposit_config_id_list`              json                  null comment '充值配置id列表',
    `creator_id`                          bigint                not null default 0 comment '创建者id',
    `updater_id`                          bigint                not null default 0 comment '更新者id',
    `extra`                               json                  null comment '扩展字段',
    `create_time`                         bigint                not null default 0 comment '创建时间',
    `update_time`                         bigint                not null default 0 comment '修改时间',
    `delete_time`                         bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    unique `idx_promotion_id` (`promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '优惠关联表';

drop table if exists `invite_promotion_condition`;
create table `invite_promotion_condition`
(
    `id`                                        bigint auto_increment comment '主键',
    `promotion_refer_id`                        bigint                not null default 0 comment '活动id',
    `min_invitees`                              integer               not null default 0 comment '最小邀请人数',
    `max_invitees`                              integer               not null default 0 comment '最大邀请人数',
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0 comment '优惠流水倍数',
    `extra`                                     json                  null comment '扩展字段',
    `create_time`                               bigint                not null default 0 comment '创建时间',
    `update_time`                               bigint                not null default 0 comment '修改时间',
    `delete_time`                               bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '好友邀请优惠条件';

drop table if exists `invite_promotion_custom`;
create table `invite_promotion_custom`
(
    `id`                                        bigint auto_increment comment '主键',
    `promotion_refer_id`                        bigint                not null default 0 comment '活动id',
    `applicable_user_types`                     json                  null comment '适用用户类型',
    `is_invitee_promotion_on`                   tinyint               not null default 0 comment '是否开启被邀请人优惠',
    `date_range_limit`                          integer               not null default 0 comment '时间限制',
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0 comment '优惠流水倍数',
    `extra`                                     json                  null comment '扩展字段',
    `create_time`                               bigint                not null default 0 comment '创建时间',
    `update_time`                               bigint                not null default 0 comment '修改时间',
    `delete_time`                               bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '好友邀请优惠条件';

drop table if exists `user_invitation_stat`;
create table `user_invitation_stat`
(
    `id`                                        bigint auto_increment comment '主键',
    `invitee_id`                                bigint                not null default 0 comment '被邀请人id',
    `inviter_id`                                bigint                not null default 0 comment '邀请人id',
    `company_id`                                bigint                not null default 0 comment '公司id',
    `agent_id`                                  bigint                not null default 0 comment '代理ID',
    `invitee_register_time`                     bigint                not null default 0 comment '被邀请人注册时间',
    `inviter_user_type`                         tinyint               not null default 0 comment '邀请人用户类型',
    `disbursed`                                 bool                  not null default 0 comment '邀请人已发放',
    `invitee_disbursed`                         bool                  not null default 0 comment '被邀请人已发放',
    `extra`                                     json                  null comment '扩展字段',
    `create_time`                               bigint                not null default 0 comment '创建时间',
    `update_time`                               bigint                not null default 0 comment '修改时间',
    `delete_time`                               bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    unique `idx_invitee_id` (`invitee_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '好友邀请数据记录';

-- ----------------------------
-- 幸运转盘prize
drop table if exists `lucky_wheel_prize`;
create table `lucky_wheel_prize`
(
    `id`                          bigint auto_increment comment '主键',
    `promotion_refer_id`          bigint                not null default 0 comment '活动id',
    `currency`                    varchar(16)           default '' COMMENT '转盘currency下的奖项',
    `bonus`                       bigint                not null default 0 comment '奖金',
    `amount_limit`                bigint                not null default 0 comment '奖励上限',
    `amount_awarded`              bigint                not null default 0 comment '已发放奖励',
    `probability`                 int                   not null default 0 comment '概率',
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0 comment '流水倍数',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '修改时间',
    `awarded_reset_period`        int                   NOT NULL DEFAULT 0 COMMENT '奖品发放次数重置周期，0表示不重置，1表示每日重置，7表示每周重置，30表示每月重置',
    `last_reset_time`             timestamp             NULL DEFAULT NULL COMMENT '上一次重置时间',
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '幸运转盘奖品表';

-- 用户已使用抽奖次数
drop table if exists `user_spins`;
create table `user_spins`
(
    `id`                          bigint auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `bonus`                       bigint                not null default 0 comment '实际抽中奖励',
    `prize_id`                    bigint                not null default 0 comment '奖品id',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    primary key (`id`),
    index `idx_user_id_promotion_id` (`user_id`, `promotion_id`),
    index `idx_create_time` (`create_time`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户已使用抽奖次数';

DROP TABLE IF EXISTS promotion_condition_currency;
CREATE TABLE promotion_condition_currency
(
    `id`          bigint auto_increment comment '主键',
    `condition_id` bigint not null comment '推广条件ID',
    `currency`     varchar(16) not null comment '币种',
    `total_amount_require` decimal(20,6) not null default 0 comment '累计充值要求',
    `total_flow_amount_require` decimal(20,6) not null default 0 comment '累计流水要求',
    `amount_require` decimal(20,6) not null default 0 comment '金额要求',
    `promotion_stable` decimal(20,6) not null default 0 comment '单笔固定奖励',
    `promotion_max_limit` decimal(20,6) not null default 0 comment '活动奖励上限',
    `extra`                       json                  null comment '扩展字段',
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`),
    index `condition_id` (`condition_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '活动推广条件币种金额信息';

DROP TABLE IF EXISTS invite_promotion_condition_currency;
CREATE TABLE invite_promotion_condition_currency
(
    `id`          bigint auto_increment comment '主键',
    `invite_promotion_condition_id` bigint not null comment '邀请条件ID',
    `currency`     varchar(16) not null comment '币种',
    `deposit_amount_threshold` decimal(20,6) not null comment '累计充值要求',
    `bet_amount_threshold` decimal(20,6) not null comment '累计下注要求',
    `reward_amount_per_invitee` decimal(20,6) not null comment '奖励金额',
    `extra`                       json                  null comment '扩展字段',
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`),
    index `invite_promotion_condition_id` (`invite_promotion_condition_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '邀请活动条件币种金额相关';

DROP TABLE IF EXISTS invite_promotion_custom_currency;
CREATE TABLE invite_promotion_custom_currency
(
    `id`          bigint auto_increment comment '主键',
    `invite_promotion_custom_id` bigint not null comment '邀请条件ID',
    `currency`     varchar(16) not null comment '币种',
    `deposit_amount_threshold` decimal(20,6) not null comment '累计充值要求',
    `bet_amount_threshold` decimal(20,6) not null comment '累计下注要求',
    `reward_amount` decimal(20,6) not null comment '奖励金额',
    `extra`                       json                  null comment '扩展字段',
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '邀请活动条件币种金额相关';


drop table if exists `user_join_record`;
create table `user_join_record`
(
    `id`                          bigint                auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `join_time`                   bigint                not null default 0 comment '参加活动时间',
    `quit_time`                   bigint                not null default 0 comment '退出活动时间',
    `complete_time`               bigint                not null default 0 comment '完成活动时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `extra`                       json                  null comment '扩展字段',
    primary key (`id`),
    index `idx_user_promotion` (`user_id`, `promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户主动参与的活动关系表';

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
    `operation_type`              tinyint               not null default 0 comment '操作类型 1：系统派发 2：人工派发 3：用户抽奖 4：自动抽奖 5：系统重置',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_user_prom` (`user_id`, `promotion_id`)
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
    `create_date`                 DATE                  not null default '1970-01-01' comment '日期',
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
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    unique `idx_user_promotion` (`user_id`, `promotion_id`, `currency`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户流水值记录表';


DROP TABLE IF EXISTS `user_meta_data`;
CREATE TABLE `user_meta_data`
(
    `id`                          bigint                auto_increment comment '主键',
    `key`                         varchar(128)          not null default '' comment 'key',
    `value`                       varchar(256)          not null default '' comment 'value',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    primary key (`id`),
    index `idx_key` (`key`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户元数据';


CREATE TABLE `user_sign_in_reward` (
   `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
   `transaction_id` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '订单号',
   `user_id` BIGINT NOT NULL DEFAULT 0 COMMENT '用户id',
   `currency` VARCHAR(16) NOT NULL DEFAULT '' COMMENT '币种',
   `company_id` BIGINT NOT NULL DEFAULT 0 COMMENT '公司ID',
   `promotion_id` BIGINT NOT NULL DEFAULT 0 COMMENT '活动ID',
   `promotion_title` VARCHAR(512) NOT NULL DEFAULT '' COMMENT '活动标题',
   `source` TINYINT NOT NULL DEFAULT 0 COMMENT '活动来源',
   `key` TINYINT NOT NULL DEFAULT 0 COMMENT '活动类型',
   `wait_collect_time` BIGINT NOT NULL DEFAULT 0 COMMENT '等待领取时间',
   `expire_time` BIGINT NOT NULL DEFAULT 0 COMMENT '过期时间',
   `collected_time` BIGINT NOT NULL DEFAULT 0 COMMENT '领取时间',
   `award_status` TINYINT NOT NULL DEFAULT 0 COMMENT '领取状态1已领取 2已取消 3待领取 4已过期',
   `remark` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '备注',
   `creator_id` BIGINT NOT NULL DEFAULT 0 COMMENT '创建人',
   `updater_id` BIGINT NOT NULL DEFAULT 0 COMMENT '操作人',
   `process_time` BIGINT NOT NULL DEFAULT 0 COMMENT '处理时间',
   `condition_id` BIGINT NOT NULL DEFAULT 0 COMMENT '优惠条件Id',
   `condition_currency_id` BIGINT NOT NULL DEFAULT 0 COMMENT '币种优惠条件Id',
   `extra` JSON NOT NULL COMMENT '扩展字段 存放优惠条件快照',
   `create_time` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间',
   `update_time` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间',
   PRIMARY KEY (`id`),
   KEY `idx_user_promotion_id` (`user_id`, `promotion_id`),
   KEY `idx_transaction_id` (`transaction_id`),
   KEY `idx_create_time` (`create_time`),
   KEY `idx_wait_collect_time` (`wait_collect_time`),
   KEY `idx_process_time` (`process_time`),
   KEY `idx_collected_time` (`collected_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='活动奖励列表';

CREATE TABLE `user_sign_in_record` (
   `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
   `user_id` BIGINT NOT NULL DEFAULT 0 comment '用户id',
   `company_id` BIGINT NOT NULL DEFAULT 0 COMMENT '公司ID',
   `promotion_id` BIGINT NOT NULL DEFAULT 0 COMMENT '活动ID',
   `sign_days` BIGINT NOT NULL DEFAULT 0 COMMENT '一共签到了几天',
   `award_generated` TINYINT NOT NULL DEFAULT 0 COMMENT '该周期奖励是否经过定时任务检测，0未经过 1已处理未生成 2已生成奖励 ',
   `extra` JSON NOT NULL COMMENT '扩展字段',
   `create_time` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间',
   `update_time` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间',
   `delete_time` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间',
   PRIMARY KEY (`id`),
   KEY `idx_user_promotion` (`user_id`, `promotion_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户签到记录';
