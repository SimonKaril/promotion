

drop table if exists `promotion`;
create table `promotion`
(
    `id`                          bigint auto_increment,
    `company_id`                  bigint                not null default 0,
    `key`                         tinyint               not null default 0,
    `event_start`                 bigint                not null default 0,
    `event_end`                   bigint                not null default 0,
    `member_create_start`         bigint                not null default 0,
    `member_create_end`           bigint                not null default 0,
    `currency_code`               json                  null,
    `type_list`                   json                  null,
    `sort`                        tinyint               not null default 0,
    `daily_promotion_limit`       json                  null, -- 改成json object map<string, integer>
    `image_link`                  varchar(256)          not null default '',
    `title`                       varchar(128)          not null default '',
    `description`                 varchar(4096)         not null default '',
    `disabled`                    bool                  not null default 0,
    `extra`                       json                  null,
    `create_time`                 bigint                not null default 0,
    `update_time`                 bigint                not null default 0,
    `delete_time`                 bigint                not null default 0,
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
    `id`                          bigint auto_increment,
    `promotion_id`                bigint                not null default 0,
    `type`                        tinyint               not null default 0,
    `sub_type`                    tinyint               not null default 0,
    `extra`                       json                  null,
    `create_time`                 bigint                not null default 0,
    `update_time`                 bigint                not null default 0,
    `delete_time`                 bigint                not null default 0,
    primary key (`id`),
    index `idx_promotion_id` (`promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '游戏种类';


drop table if exists `promotion_transaction`;
create table `promotion_transaction`
(
    `id`                          bigint auto_increment,
    `transaction_id`              varchar(64)           not null default '',
    `promotion_id`                bigint                not null default 0,
    `condition_id`                bigint                not null default 0,
    `user_id`                     bigint                not null default 0,
    `condition_currency_id`       bigint                not null comment '币种金额条件ID',
    `amount`                      decimal(20,6)         not null default 0,
    `currency`                    varchar(16)           not null default '',
    `extra`                       json                  null,
    `create_time`                 bigint                not null default 0,
    primary key (`id`),
    unique `idx_transaction_id_promotion_id_condition_id` (`transaction_id`, `promotion_id`, `condition_id`),
    index `idx_promotion_id_condition_id` (`promotion_id`, `condition_id`),
    index `idx_user_id` (`user_id`),
    index `idx_create_time` (`create_time`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '优惠交易';



drop table if exists `promotion_condition`;
create table `promotion_condition`
(
    `id`                                        bigint auto_increment,
    `promotion_refer_id`                        bigint                not null default 0,
    `member_create_start`                       bigint                not null default 0,
    `member_create_end`                         bigint                not null default 0,
    `total_amount_require_date_range_limit`     integer               not null default 0,
    `promotion_percent`                         decimal(10,4)         not null default 0,
    `cash_require_amount_flow_multiplier`       decimal(10,4)         not null default 0,
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0,
    `promotion_date_range_limit`                integer               not null default 0,
    `promotion_times_limit`                     integer               not null default 0,
    `extra`                                     json                  null,
    `create_time`                               bigint                not null default 0,
    `update_time`                               bigint                not null default 0,
    `delete_time`                               bigint                not null default 0,
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '充值优惠条件';


drop table if exists `promotion_refer`;
create table `promotion_refer`
(
    `id`                                  bigint auto_increment,
    `promotion_id`                        bigint                not null default 0,
    `deposit_config_id_list`              json                  null,
    `creator_id`                          bigint                not null default 0,
    `updater_id`                          bigint                not null default 0,
    `extra`                               json                  null,
    `create_time`                         bigint                not null default 0,
    `update_time`                         bigint                not null default 0,
    `delete_time`                         bigint                not null default 0,
    primary key (`id`),
    unique `idx_promotion_id` (`promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '优惠关联表';

drop table if exists `invite_promotion_condition`;
create table `invite_promotion_condition`
(
    `id`                                        bigint auto_increment,
    `promotion_refer_id`                        bigint                not null default 0,
    `min_invitees`                              integer               not null default 0,
    `max_invitees`                              integer               not null default 0,
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0,
    `extra`                                     json                  null,
    `create_time`                               bigint                not null default 0,
    `update_time`                               bigint                not null default 0,
    `delete_time`                               bigint                not null default 0,
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '好友邀请优惠条件';

drop table if exists `invite_promotion_custom`;
create table `invite_promotion_custom`
(
    `id`                                        bigint auto_increment,
    `promotion_refer_id`                        bigint                not null default 0,
    `applicable_user_types`                     json                  null,
    `is_invitee_promotion_on`                   tinyint               not null default 0,
    `date_range_limit`                          integer               not null default 0,
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0,
    `extra`                                     json                  null,
    `create_time`                               bigint                not null default 0,
    `update_time`                               bigint                not null default 0,
    `delete_time`                               bigint                not null default 0,
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '好友邀请优惠条件';

drop table if exists `user_invitation_stat`;
create table `user_invitation_stat`
(
    `id`                                        bigint auto_increment,
    `invitee_id`                                bigint                not null default 0,
    `inviter_id`                                bigint                not null default 0,
    `company_id`                                bigint                not null default 0,
    `invitee_register_time`                     bigint                not null default 0,
    `inviter_user_type`                         tinyint               not null default 0,
    `disbursed`                                 bool                  not null default 0,
    `invitee_disbursed`                         bool                  not null default 0,
    `extra`                                     json                  null,
    `create_time`                               bigint                not null default 0,
    `update_time`                               bigint                not null default 0,
    `delete_time`                               bigint                not null default 0,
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
    `id`                          bigint auto_increment,
    `promotion_refer_id`          bigint                not null default 0 comment '活动id',
    `bonus`                       bigint                not null default 0 comment '奖金',
    `amount_limit`                bigint                not null default 0 comment '奖励上限',
    `amount_awarded`              bigint                not null default 0 comment '已发放奖励',
    `probability`                 int                   not null default 0 comment '概率',
    `promotion_require_amount_flow_multiplier`  decimal(10,4)         not null default 0 comment '流水倍数',
    `extra`                       json                  null,
    `create_time`                 bigint                not null default 0,
    `update_time`                 bigint                not null default 0,
    primary key (`id`),
    index `idx_promotion_refer_id` (`promotion_refer_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '幸运转盘奖品表';

-- 用户已使用抽奖次数
drop table if exists `user_spins`;
create table `user_spins`
(
    `id`                          bigint auto_increment,
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `bonus`                       bigint                not null default 0 comment '实际抽中奖励',
    `prize_id`                    bigint                not null default 0 comment '奖品id',
    `extra`                       json                  null,
    `create_time`                 bigint                not null default 0,
    primary key (`id`),
    index `idx_user_id_promotion_id` (`user_id`, `promotion_id`),
    index `idx_create_time` (`create_time`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户已使用抽奖次数';

DROP TABLE IF EXISTS promotion_condition_currency;
CREATE TABLE promotion_condition_currency
(
    `id`          bigint auto_increment,
    `condition_id` bigint not null comment '推广条件ID',
    `currency`     varchar(16) not null comment '币种',
    `total_amount_require` decimal(20,6) not null default 0 comment '累计充值要求',
    `total_flow_amount_require` decimal(20,6) not null default 0 comment '累计流水要求',
    `amount_require` decimal(20,6) not null default 0 comment '金额要求',
    `promotion_stable` decimal(20,6) not null default 0 comment '单笔固定奖励',
    `promotion_max_limit` decimal(20,6) not null default 0 comment '活动奖励上限',
    `extra`                       json                  null,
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
    `id`          bigint auto_increment,
    `invite_promotion_condition_id` bigint not null comment '邀请条件ID',
    `currency`     varchar(16) not null comment '币种',
    `deposit_amount_threshold` decimal(20,6) not null comment '累计充值要求',
    `bet_amount_threshold` decimal(20,6) not null comment '累计下注要求',
    `reward_amount_per_invitee` decimal(20,6) not null comment '奖励金额',
    `extra`                       json                  null,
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
    `id`          bigint auto_increment,
    `invite_promotion_custom_id` bigint not null comment '邀请条件ID',
    `currency`     varchar(16) not null comment '币种',
    `deposit_amount_threshold` decimal(20,6) not null comment '累计充值要求',
    `bet_amount_threshold` decimal(20,6) not null comment '累计下注要求',
    `reward_amount` decimal(20,6) not null comment '奖励金额',
    `extra`                       json                  null,
    `create_time`  bigint not null comment '创建时间',
    `update_time`  bigint not null comment '修改时间',
    `delete_time`  bigint not null comment '删除时间',
    primary key (`id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '邀请活动条件币种金额相关';