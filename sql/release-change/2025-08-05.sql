ALTER TABLE `user_spin_times_record_detail` MODIFY COLUMN
    `operation_type` tinyint not null default 0 comment '操作类型 1：系统派发 2：人工派发 3：用户抽奖 4：自动抽奖 5：系统重置';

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
