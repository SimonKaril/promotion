ALTER TABLE `user_spin_times_record_detail` MODIFY COLUMN
    `operation_type` tinyint not null default 0 comment '操作类型 1：系统派发 2：人工派发 3：用户抽奖 4：自动抽奖 5：系统重置';

DROP TABLE IF EXISTS `user_auto_spin_record`;
CREATE TABLE `user_auto_spin_record`
(
    `id`                          bigint                auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `currency`                    varchar(16)           not null default '' comment '币种',
    `prize_id`                    bigint                not null default 0 comment '系统派发时中奖的Id',
    `bonus`                       bigint                not null default 0 comment '中奖的金额',
    `extra`                       json                  null comment '扩展字段',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '更新时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_user_promotion` (`user_id`, `promotion_id`, `currency`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '自动抽奖记录表';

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
