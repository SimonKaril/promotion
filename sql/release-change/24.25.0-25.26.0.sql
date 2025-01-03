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

ALTER TABLE promotion
    ADD COLUMN `mode` tinyint default 0 COMMENT '活动形式 1.现金活动 2.游戏活动',
    ADD COLUMN `join` tinyint default 0 COMMENT '参与方式 1.默认参与 2.主动参与',
    ADD COLUMN `require_every_currency` bool default false COMMENT '首充送的 单货币/多货币 完成条件配置';

ALTER TABLE promotion MODIFY COLUMN `description` TEXT NOT NULL COMMENT '描述';