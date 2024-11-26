drop table if exists `user_involvement_stat`;
create table `user_involvement_stat`
(
    `id`                          bigint                auto_increment comment '主键',
    `user_id`                     bigint                not null default 0 comment '用户id',
    `promotion_id`                bigint                not null default 0 comment '活动id',
    `key`                         tinyint               not null default 0 comment '活动类型',
    `create_time`                 bigint                not null default 0 comment '创建时间',
    `update_time`                 bigint                not null default 0 comment '修改时间',
    `delete_time`                 bigint                not null default 0 comment '删除时间',
    primary key (`id`),
    index `idx_user_promotion` (`user_id`, `promotion_id`)
) engine = InnoDB
  charset = utf8mb4
  row_format = dynamic comment '用户主动参与的活动关系表';

ALTER TABLE promotion
    ADD COLUMN `modality` tinyint default 0 COMMENT '活动形式 1.现金活动 2.游戏活动',
    ADD COLUMN `involvement_type` tinyint default 0 COMMENT '参与方式 1.主动参与 2.默认参与';